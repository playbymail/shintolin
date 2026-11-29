// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// This file builds the game screen: the view structs that game.html lays
// out. It is the port of the html_* functions of functions-html.rb, with
// the markup moved into the template and the rules left in the game
// package. HTML that the game package wrote (descriptions, messages and
// links) arrives as strings and is marked template.HTML here.

// gamePage is what game.html shows.
//
// Ruby: the constants game.cgi set before loading game_display.rb.
type gamePage struct {
	Links Links
	CSRF  string

	LocationBar template.HTML
	Map         [][]mapTile
	Player      playerData

	Forms []actionForm
	// NoAP replaces the action forms for a player who cannot act.
	NoAP string

	Dazed string
	// Outcome is what the action of this request did, as HTML.
	Outcome template.HTML
	Tired   string
	// OverIPLimit is true when the player's address has used up its hits
	// for the day; the warning takes the place of Tired.
	OverIPLimit bool
	MaxIPHits   int
	Location    template.HTML

	Weight    string
	Inventory []heldItem
	Messages  []shownMessage
}

// playerData is the line of statistics. Ruby: html_player_data.
type playerData struct {
	Link      template.HTML
	HP, MaxHP int
	AP, MaxAP int
	Recovery  string
	Hunger    int
	MaxHunger int
	Level     int
	WanderXP  int
	HerbalXP  int
	CraftXP   int
	WarriorXP int
}

// mapTile is one square of the map. Ruby: html_tile.
type mapTile struct {
	Image    string
	Move     *moveButton
	Building string
	Animals  []string
	// People counts the other players on the tile: "1 person", "3 people".
	People string
	// Edit is set on the map editor's tiles only.
	Edit *tileEdit
}

// tileEdit is what the map editor adds to a tile: the name of its region,
// and a text box named for its place that holds the id of its terrain.
//
// Ruby: the block edit-map.cgi gave html_map.
type tileEdit struct {
	Region string
	Name   string
	Value  int
}

// moveButton takes the player one step. Ruby: html_move_button.
type moveButton struct {
	Label   string
	X, Y, Z int
}

// actionForm is one button and the fields that go with it.
// Ruby: html_action_form.
type actionForm struct {
	// Label is the text of the button, with the AP cost after a colon
	// when there is one. Action is what the form sends: the label in
	// lower case, without the cost.
	Label  string
	Action string
	Inline bool
	Parts  []formPart
	CSRF   string
}

// formPart is one piece of a form: exactly one of the fields is set.
type formPart struct {
	Text    template.HTML
	Select  *selectBox
	TextBox int // the maximum length, when not zero
}

// selectBox is a drop-down list. Ruby: html_select and its relatives.
type selectBox struct {
	Name    string
	Wide    bool // the lists of items and targets are 10em wide
	Options []selectOption
}

type selectOption struct {
	Value    string
	Label    string
	Selected bool
}

// heldItem is a line of the inventory. Ruby: html_inventory.
type heldItem struct {
	Title string
	Text  string
}

// shownMessage is a message in the message box. Ruby: html_messages.
type shownMessage struct {
	Type string
	HTML template.HTML
}

func text(s string) formPart          { return formPart{Text: template.HTML(s)} }
func textBox(maxLength int) formPart  { return formPart{TextBox: maxLength} }
func selectPart(s selectBox) formPart { return formPart{Select: &s} }

// formatAP writes an amount of AP as Ruby did: 2 and 1.5, never 2.0.
func formatAP(ap float64) string { return strconv.FormatFloat(ap, 'f', -1, 64) }

func option(value, label string) selectOption {
	return selectOption{Value: value, Label: label}
}

// numberSelect offers the numbers from 1 to n. Ruby: html_select_num.
func numberSelect(n int) formPart {
	box := selectBox{Name: "number"}
	for i := 1; i <= n; i++ {
		box.Options = append(box.Options, option(strconv.Itoa(i), strconv.Itoa(i)))
	}
	return selectPart(box)
}

// screen builds one game page. It holds what the builders share.
type screen struct {
	turn *game.Turn
	user *store.User
	tile store.Tile
	csrf string
	// held maps an item id to how many of it the player carries.
	held map[int]int
	// stickyItem and stickyTarget are the item and the target the player
	// chose in this request, which stay selected on the page that answers
	// it.
	stickyItem   int
	stickyTarget string
}

