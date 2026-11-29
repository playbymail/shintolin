// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// This file turns the game's state into English. Much of what it returns
// is HTML, as it was in the Ruby: descriptions carry links to players and
// messages carry <b> and <i>. Functions that return HTML say so, and
// escape every piece of text a player supplied (names, descriptions,
// mottos, writing). The body of a stored message is the exception: it is
// HTML already, escaped by the action that stored it. PORTING.md 5.4.

// AAn puts the indefinite article before a word.
//
// Ruby: a_an.
func AAn(s string) string {
	if s != "" && strings.ContainsRune("aeiou", rune(s[0])) {
		return "an " + s
	}
	return "a " + s
}

// IsAre returns the verb for a count.
//
// Ruby: is_are.
func IsAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// Capitalize makes the first letter a capital and the rest lower case, as
// Ruby's String#capitalize does for ASCII.
func Capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

// UpcaseFirst makes the first letter a capital and leaves the rest alone.
//
// Ruby: upcase_first.
func UpcaseFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var smallNumbers = [...]string{
	"no", "one", "two", "three", "four", "five", "six", "seven", "eight",
	"nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen",
	"sixteen", "seventeen", "eighteen", "nineteen", "twenty",
}

// DescribeNumber spells out a number up to 49; anything else is "loads of".
//
// Ruby: describe_number.
func DescribeNumber(n int) string {
	switch {
	case n < 0:
		return "loads of"
	case n <= 20:
		return smallNumbers[n]
	case n < 30:
		return "twenty-" + smallNumbers[n-20]
	case n == 30:
		return "thirty"
	case n < 40:
		return "thirty-" + smallNumbers[n-30]
	case n == 40:
		return "forty"
	case n < 50:
		return "forty-" + smallNumbers[n-40]
	default:
		return "loads of"
	}
}

// DescribeList joins the parts as an English list: "1, 2, 3 and 4".
//
// Ruby: describe_list. That dropped nils, which callers used for "nothing
// to say"; here they leave the part out.
func DescribeList(parts []string) string {
	switch n := len(parts); n {
	case 0:
		return ""
	case 1:
		return parts[0]
	default:
		return strings.Join(parts[:n-1], ", ") + " and " + parts[n-1]
	}
}

// OffsetToDir names the direction of an offset of one step: a compass
// point on the ground, or in and out for a change of floor. It returns ""
// for no movement and for an offset of more than one step.
//
// Ruby: offset_to_dir, whose length was :short ("NW", "In") or :long
// ("Northwest", "inside").
func OffsetToDir(dx, dy, dz int, long bool) string {
	pick := func(short, full string) string {
		if long {
			return full
		}
		return short
	}
	switch dz {
	case 1:
		return pick("In", "inside")
	case -1:
		return pick("Out", "outside")
	case 0:
	default:
		return ""
	}
	if dx < -1 || dx > 1 || dy < -1 || dy > 1 {
		return ""
	}
	short := [3]string{"N", "", "S"}[dy+1] + [3]string{"W", "", "E"}[dx+1]
	if !long || short == "" {
		return short
	}
	full := [3]string{"North", "", "South"}[dy+1] + [3]string{"west", "", "east"}[dx+1]
	return UpcaseFirst(full)
}

// DirToOffset turns the label of a move button into the offset it moves
// by. ok is false for a label that is not a direction.
//
// Ruby: dir_to_offset. Its long compass names never matched, apart from
// "Northwest": `when 'N' || 'North'` tests only 'N'. Nothing sent them.
func DirToOffset(dir string) (dx, dy, dz int, ok bool) {
	switch dir {
	case "NW", "Northwest":
		return -1, -1, 0, true
	case "N":
		return 0, -1, 0, true
	case "NE":
		return 1, -1, 0, true
	case "W":
		return -1, 0, 0, true
	case "":
		return 0, 0, 0, true
	case "E":
		return 1, 0, 0, true
	case "SW":
		return -1, 1, 0, true
	case "S":
		return 0, 1, 0, true
	case "SE":
		return 1, 1, 0, true
	case "Enter", "In", "Up":
		return 0, 0, 1, true
	case "Down", "Exit", "Out":
		return 0, 0, -1, true
	}
	return 0, 0, 0, false
}

