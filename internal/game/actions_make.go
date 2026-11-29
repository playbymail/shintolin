// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"slices"
	"strconv"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// The actions that make things: craft, build, repair, chop tree, quarry
// and add fuel.

// SettlePage is where the browser is sent to name a new settlement.
const SettlePage = "settle.cgi"

// hasTools reports whether a player carries at least one of each tool.
//
// Ruby: user_has_item? with an array.
func (t *Turn) hasTools(userID int, tools []string) (bool, error) {
	for _, key := range tools {
		item := t.Data.Items.Key(key)
		if item == nil {
			continue
		}
		n, err := t.Tx.InventoryAmount(userID, item.ID)
		if err != nil || n <= 0 {
			return false, err
		}
	}
	return true, nil
}

// hasMaterials reports whether a player carries the amount of each
// material.
//
// Ruby: user_has_item? with a hash.
func (t *Turn) hasMaterials(userID int, materials map[string]int) (bool, error) {
	for _, item := range t.itemsByID(materials) {
		n, err := t.Tx.InventoryAmount(userID, item.ID)
		if err != nil || n < materials[item.Key] {
			return false, err
		}
	}
	return true, nil
}

// describeTools lists tools in words: "a hand axe and a stone".
//
// Ruby: describe_items_list with an array, in the long form.
func (t *Turn) describeTools(tools []string) string {
	var parts []string
	for _, key := range tools {
		if item := t.Data.Items.Key(key); item != nil {
			parts = append(parts, DescribeItems(1, item, true, " "))
		}
	}
	return DescribeList(parts)
}

// describeMaterials lists materials in words, in id order: "twenty sticks
// and five staves". A material of which none is needed is an empty entry
// in the list, as it was.
//
// Ruby: describe_items_list with a hash, in the long form.
func (t *Turn) describeMaterials(materials map[string]int) string {
	var parts []string
	for _, item := range t.itemsByID(materials) {
		parts = append(parts, DescribeItems(materials[item.Key], item, true, " "))
	}
	return DescribeList(parts)
}

// needs checks that a player carries the tools and the materials for a
// piece of work. If they do not, it returns what to tell them: "You need
// a hand axe to build a stone axe."
//
// Ruby: the two user_has_item? tests shared by craft, can_build? and
// repair.
func (t *Turn) needs(userID int, tools []string, materials map[string]int, what string) (string, error) {
	if ok, err := t.hasTools(userID, tools); err != nil {
		return "", err
	} else if !ok {
		return "You need " + t.describeTools(tools) + " to " + what + ".", nil
	}
	if ok, err := t.hasMaterials(userID, materials); err != nil {
		return "", err
	} else if !ok {
		return "You need " + t.describeMaterials(materials) + " to " + what + ".", nil
	}
	return "", nil
}

// useMaterials takes the materials of a piece of work from a player.
func (t *Turn) useMaterials(userID int, materials map[string]int) error {
	for _, item := range t.itemsByID(materials) {
		if _, err := t.Tx.ChangeInventory(userID, item.ID, -materials[item.Key]); err != nil {
			return err
		}
	}
	return nil
}

// breakTools gives each tool its chance to break, and returns what to tell
// the player: a space for each tool, followed by the news if it broke.
//
// Ruby: break_attempt with an array.
func (t *Turn) breakTools(userID int, tools []string) (string, error) {
	msg := ""
	for _, key := range tools {
		item := t.Data.Items.Key(key)
		if item == nil {
			continue
		}
		broke, err := t.breakAttempt(userID, item)
		if err != nil {
			return "", err
		}
		msg += " " + broke
	}
	return msg, nil
}

// xpKind returns the kind of XP a piece of work pays: craft XP unless the
// data says otherwise.
func xpKind(kind string) string {
	if kind == "" {
		return data.XPCraft
	}
	return kind
}