// buildGamePage builds the game screen for a player. outcome is the result
// of the action this request performed, as HTML, or "". posted is the form
// that came with the request.
//
// Ruby: the end of game.cgi.
func buildGamePage(t *game.Turn, u *store.User, csrf, outcome string, posted url.Values) (gamePage, error) {
	page := gamePage{CSRF: csrf, Outcome: template.HTML(outcome), MaxIPHits: game.MaxIPHits}

	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return page, err
	}
	sc := &screen{turn: t, user: u, tile: tile, csrf: csrf, held: make(map[int]int),
		stickyTarget: posted.Get("target")}
	sc.stickyItem, _ = strconv.Atoi(posted.Get("item"))

	// msg_dazed and msg_tired.
	if u.HP == 0 {
		page.Dazed = game.MsgDazed
	}
	if u.APTenths <= 0 {
		page.Tired = game.MsgTired
	} else {
		page.OverIPLimit = game.OverIPLimit(t.IPHits)
	}

	bar, err := t.LocationBar(u)
	if err != nil {
		return page, err
	}
	page.LocationBar = template.HTML(bar)

	location, err := t.DescribeLocation(u)
	if err != nil {
		return page, err
	}
	page.Location = template.HTML(location)

	if page.Inventory, page.Weight, err = sc.inventory(); err != nil {
		return page, err
	}
	if page.Messages, err = sc.messages(); err != nil {
		return page, err
	}
	if page.Map, err = sc.mapTiles(2, true); err != nil {
		return page, err
	}
	if page.Player, err = sc.playerData(); err != nil {
		return page, err
	}
	if page.Forms, page.NoAP, err = sc.forms(); err != nil {
		return page, err
	}
	return page, nil
}

// inventory lists what the player carries and names its weight. It also
// fills sc.held for the forms.
//
// Ruby: html_inventory for a user. The items come in id order; the Ruby
// walked a hash in arbitrary order.
func (sc *screen) inventory() ([]heldItem, string, error) {
	inv, err := sc.turn.Tx.Inventory(sc.user.ID)
	if err != nil {
		return nil, "", err
	}
	var items []heldItem
	weight := 0
	for _, h := range inv {
		item := sc.turn.Data.Items.ID(h.ItemID)
		if item == nil || h.Amount <= 0 {
			continue
		}
		sc.held[item.ID] = h.Amount
		weight += h.Amount * item.Weight
		items = append(items, heldItem{
			Title: item.Desc,
			Text:  game.DescribeItems(h.Amount, item, false, " x "),
		})
	}
	return items, encumbrance(weight), nil
}

// encumbrance names a weight carried. Ruby: the case in html_inventory.
func encumbrance(weight int) string {
	switch {
	case weight == 0:
		return "None"
	case weight >= 1 && weight < 30:
		return "Light"
	case weight >= 30 && weight < 50:
		return "Medium"
	case weight >= 50 && weight < 60:
		return "Heavy"
	case weight >= 60 && weight < data.MaxWeight:
		return "Very Heavy"
	default:
		return "You are over encumbered and cannot move"
	}
}

// messages lists what the player has seen and heard since they last acted.
//
// Ruby: html_messages.
func (sc *screen) messages() ([]shownMessage, error) {
	u := sc.user
	msgs, err := sc.turn.Tx.MessagesFor(u.X, u.Y, u.Z, u.ID, u.LastAction)
	if err != nil {
		return nil, err
	}
	var shown []shownMessage
	for _, m := range msgs {
		desc, err := sc.turn.DescribeMessage(m)
		if err != nil {
			return nil, err
		}
		shown = append(shown, shownMessage{Type: m.Type, HTML: template.HTML(desc)})
	}
	return shown, nil
}

// playerData gathers the player's statistics. Ruby: html_player_data.
func (sc *screen) playerData() (playerData, error) {
	t, u := sc.turn, sc.user
	link, err := t.UserLink(u, false, false)
	if err != nil {
		return playerData{}, err
	}
	recovery, err := t.APRecovery(u)
	if err != nil {
		return playerData{}, err
	}
	level, err := t.Level(u.ID, "")
	if err != nil {
		return playerData{}, err
	}
	return playerData{
		Link: template.HTML(link),
		HP:   u.HP, MaxHP: u.MaxHP,
		// The Ruby showed ap.to_i: part of an AP does not count.
		AP: u.APTenths / 10, MaxAP: data.MaxAP,
		Recovery: formatAP(recovery),
		Hunger:   u.Hunger, MaxHunger: data.MaxHunger,
		Level:    level,
		WanderXP: u.WanderXP, HerbalXP: u.HerbalXP, CraftXP: u.CraftXP, WarriorXP: u.WarriorXP,
	}, nil
}