// DescribeItems names an amount of an item: "3 logs" or, in the long form,
// "three logs" and "a log". The infix goes between the number and the
// name. No items is the empty string.
//
// Ruby: describe_items.
func DescribeItems(amount int, item *data.Item, long bool, infix string) string {
	switch {
	case amount == 0:
		return ""
	case amount == 1 && long:
		return AAn(item.Name)
	case amount == 1:
		return "1" + infix + item.Name
	case long:
		return DescribeNumber(amount) + infix + item.Plural
	default:
		return strconv.Itoa(amount) + infix + item.Plural
	}
}

// DescribeAnimals names a number of animals of one kind: "wolf" and
// "3 wolves", or in the long form "a wolf" and "three wolves".
//
// Ruby: describe_animals.
func DescribeAnimals(amount int, animal *data.Animal, long bool) string {
	switch {
	case amount == 0:
		return ""
	case amount == 1 && long:
		return AAn(animal.Name)
	case amount == 1:
		return animal.Name
	case long:
		return DescribeNumber(amount) + " " + animal.Plural
	default:
		return strconv.Itoa(amount) + " " + animal.Plural
	}
}

// itemsByID returns the item keys of a materials map in id order. The Ruby
// walked a hash in arbitrary order.
func (t *Turn) itemsByID(amounts map[string]int) []*data.Item {
	items := make([]*data.Item, 0, len(amounts))
	for key := range amounts {
		if item := t.Data.Items.Key(key); item != nil {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b *data.Item) int { return a.ID - b.ID })
	return items
}

// describeRecipe is the shared end of describe_craft: the name, then the
// AP, the tools and the materials in brackets.
func (t *Turn) describeRecipe(name string, ap int, tools []string, materials map[string]int) string {
	var parts []string
	for _, key := range tools {
		if item := t.Data.Items.Key(key); item != nil {
			parts = append(parts, DescribeItems(1, item, true, " "))
		}
	}
	for _, item := range t.itemsByID(materials) {
		parts = append(parts, DescribeItems(materials[item.Key], item, false, " x "))
	}
	return name + " (" + strconv.Itoa(ap) + "ap, " + strings.Join(parts, ", ") + ")"
}

// DescribeCraft describes crafting an item, for the Craft menu:
// "Stone axe (10ap, a hand axe, 1 x stick, 1 x flint)".
//
// Ruby: describe_craft with a row of the item table.
func (t *Turn) DescribeCraft(item *data.Item) string {
	name := Capitalize(item.Name)
	if item.CraftAmount != 0 {
		name = DescribeItems(item.CraftAmount, item, false, " ")
	}
	return t.describeRecipe(name, item.CraftAP, item.Tools, item.Materials)
}

// DescribeBuild describes building or repairing something, for the Build
// menu: "Hut (30ap, a stone axe, 10 x logs)".
//
// Ruby: describe_craft with a row of the building table, or with the
// result of Building#repair. A repair that needs none of a material lists
// it as nothing, leaving a stray comma, as the Ruby did.
func (t *Turn) DescribeBuild(b Buildable) string {
	name := Capitalize(b.Building.Name)
	if b.Repair {
		name = "Repair " + name
	}
	return t.describeRecipe(name, b.BuildAP, b.Building.Tools, b.Materials)
}

// DescribeWeapon describes a weapon in a player's hands, for the Attack
// menu: "Stone axe (20%, 2 dmg)".
//
// Ruby: describe_weapon.
func (t *Turn) DescribeWeapon(item *data.Item, u *store.User) (string, error) {
	accuracy, err := t.ItemStat(item, StatAccuracy, u)
	if err != nil {
		return "", err
	}
	dmg, err := t.ItemStat(item, StatEffect, u)
	if err != nil {
		return "", err
	}
	return Capitalize(item.Name) + " (" + strconv.Itoa(accuracy) + "%, " + strconv.Itoa(dmg) + " dmg)", nil
}

// truncate cuts a description to 140 bytes for a tooltip, as the Ruby did,
// but never through the middle of a character.
func truncate(s string) string {
	const limit = 140
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + "..."
}