// Craft has a player make an item out of materials they carry, with the
// tools, the skill and the building the item calls for.
//
// Ruby: craft. Quirks kept: what is missing is needed "to build" the item,
// and the workshop's craft_ap_bonus is never applied. An item the data
// does not know crashed; here it does nothing.
func (t *Turn) Craft(u *store.User, item *data.Item) (string, error) {
	if item == nil {
		return "", nil
	}
	if !item.Craftable {
		return "That item cannot be crafted.", nil
	}
	if has, err := t.HasSkill(u.ID, item.CraftSkill); err != nil {
		return "", err
	} else if !has {
		return "You do not have the required skills to craft that.", nil
	}
	if b := t.Data.Buildings.Key(item.CraftBuilding); b != nil {
		tile, err := t.Tx.Tile(u.X, u.Y)
		if err != nil {
			return "", err
		}
		if tile.BuildingID != b.ID {
			return "You must be in the vicinity of " + AAn(b.Name) + " to craft " + AAn(item.Name) + ".", nil
		}
	}
	if msg, err := t.needs(u.ID, item.Tools, item.Materials, "build "+AAn(item.Name)); err != nil || msg != "" {
		return msg, err
	}

	if err := t.useMaterials(u.ID, item.Materials); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, xpKind(item.CraftXPType), t.Rand.ToInt(item.CraftXP)); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, float64(item.CraftAP)); err != nil {
		return "", err
	}
	amount := item.CraftAmount
	if amount == 0 {
		amount = 1
	}
	if _, err := t.Tx.ChangeInventory(u.ID, item.ID, amount); err != nil {
		return "", err
	}
	for _, extra := range t.itemsByID(item.ExtraProducts) {
		if _, err := t.Tx.ChangeInventory(u.ID, extra.ID, item.ExtraProducts[extra.Key]); err != nil {
			return "", err
		}
	}
	broke, err := t.breakTools(u.ID, item.Tools)
	if err != nil {
		return "", err
	}
	return "You craft " + DescribeItems(amount, item, true, " ") + "." + broke, nil
}

// buildingsNear counts the buildings of one kind within a distance of the
// tile at (x, y), the tile itself included.
//
// Ruby: buildings_in_radius.
func (t *Turn) buildingsNear(x, y, radiusSquared int, b *data.Building) (int, error) {
	r := 0
	for (r+1)*(r+1) <= radiusSquared {
		r++
	}
	tiles, err := t.Tx.TilesInRect(x-r, y-r, x+r, y+r)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, tile := range tiles {
		dx, dy := tile.X-x, tile.Y-y
		if tile.BuildingID == b.ID && dx*dx+dy*dy <= radiusSquared {
			n++
		}
	}
	return n, nil
}

// CanSettle reports whether a settlement may be founded at (x, y): there
// must be no totem pole within twenty tiles, and three huts in view. The
// message is what to tell the player either way.
//
// Ruby: can_settle?. The complaint about huts reads "There are only 1
// huts", as it did: its verb agrees with the number of totem poles.
func (t *Turn) CanSettle(x, y int) (bool, string, error) {
	totems, err := t.buildingsNear(x, y, 400, t.Data.Buildings.Key("totem"))
	if err != nil {
		return false, "", err
	}
	if totems > 0 {
		return false, "There " + IsAre(totems) + " already " + strconv.Itoa(totems) + " settlements near here; " +
			"there must be no other totem poles within a 20-tile radius to build a new totem.", nil
	}
	huts, err := t.buildingsNear(x, y, 5, t.Data.Buildings.Key("hut"))
	if err != nil {
		return false, "", err
	}
	if huts < 3 {
		return false, "There " + IsAre(totems) + " only " + strconv.Itoa(huts) + " huts near here; " +
			"there must be at least three huts within your field of view (excluding corners) " +
			"to build a new totem pole.", nil
	}
	return true, "This looks like a fine spot to build a settlement. " +
		"Please choose a name for your new community.", nil
}

// canBuild checks that a player may put a building on a tile. It returns
// what to tell them if they may not, and "" if they may.
//
// Ruby: can_build?.
func (t *Turn) canBuild(u *store.User, tile store.Tile, b *data.Building) (string, error) {
	name := AAn(b.Name)
	if has, err := t.HasSkill(u.ID, b.BuildSkill); err != nil {
		return "", err
	} else if !has {
		return "You don't have the required skills to build " + name + ".", nil
	}

	terrain := t.Terrain(tile)
	var fits bool
	switch {
	case b.Special == data.SpecialTerrain:
		fits = terrain.Key == "grassland" || terrain.Key == "cleared_wood"
	case b.Size == "large":
		fits = terrain.BuildLarge
	default:
		fits = terrain.BuildSmall
	}
	prereq := 0
	if p := t.Data.Buildings.Key(b.Prereq); p != nil {
		prereq = p.ID
	}
	if !fits || tile.BuildingID != prereq {
		return "You cannot build " + name + " here.", nil
	}

	if b.SettlementLevel != "" {
		settlement, err := t.SettlementAt(tile.X, tile.Y)
		if err != nil {
			return "", err
		}
		if settlement == nil {
			return Capitalize(name) + " can only be built in an established settlement.", nil
		}
	}
	return t.needs(u.ID, b.Tools, b.Materials, "build "+name)
}