// mapTiles builds the map around the player, reach tiles in each
// direction. Without occupants it shows the land and the buildings but not
// the animals and the people.
//
// Ruby: html_map with the player's tile as the centre.
func (sc *screen) mapTiles(reach int, occupants bool) ([][]mapTile, error) {
	t, u := sc.turn, sc.user
	buttons := t.CanAct(u)
	var rows [][]mapTile
	for dy := -reach; dy <= reach; dy++ {
		var row []mapTile
		for dx := -reach; dx <= reach; dx++ {
			tile, err := sc.mapTile(u.X+dx, u.Y+dy, buttons, occupants)
			if err != nil {
				return nil, err
			}
			row = append(row, tile)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// mapTile builds one square of the map: the picture of its terrain, the
// button that moves the player there, its building, and who and what is on
// it. Animals are seen only from outside, and other players only from
// outside or on the player's own tile.
//
// Ruby: html_tile.
func (sc *screen) mapTile(x, y int, buttons, occupants bool) (mapTile, error) {
	t, u := sc.turn, sc.user
	tile, err := t.Tx.Tile(x, y)
	if err != nil {
		return mapTile{}, err
	}
	terrain, season := t.Terrain(tile), t.Season()
	sq := mapTile{Image: terrain.Image.For(season)}
	if sq.Image == "" {
		sq.Image = t.Data.Terrains.Key("wilderness").Image.For(season)
	}
	sq.Image = data.ImageFolder + sq.Image

	if buttons {
		if sq.Move, err = sc.moveButton(tile, terrain); err != nil {
			return sq, err
		}
	}
	if b := t.Building(tile); b != nil {
		sq.Building = game.Capitalize(b.Name)
	}
	if !occupants {
		return sq, nil
	}
	if u.Z == 0 {
		if sq.Animals, err = t.AnimalsOnTile(x, y); err != nil {
			return sq, err
		}
	}
	if u.Z == 0 || (x == u.X && y == u.Y) {
		people, err := t.Tx.UsersAt(x, y, u.Z)
		if err != nil {
			return sq, err
		}
		n := len(people)
		if slices.ContainsFunc(people, func(o *store.User) bool { return o.ID == u.ID }) {
			n--
		}
		switch {
		case n == 1:
			sq.People = "1 person"
		case n > 1:
			sq.People = strconv.Itoa(n) + " people"
		}
	}
	return sq, nil
}

// moveButton returns the button that moves the player to a tile, or nil if
// they cannot go there in one step.
//
// Ruby: the button part of html_tile, and html_move_button. Going in or
// out always costs 1 AP, and a cost of 1 is not shown.
func (sc *screen) moveButton(tile store.Tile, terrain *data.Terrain) (*moveButton, error) {
	t, u := sc.turn, sc.user
	dir, err := t.TileDir(u, tile.X, tile.Y)
	if err != nil || dir == "" {
		return nil, err
	}
	ap, ok, err := t.APCost(terrain, t.Terrain(sc.tile), u.ID)
	if err != nil || !ok {
		return nil, err
	}
	dx, dy, dz, _ := game.DirToOffset(dir)
	if dz != 0 {
		ap = 1
	}
	label := dir
	if ap != 1 && ap != 0 {
		label += ": " + formatAP(ap) + "ap"
	}
	return &moveButton{Label: label, X: dx, Y: dy, Z: dz}, nil
}

// form makes an action form. Ruby: html_action_form.
func (sc *screen) form(label, ap string, inline bool, parts ...formPart) actionForm {
	f := actionForm{Label: label, Action: strings.ToLower(label), Inline: inline, Parts: parts, CSRF: sc.csrf}
	if ap != "" {
		f.Label += ": " + ap
	}
	return f
}

// itemSelect lists items for a form. Ruby: html_select_item.
func (sc *screen) itemSelect(items []*data.Item, label func(*data.Item) (string, error)) (formPart, error) {
	box := selectBox{Name: "item", Wide: true}
	for _, item := range items {
		l, err := label(item)
		if err != nil {
			return formPart{}, err
		}
		box.Options = append(box.Options, selectOption{
			Value: strconv.Itoa(item.ID), Label: l, Selected: item.ID == sc.stickyItem,
		})
	}
	return selectPart(box), nil
}

// items returns the items that pass keep, in id order.
func (sc *screen) items(keep func(*data.Item) bool) []*data.Item {
	var items []*data.Item
	for item := range sc.turn.Data.Items.All() {
		if keep(item) {
			items = append(items, item)
		}
	}
	return items
}

func itemName(item *data.Item) (string, error)   { return game.Capitalize(item.Name), nil }
func itemPlural(item *data.Item) (string, error) { return game.Capitalize(item.Plural), nil }

// targetSelect lists things to aim an action at. The first option is
// nobody, under the name given.
//
// Ruby: html_select_target with html_option_animal, html_option_building
// and html_option_user. Those marked
// an animal as selected when a player with the same id was the target;
// here the kind must match too.
func (sc *screen) targetSelect(nobody string, targets ...[]selectOption) formPart {
	box := selectBox{Name: "target", Wide: true, Options: []selectOption{option("0:user", nobody)}}
	for _, group := range targets {
		for _, o := range group {
			o.Selected = o.Value == sc.stickyTarget
			box.Options = append(box.Options, o)
		}
	}
	return selectPart(box)
}

// forms builds the action forms the player should see, or the message that
// replaces them when the player cannot act.
//
// Ruby: html_forms.
func (sc *screen) forms() ([]actionForm, string, error) {
	t, u, tile := sc.turn, sc.user, sc.tile
	acts := t.UserActions(u, tile)
	can := func(act string) bool { return slices.Contains(acts, act) }
	has := func(item *data.Item) bool { return sc.held[item.ID] > 0 }

	// Who and what is here to act on.
	others, err := t.Others(u)
	if err != nil {
		return nil, "", err
	}
	var players, animals, building []selectOption
	for _, o := range others {
		players = append(players, option(fmt.Sprintf("%d:user", o.ID), o.Name))
	}
	if u.Z == 0 {
		here, err := t.Tx.AnimalsAt(u.X, u.Y)
		if err != nil {
			return nil, "", err
		}
		for _, a := range here {
			if kind := t.Data.Animals.ID(a.TypeID); kind != nil {
				animals = append(animals, option(fmt.Sprintf("%d:animal", a.ID),
					fmt.Sprintf("the %s (%dhp)", kind.Name, a.HP)))
			}
		}
	}
	if b := t.Building(tile); b != nil {
		building = append(building, option(fmt.Sprintf("%d,%d:building", tile.X, tile.Y), "the "+b.Name))
	}
	hasPlayers := len(players) > 0
	hasTargets := hasPlayers || len(animals) > 0 || len(building) > 0

	var forms []actionForm

	if can(game.ActAttack) && hasTargets {
		weapons, err := sc.itemSelect(
			sc.items(func(i *data.Item) bool { return (i.Use == data.UseWeapon && has(i)) || i.Key == "fist" }),
			func(i *data.Item) (string, error) { return t.DescribeWeapon(i, u) })
		if err != nil {
			return nil, "", err
		}
		forms = append(forms, sc.form("Attack", "", false,
			sc.targetSelect("No-one", animals, players, building), text(" with "), weapons))
	}

	if can(game.ActUse) {
		// An item is usable if using it does something or says something.
		usable, _ := sc.itemSelect(sc.items(func(i *data.Item) bool {
			return has(i) && i.Use != data.UseWeapon && (i.Use != "" || i.UseMsg != "")
		}), itemName)
		forms = append(forms, sc.form("Use", "", false,
			usable, text(" on "), sc.targetSelect("Self", players)))
	}

	if can(game.ActBuild) {
		buildable, err := t.BuildList(u.ID, tile)
		if err != nil {
			return nil, "", err
		}
		if len(buildable) > 0 {
			// Ruby: html_select_building.
			box := selectBox{Name: "building", Wide: true}
			for _, b := range buildable {
				box.Options = append(box.Options, option(strconv.Itoa(b.Building.ID), t.DescribeBuild(b)))
			}
			forms = append(forms, sc.form("Build", "", false, selectPart(box)))
		}
	}

	if can(game.ActCraft) {
		craftable, err := t.CraftList(u.ID)
		if err != nil {
			return nil, "", err
		}
		recipes, _ := sc.itemSelect(craftable,
			func(i *data.Item) (string, error) { return t.DescribeCraft(i), nil })
		forms = append(forms, sc.form("Craft", "", false, recipes))
	}

	carried, _ := sc.itemSelect(sc.items(has), itemPlural)
	if can(game.ActGive) && hasTargets {
		forms = append(forms, sc.form("Give", "", false,
			numberSelect(10), carried, text(" to "), sc.targetSelect("No-one", players, building)))
	}

	if can(game.ActTake) {
		pile, err := t.Tx.Stockpile(u.X, u.Y)
		if err != nil {
			return nil, "", err
		}
		// Ruby: stockpile_has_item? as the filter of the list.
		stocked, _ := sc.itemSelect(sc.items(func(i *data.Item) bool {
			return slices.ContainsFunc(pile, func(p store.ItemAmount) bool { return p.ItemID == i.ID && p.Amount > 0 })
		}), itemPlural)
		forms = append(forms, sc.form("Take", "", false,
			numberSelect(5), stocked, text(" from the stockpile.")))
	}

	if can(game.ActDrop) {
		forms = append(forms, sc.form("Drop", "", false, numberSelect(10), carried))
	}

	if can(game.ActSpeak) && hasPlayers {
		volume := selectBox{Name: "option"}
		for _, v := range []string{"Talk", "Whisper", "Shout"} {
			volume.Options = append(volume.Options, option(v, v))
		}
		forms = append(forms, sc.form("Say", "", false,
			textBox(200), text(" to "), sc.targetSelect("No-one", players),
			text("<br>Volume: "), selectPart(volume)))
	}

	if can(game.ActWrite) {
		forms = append(forms, sc.form("Write", "", false, textBox(200), text(" on the building")))
	}

	if can(game.ActSow) {
		seeds, _ := sc.itemSelect(sc.items(func(i *data.Item) bool { return i.Plantable }), itemPlural)
		forms = append(forms, sc.form("Sow", "", false, seeds))
	}

	if can(game.ActSearch) {
		forms = append(forms, sc.form("Search", "", true))
	}
	if can(game.ActChopTree) {
		ap, err := t.ChopTreeAP(u.ID)
		if err != nil {
			return nil, "", err
		}
		forms = append(forms, sc.form("Chop Tree", strconv.Itoa(ap)+"ap", true))
	}
	if can(game.ActHarvest) {
		ap, err := t.HarvestAP(u.ID)
		if err != nil {
			return nil, "", err
		}
		forms = append(forms, sc.form("Harvest", strconv.Itoa(ap)+"ap", true))
	}
	if can(game.ActAddFuel) {
		forms = append(forms, sc.form("Add Fuel", "", true))
	}
	if can(game.ActFill) {
		forms = append(forms, sc.form("Fill", "", true))
	}
	if can(game.ActWater) {
		forms = append(forms, sc.form("Water", "", true))
	}
	if can(game.ActDig) {
		forms = append(forms, sc.form("Dig", "2 ap", true))
	}
	if can(game.ActQuarry) {
		forms = append(forms, sc.form("Quarry", "4 ap", true))
	}
	if can(game.ActJoin) {
		member, err := sc.livesHere()
		if err != nil {
			return nil, "", err
		}
		if member {
			forms = append(forms, sc.form("Leave Settlement", "", true))
		} else {
			forms = append(forms, sc.form("Join Settlement", "", true))
		}
	}

	noAP := ""
	if can(game.ActNoAP) {
		if noAP, err = t.MsgNoAP(u); err != nil {
			return nil, "", err
		}
	}
	return append(forms, sc.form("Refresh", "", true)), noAP, nil
}

// livesHere reports whether the player belongs to the settlement they are
// standing in.
//
// Ruby: user.settlement_id == tile.settlement_id in html_forms.
func (sc *screen) livesHere() (bool, error) {
	here, err := sc.turn.SettlementAt(sc.user.X, sc.user.Y)
	if err != nil || here == nil {
		return false, err
	}
	acct, err := sc.turn.Tx.AccountByID(sc.user.ID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return acct.SettlementID == here.ID, nil
}