// UserLink returns the HTML link to a player's profile, styled by the
// player's relation to the viewer. withDesc puts the player's description
// in the tooltip. A dazed player is always marked so; showHP also shows
// the hp of a player who is hurt.
//
// Ruby: html_userlink and User#link. "Hurt" there means below Max_HP, not below the
// player's own maximum.
func (t *Turn) UserLink(u *store.User, withDesc, showHP bool) (string, error) {
	desc := ""
	if withDesc {
		acct, err := t.Tx.AccountByID(u.ID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
		if acct != nil {
			desc = truncate(acct.Description)
		}
	}
	extra := ""
	switch {
	case u.HP == 0:
		extra = `<span class="small"> [dazed]</span>`
	case showHP && u.HP < data.MaxHP:
		extra = `<span class="small"> [` + strconv.Itoa(u.HP) + "/" + strconv.Itoa(u.MaxHP) + `]</span>`
	}
	relation, err := t.RelationToUser(u.ID)
	if err != nil {
		return "", err
	}
	return `<a href="profile.cgi?id=` + strconv.Itoa(u.ID) + `" class="` + relation +
		`" title="` + html.EscapeString(desc) + `">` + html.EscapeString(u.Name) + `</a>` + extra, nil
}

// userLinkByID is UserLink for a player known only by id. A player who
// does not exist gives the empty string; the Ruby crashed.
func (t *Turn) userLinkByID(id int) (string, error) {
	u, err := t.Tx.UserByID(id)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return t.UserLink(u, false, false)
}

// SettlementLink returns the HTML link to a settlement's page, styled by
// its relation to the viewer, with its description as the tooltip.
//
// Ruby: Settlement#link. That turned double quotes in the description
// into single ones to keep the attribute whole; escaping does that job.
func (t *Turn) SettlementLink(s *store.Settlement) (string, error) {
	desc, err := t.SettlementDescription(s)
	if err != nil {
		return "", err
	}
	relation, err := t.RelationToSettlement(s.ID)
	if err != nil {
		return "", err
	}
	return `<a href="settlement.cgi?id=` + strconv.Itoa(s.ID) + `" class="` + relation +
		`" title="` + html.EscapeString(truncate(desc)) + `" >` + html.EscapeString(s.Name) + `</a>`, nil
}

// SettlementDescription returns what a settlement says of itself, as its
// leader typed it, or a line that names its kind and its region if the
// leader has written nothing.
//
// Ruby: Settlement#description.
func (t *Turn) SettlementDescription(s *store.Settlement) (string, error) {
	if s.Description != "" {
		return s.Description, nil
	}
	region, err := t.SettlementRegion(s)
	if err != nil {
		return "", err
	}
	return "A " + s.Type + " located in " + region + ".", nil
}

// SettlementRegion returns the name of the region a settlement's totem
// pole stands in.
//
// Ruby: Settlement#region_name, by way of Settlement#region_id.
func (t *Turn) SettlementRegion(s *store.Settlement) (string, error) {
	tile, err := t.Tx.Tile(s.X, s.Y)
	if err != nil {
		return "", err
	}
	return t.RegionName(tile), nil
}

// RegionName returns the name of a tile's region, or "" for a region the
// data does not know.
//
// Ruby: Tile#region_name.
func (t *Turn) RegionName(tile store.Tile) string {
	if region := t.Data.Regions.ID(tile.RegionID); region != nil {
		return region.Name
	}
	return ""
}

// LocationBar returns the HTML of the line above the map: the settlement
// the player is in, the region, and the time of year.
//
// Ruby: html_location_box, without the <div> around it.
func (t *Turn) LocationBar(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	bar := ""
	settlement, err := t.SettlementAt(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if settlement != nil {
		link, err := t.SettlementLink(settlement)
		if err != nil {
			return "", err
		}
		bar = link + ", "
	}
	region := t.RegionName(tile)
	if region == "" {
		region = "The Wilderness"
	}
	return bar + html.EscapeString(region) + " - " + Month(t.Now), nil
}

// StockpileContents returns the HTML list of what is stockpiled on a tile:
// "3 logs, 1 stick and 2 flints", each with its description as a tooltip.
//
// Ruby: html_inventory(x, y, " ", :commas, :inline).
func (t *Turn) StockpileContents(x, y int) (string, error) {
	pile, err := t.Tx.Stockpile(x, y)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, held := range pile {
		item := t.Data.Items.ID(held.ItemID)
		if item == nil || held.Amount <= 0 {
			continue
		}
		parts = append(parts, `<div title="`+html.EscapeString(item.Desc)+`" style="display:inline">`+
			html.EscapeString(DescribeItems(held.Amount, item, false, " "))+`</div>`)
	}
	return DescribeList(parts), nil
}

// buildingWriting returns what is written on a building, as plain text, or
// "" for nothing. A totem pole carries its settlement's name, population
// and motto instead of anything a player wrote.
//
// Ruby: Building#writing. A totem pole with no settlement (one within
// reach of a second totem pole) crashed there; here it has no writing.
func (t *Turn) buildingWriting(b *data.Building, tile store.Tile, z int) (string, error) {
	if b.Special != data.SpecialSettlement {
		return t.Tx.Writing(tile.X, tile.Y, z)
	}
	settlement, err := t.SettlementAt(tile.X, tile.Y)
	if err != nil || settlement == nil {
		return "", err
	}
	people, err := t.Tx.InhabitantIDs(settlement.ID)
	if err != nil {
		return "", err
	}
	return settlement.Name + ", population " + strconv.Itoa(len(people)) + ". " + settlement.Motto, nil
}

// DescribeBuilding returns the HTML description of the building on a tile
// as seen from floor z: its state of repair, what it holds, and what is
// written on it. With no building it is the empty string.
//
// Ruby: Building#description.
func (t *Turn) DescribeBuilding(tile store.Tile, z int) (string, error) {
	b := t.Building(tile)
	if b == nil {
		return "", nil
	}
	dmg := ""
	if b.MaxHP > 0 {
		switch ratio := float64(tile.BuildingHP) / float64(b.MaxHP); {
		case ratio < 0:
		case ratio < 0.33:
			dmg = "ruined "
		case ratio < 0.67:
			dmg = "damaged "
		case ratio < 1:
			dmg = "dilapidated "
		}
	}

	var desc string
	switch {
	case z == 0:
		desc = "There is " + AAn(dmg+b.Name) + " here"
	case b.Interior != "":
		desc = b.Interior
	default:
		desc = "You are inside " + AAn(dmg+b.Name)
	}
	// Building#item_storage?
	if slices.Contains(b.Actions, ActTake) {
		contents, err := t.StockpileContents(tile.X, tile.Y)
		if err != nil {
			return "", err
		}
		desc += `, containing <span class="small">` + "\n" + contents + `</span>`
	}
	desc += "."

	writing, err := t.buildingWriting(b, tile, z)
	if err != nil {
		return "", err
	}
	if writing != "" {
		on := "the wall"
		if z == 0 {
			on = "the " + b.Name
		}
		desc += " Written on " + on + ` are the words <i>"` + html.EscapeString(writing) + `"</i>`
	}
	return desc, nil
}

// sign is -1, 0 or 1. Ruby: Integer#to_1.
func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// DescribeTile returns the HTML description of a tile as seen from floor
// z: outside, the terrain in this season and the building; inside, the
// building alone. In the wilderness it also points the way home.
//
// Ruby: Tile#description. At the origin the direction home has no name and
// the sentence reads "to the .".
func (t *Turn) DescribeTile(tile store.Tile, z int) (string, error) {
	building, err := t.DescribeBuilding(tile, z)
	if err != nil || z != 0 {
		return building, err
	}
	terrain := t.Terrain(tile)
	desc := terrain.Describe(t.Season()) + " " + building
	if terrain.Key == "wilderness" {
		dir := OffsetToDir(-sign(tile.X), -sign(tile.Y), 0, true)
		desc += " Civilisation is somewhere to the " + dir + "."
	}
	return desc, nil
}

// animalCount is how many animals of one kind are on a tile.
type animalCount struct {
	animal *data.Animal
	amount int
}

// AnimalsOn counts the animals on a tile by kind, in the order of the
// kinds' ids.
//
// Ruby: values_freqs_hash over the animals of a tile, whose order was
// arbitrary.
func (t *Turn) animalsOn(x, y int) ([]animalCount, error) {
	animals, err := t.Tx.AnimalsAt(x, y)
	if err != nil {
		return nil, err
	}
	amounts := make(map[int]int)
	for _, a := range animals {
		amounts[a.TypeID]++
	}
	var counts []animalCount
	for kind := range t.Data.Animals.All() {
		if n := amounts[kind.ID]; n > 0 {
			counts = append(counts, animalCount{kind, n})
		}
	}
	return counts, nil
}

// AnimalsOnTile lists the animals on a tile for the map: "Wolf",
// "3 deer".
//
// Ruby: the animals part of html_tile.
func (t *Turn) AnimalsOnTile(x, y int) ([]string, error) {
	counts, err := t.animalsOn(x, y)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, c := range counts {
		names = append(names, Capitalize(DescribeAnimals(c.amount, c.animal, false)))
	}
	return names, nil
}

// DescribeAnimalsOnTile returns the sentence about the animals on a tile:
// "A wolf and three deer are here." With none it is the empty string.
//
// Ruby: describe_animals_on_tile.
func (t *Turn) DescribeAnimalsOnTile(x, y int) (string, error) {
	counts, err := t.animalsOn(x, y)
	if err != nil || len(counts) == 0 {
		return "", err
	}
	total := 0
	var parts []string
	for _, c := range counts {
		total += c.amount
		parts = append(parts, DescribeAnimals(c.amount, c.animal, true))
	}
	return Capitalize(DescribeList(parts)) + " " + IsAre(total) + " here.", nil
}

// Others returns the active players on a player's tile and floor, apart
// from the player.
//
// Ruby: the mysql_select('users', ...) with a NOT clause in
// describe_occupants, html_forms and html_tile.
func (t *Turn) Others(u *store.User) ([]*store.User, error) {
	return t.othersAt(u.X, u.Y, u.Z, u.ID)
}

func (t *Turn) othersAt(x, y, z, omit int) ([]*store.User, error) {
	users, err := t.Tx.UsersAt(x, y, z)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(users, func(o *store.User) bool { return o.ID == omit }), nil
}

// DescribeOccupants returns the HTML sentence naming the other players
// where a player stands: "Standing here are Ug and Og." A player with the
// triage skill also sees how hurt they are.
//
// Ruby: describe_occupants.
func (t *Turn) DescribeOccupants(u *store.User) (string, error) {
	others, err := t.Others(u)
	if err != nil || len(others) == 0 {
		return "", err
	}
	showHP, err := t.HasSkill(u.ID, "triage")
	if err != nil {
		return "", err
	}
	links := make([]string, 0, len(others))
	for _, o := range others {
		link, err := t.UserLink(o, true, showHP)
		if err != nil {
			return "", err
		}
		links = append(links, link)
	}
	return "Standing here " + IsAre(len(others)) + " " + DescribeList(links) + ".", nil
}

// DescribeLocation returns the HTML description of where a player is: the
// tile, the animals on it (seen only from outside) and the other players.
//
// Ruby: describe_location.
func (t *Turn) DescribeLocation(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	desc, err := t.DescribeTile(tile, u.Z)
	if err != nil {
		return "", err
	}
	if u.Z == 0 {
		animals, err := t.DescribeAnimalsOnTile(u.X, u.Y)
		if err != nil {
			return "", err
		}
		desc += " " + animals
	}
	occupants, err := t.DescribeOccupants(u)
	if err != nil {
		return "", err
	}
	return desc + " " + occupants, nil
}

// YouOrHim returns the HTML naming a player to the viewer: you in bold
// when they are the viewer, and otherwise the player's name, as a link
// if link is set. A player who does not exist is the empty string.
//
// Ruby: you_or_him (and you_or_her, which called it).
func (t *Turn) YouOrHim(himID int, you string, link bool) (string, error) {
	if t.viewerID() == himID {
		return "<b>" + you + "</b>", nil
	}
	him, err := t.Tx.UserByID(himID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	if !link {
		return html.EscapeString(him.Name), nil
	}
	return t.UserLink(him, false, false)
}

var (
	actorAfterStop  = regexp.MustCompile(`(\. *)\$ACTOR`)
	targetAfterStop = regexp.MustCompile(`(\. *)\$TARGET`)
)

// InsertNames fills in the $ACTOR and $TARGET placeholders of a message
// for the viewer, with "You" at the start of a sentence and "you" within
// one. The actor is a player. The target is the player targetID, or, when
// targetID is 0, the HTML in targetName ("the deer").
//
// Ruby: insert_names, whose target was either an Integer or a string.
// A message read back from the database with no target there had its
// $TARGET replaced by "0"; pass "0" as targetName to do the same.
func (t *Turn) InsertNames(msg string, actorID, targetID int, targetName string, link bool) (string, error) {
	capActor, err := t.YouOrHim(actorID, "You", link)
	if err != nil {
		return "", err
	}
	actor, err := t.YouOrHim(actorID, "you", link)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(msg, "$ACTOR") {
		msg = capActor + strings.TrimPrefix(msg, "$ACTOR")
	}
	msg = replaceAfterStop(actorAfterStop, msg, "$ACTOR", capActor)
	msg = strings.ReplaceAll(msg, "$ACTOR", actor)

	capTarget, target := targetName, targetName
	if targetID != 0 {
		if capTarget, err = t.YouOrHim(targetID, "You", link); err != nil {
			return "", err
		}
		if target, err = t.YouOrHim(targetID, "you", link); err != nil {
			return "", err
		}
	}
	msg = replaceAfterStop(targetAfterStop, msg, "$TARGET", capTarget)
	return strings.ReplaceAll(msg, "$TARGET", target), nil
}

// replaceAfterStop replaces a placeholder that follows a full stop, keeping
// the stop and the spaces. The replacement is literal; a name may hold "$".
func replaceAfterStop(re *regexp.Regexp, msg, placeholder, with string) string {
	return re.ReplaceAllStringFunc(msg, func(match string) string {
		return strings.TrimSuffix(match, placeholder) + with
	})
}

// DescribeMessage returns the HTML of a stored message as the viewer
// should read it, ending with how long ago it was. A message of a type
// that is never shown is the empty string.
//
// Ruby: describe_message. One difference: a whisper to nobody, overheard,
// read "Ugmumbled something"; it has its space now.
func (t *Turn) DescribeMessage(m store.Message) (string, error) {
	viewer := t.viewerID()
	quote := ` <i>"` + m.Text + `"</i>`
	var desc string
	var err error

	// said is the shared shape of talk and shout.
	said := func(verb string) (string, error) {
		who, err := t.YouOrHim(m.SpeakerID, "You", true)
		if err != nil {
			return "", err
		}
		s := who + " " + verb + quote
		if m.TargetID != 0 {
			to, err := t.YouOrHim(m.TargetID, "you", true)
			if err != nil {
				return "", err
			}
			s += " to " + to
		}
		return s, nil
	}

	switch m.Type {
	case store.MsgTalk:
		desc, err = said("said")
	case store.MsgShout:
		desc, err = said("shouted")
	case store.MsgWhisper:
		desc, err = t.describeWhisper(m, viewer, quote)
	case store.MsgGame:
		desc = m.Text
	case store.MsgDistant:
		desc = "Someone nearby shouted" + quote
	case store.MsgPersistent, store.MsgAction, store.MsgSlashMe:
		desc, err = t.InsertNames(m.Text, m.SpeakerID, m.TargetID, "0", true)
	case store.MsgChat:
		var who string
		who, err = t.userLinkByID(m.SpeakerID)
		desc = who + ": " + m.Text
	default:
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return desc + `<span class="time"> ` + Ago(m.Time, t.Now) + `.</span>`, nil
}

// describeWhisper is the whisper branch of describe_message: only the two
// people involved learn what was said.
func (t *Turn) describeWhisper(m store.Message, viewer int, quote string) (string, error) {
	if m.TargetID == 0 && viewer == m.SpeakerID {
		return "<b>You</b> mumbled something under your breath", nil
	}
	speaker, err := t.userLinkByID(m.SpeakerID)
	if err != nil {
		return "", err
	}
	switch {
	case m.TargetID == 0:
		return speaker + " mumbled something under their breath", nil
	case m.TargetID == viewer:
		return speaker + " whispered" + quote + " to <b>you</b>", nil
	}
	target, err := t.userLinkByID(m.TargetID)
	if err != nil {
		return "", err
	}
	if viewer == m.SpeakerID {
		return "<b>You</b> whispered" + quote + " to " + target, nil
	}
	return speaker + " whispered something to " + target, nil
}

// The messages shown above the description of the location.

// MsgDazed is shown to a player with no hp. Ruby: msg_dazed.
const MsgDazed = "You are dazed. Until you are revived, " +
	"your actions are limited and you will regain AP more slowly."

// MsgTired is shown to a player with no AP. Ruby: msg_tired.
const MsgTired = "Totally exhausted, you collapse where you stand."

// MsgNoAP returns the text shown in place of the action buttons to a
// player who cannot act, saying how long the wait is.
//
// Ruby: msg_no_ap.
func (t *Turn) MsgNoAP(u *store.User) (string, error) {
	recovery, err := t.APRecovery(u)
	if err != nil {
		return "", err
	}
	msg := "You must wait for your AP to recover (about "
	if hours := int(-float64(u.APTenths) / 10 / recovery); hours != 0 {
		msg += strconv.Itoa(hours) + " hours, "
	}
	return msg + strconv.Itoa(MinutesToHour(t.Now)) + " minutes) before you can act.", nil
}