// Build has a player put up a building on their tile, or repair the one
// that is there when that is the building asked for. A field or a dirt
// track changes the terrain instead. A totem pole is not built here: the
// player is sent to name the settlement, and settling builds it.
//
// Ruby: build. A building the data does not know crashed, as did asking
// for building 0 on an empty tile; here they do nothing.
func (t *Turn) Build(u *store.User, buildingID int) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if tile.BuildingID == buildingID {
		return t.repair(u, tile)
	}
	b := t.Data.Buildings.ID(buildingID)
	if b == nil {
		return "", nil
	}
	if msg, err := t.canBuild(u, tile, b); err != nil || msg != "" {
		return msg, err
	}

	switch b.Special {
	case data.SpecialSettlement:
		ok, msg, err := t.CanSettle(tile.X, tile.Y)
		if err != nil || !ok {
			return msg, err
		}
		t.Redirect = SettlePage
		return "...should be automatically redirected to settle.cgi...", nil
	case data.SpecialTerrain:
		tile.Terrain = t.Data.Terrains.Key(b.TerrainType).ID
		tile.HP = 0
		if b.BuildHP != nil {
			tile.HP = *b.BuildHP
		}
	default:
		tile.BuildingID, tile.BuildingHP = b.ID, b.MaxHP
		if b.BuildHP != nil {
			tile.BuildingHP = *b.BuildHP
		}
	}
	if err := t.Tx.UpdateTile(tile); err != nil {
		return "", err
	}
	if err := t.useMaterials(u.ID, b.Materials); err != nil {
		return "", err
	}
	broke, err := t.breakTools(u.ID, b.Tools)
	if err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, xpKind(b.BuildXPType), b.BuildXP); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, float64(b.BuildAP)); err != nil {
		return "", err
	}
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR built "+AAn(b.Name), u.ID, 0, t.Now); err != nil {
		return "", err
	}
	return b.BuildMsg + broke, nil
}

// repair has a player restore the building on their tile to full hp. The
// worse the damage, the more it costs.
//
// Ruby: repair. A building that needs no repair is repaired all the same,
// for a third of the AP it cost to build and no materials; only a forged
// form asks for that.
func (t *Turn) repair(u *store.User, tile store.Tile) (string, error) {
	b := t.Building(tile)
	if b == nil {
		return "", nil
	}
	r := t.Repair(b, tile.BuildingHP)
	if has, err := t.HasSkill(u.ID, b.BuildSkill); err != nil {
		return "", err
	} else if !has {
		return "You don't have the required skills to repair the " + b.Name + ".", nil
	}
	if msg, err := t.needs(u.ID, b.Tools, r.Materials, "repair the "+b.Name); err != nil || msg != "" {
		return msg, err
	}

	tile.BuildingHP = b.MaxHP
	if err := t.Tx.UpdateTile(tile); err != nil {
		return "", err
	}
	if err := t.useMaterials(u.ID, r.Materials); err != nil {
		return "", err
	}
	broke, err := t.breakTools(u.ID, b.Tools)
	if err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, xpKind(b.BuildXPType), r.BuildXP); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, float64(r.BuildAP)); err != nil {
		return "", err
	}
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR repaired "+AAn(b.Name), u.ID, 0, t.Now); err != nil {
		return "", err
	}
	return "You repair the " + b.Name + ". " + broke, nil
}

// thinned maps a terrain with trees to what it becomes when enough of them
// are felled. The empty key stands for bare ground: a cleared wood, or a
// dirt track where the tile has been searched bare.
//
// Ruby: the case in chop_tree, which named the terrains by id.
var thinned = map[string]string{
	"pine_forest_3": "pine_forest_2",
	"pine_forest_2": "pine_forest_1",
	"pine_forest_1": "",
	"thick_forest":  "forest",
	"forest":        "woodland",
	"woodland":      "",
}

// ChopTree has a player with an axe fell a tree on their tile for a log.
// About one tree in eight thins the forest.
//
// Ruby: chop_tree.
func (t *Turn) ChopTree(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	terrain := t.Terrain(tile)
	if !slices.Contains(terrain.Actions, ActChopTree) {
		return "There are no trees here.", nil
	}
	if u.Z != 0 {
		return "You cannot chop down trees while inside.", nil
	}
	axe := false
	for _, key := range []string{"hand_axe", "stone_axe"} {
		n, err := t.Tx.InventoryAmount(u.ID, t.Data.Items.Key(key).ID)
		if err != nil {
			return "", err
		}
		axe = axe || n > 0
	}
	if !axe {
		return "You need an axe to chop down trees.", nil
	}

	ap, err := t.ChopTreeAP(u.ID)
	if err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, float64(ap)); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, data.XPWander, 2); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("log").ID, 1); err != nil {
		return "", err
	}
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR chopped down a tree", u.ID, 0, t.Now); err != nil {
		return "", err
	}
	msg := "You chop down a tree, taking the heavy log."
	if t.Rand.Float64() >= 0.12 {
		return msg, nil
	}

	next, ok := thinned[terrain.Key]
	if !ok {
		// The Ruby set the terrain to NULL here; every terrain with trees
		// is in the table.
		return msg, nil
	}
	if next == "" {
		next = "cleared_wood"
		if tile.HP == 0 {
			next = "dirt_track"
		}
	}
	tile.Terrain = t.Data.Terrains.Key(next).ID
	if err := t.Tx.UpdateTile(tile); err != nil {
		return "", err
	}
	return msg + " The tree cover in this area has been reduced.", nil
}

// Quarry has a player with a pick and the skill work at a rock face for
// 4 AP. Half the time a boulder comes free.
//
// Ruby: quarry. The outcome ends in a space, as it did, with the news of
// a broken pick after it.
func (t *Turn) Quarry(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if !slices.Contains(t.Terrain(tile).Actions, ActQuarry) {
		return "You cannot quarry here.", nil
	}
	if has, err := t.HasSkill(u.ID, "quarrying"); err != nil {
		return "", err
	} else if !has {
		return "You do not have the required skills to quarry.", nil
	}
	pick := t.Data.Items.Key("bone_pick")
	if n, err := t.Tx.InventoryAmount(u.ID, pick.ID); err != nil {
		return "", err
	} else if n <= 0 {
		return "You need a pick to quarry here.", nil
	}

	if err := t.spendAP(u.ID, 4); err != nil {
		return "", err
	}
	msg := "You chip away at the rock face, but fail to remove anything."
	if t.Rand.Float64() < 0.5 {
		msg = "Chipping away at the rock face, you manage to work free a large boulder."
		if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("boulder").ID, 1); err != nil {
			return "", err
		}
		if _, err := t.Tx.GiveXP(u.ID, data.XPCraft, t.Rand.ToInt(2.5)); err != nil {
			return "", err
		}
	}
	broke, err := t.breakAttempt(u.ID, pick)
	if err != nil {
		return "", err
	}
	return msg + " " + broke, nil
}

// AddFuel has a player throw a stick on the fire on their tile for 1 AP,
// which adds one to its hp. A fire of more than 30 hp is too hot to feed.
//
// Ruby: add_fuel. It stored an action message with no target, "$ACTOR
// threw a stick on the fire", which no page could show; it is not stored.
func (t *Turn) AddFuel(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	b := t.Building(tile)
	if b == nil || !slices.Contains(b.Actions, ActAddFuel) {
		return "There's nothing to add fuel to here.", nil
	}
	if tile.BuildingHP > 30 {
		return "The fire is very large and is too hot to approach.", nil
	}
	stick := t.Data.Items.Key("stick")
	if n, err := t.Tx.InventoryAmount(u.ID, stick.ID); err != nil {
		return "", err
	} else if n <= 0 {
		return "You don't have any sticks to add to the fire.", nil
	}

	if _, err := t.Tx.ChangeInventory(u.ID, stick.ID, -1); err != nil {
		return "", err
	}
	tile.BuildingHP++
	if err := t.Tx.UpdateTile(tile); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, data.XPWander, 1); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, 1); err != nil {
		return "", err
	}
	return "You throw a stick on the fire.", nil
}
