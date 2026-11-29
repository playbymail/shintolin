// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"math"
	"slices"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// Turn is one request's view of the game: the open transaction, the static
// data, the clock, the random source and the player looking. It replaces
// the Ruby globals ($user, $ip_hits) and the fresh process each request
// had; PORTING.md section 5.2.
//
// A Turn holds no cached rows. Everything is read through Tx when asked
// for, so what it says is true after a write in the same transaction.
type Turn struct {
	Tx   *store.Tx
	Data *data.Data
	Now  time.Time
	Rand *Rand
	// Viewer is the logged-in player, or nil on a page anyone may see.
	// Links to players and settlements are styled by their relation to
	// the viewer.
	Viewer *store.User
	// IPHits is how many requests the viewer's address has made today.
	IPHits int
	// Redirect is set by an action that sends the browser to another page
	// instead of showing the game screen: the page's name, such as
	// "settle.cgi". The Ruby set $header['Location'].
	Redirect string
}

// The actions that user_actions offers, besides those named by a building
// or a terrain in the static data (add_fuel, chop_tree, take, ...).
const (
	ActAttack = "attack"
	ActBuild  = "build"
	ActCraft  = "craft"
	ActWrite  = "write"
	ActOffer  = "offer" // offered to the dazed; nothing has ever used it
	ActSearch = "search"
	ActGive   = "give"
	ActUse    = "use"
	ActDrop   = "drop"
	ActSpeak  = "speak"
	ActNoAP   = "no_ap"

	ActTake     = "take"
	ActSow      = "sow"
	ActChopTree = "chop_tree"
	ActHarvest  = "harvest"
	ActAddFuel  = "add_fuel"
	ActFill     = "fill"
	ActWater    = "water"
	ActDig      = "dig"
	ActQuarry   = "quarry"
	ActJoin     = "join"
)

// The relations a player can have to another player or to a settlement.
// They are also the CSS classes of the links.
const (
	RelationAlly    = "ally"
	RelationNeutral = "neutral"
)

// Season returns the season of the turn.
func (t *Turn) Season() data.Season {
	return Season(t.Now)
}

// viewerID returns the viewer's id, or 0 when nobody is logged in.
func (t *Turn) viewerID() int {
	if t.Viewer == nil {
		return 0
	}
	return t.Viewer.ID
}

// CanAct reports whether a player has the AP, and their address the hits,
// to do anything.
//
// Ruby: can_act?.
func (t *Turn) CanAct(u *store.User) bool {
	return u.APTenths > 0 && !OverIPLimit(t.IPHits)
}

// HasSkill reports whether a player has the skill with the given key. The
// empty key stands for "no skill needed", which everyone has.
//
// Ruby: has_skill?, whose nil, 0 and :default all meant no skill.
func (t *Turn) HasSkill(userID int, key string) (bool, error) {
	if key == "" {
		return true, nil
	}
	skill := t.Data.Skills.Key(key)
	if skill == nil {
		return false, nil
	}
	return t.Tx.HasSkill(userID, skill.ID)
}

// Level returns how many skills of one type a player has, or of every type
// when skillType is empty.
//
// Ruby: User#level.
func (t *Turn) Level(userID int, skillType string) (int, error) {
	ids, err := t.Tx.SkillIDs(userID)
	if err != nil {
		return 0, err
	}
	level := 0
	for _, id := range ids {
		if skill := t.Data.Skills.ID(id); skill != nil && (skillType == "" || skill.Type == skillType) {
			level++
		}
	}
	return level, nil
}

// Terrain returns the terrain of a tile. A terrain id the data does not
// know reads as wilderness.
//
// Ruby: Tile#terrain and Tile#data.
func (t *Turn) Terrain(tile store.Tile) *data.Terrain {
	if terrain := t.Data.Terrains.ID(tile.Terrain); terrain != nil {
		return terrain
	}
	return t.Data.Terrains.Key("wilderness")
}

// Building returns the kind of building on a tile, or nil if there is none.
//
// Ruby: Building#exists? and Building#data. A building id the data does
// not know crashed the Ruby; here it is no building.
func (t *Turn) Building(tile store.Tile) *data.Building {
	if tile.BuildingID == 0 {
		return nil
	}
	return t.Data.Buildings.ID(tile.BuildingID)
}

// SettlementAt returns the settlement whose totem pole is close enough to
// (x, y) for the tile to be part of it, or nil.
//
// Ruby: Tile#settlement_id. It looked in the five-by-five square around
// the tile with mysql_row, which gives nothing when more than one row
// matches, so a tile in reach of two totem poles belongs to neither;
// PORTING.md section 7 keeps that.
func (t *Turn) SettlementAt(x, y int) (*store.Settlement, error) {
	near, err := t.Tx.SettlementsInRect(x-2, y-2, x+2, y+2)
	if err != nil || len(near) != 1 {
		return nil, err
	}
	dx, dy := near[0].X-x, near[0].Y-y
	if dx*dx+dy*dy > 5 {
		return nil, nil
	}
	return near[0], nil
}

// homeOf returns the id of the settlement a player belongs to, or 0.
func (t *Turn) homeOf(userID int) (int, error) {
	acct, err := t.Tx.AccountByID(userID)
	if errors.Is(err, store.ErrNotFound) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	return acct.SettlementID, nil
}

// RelationToUser returns the viewer's relation to a player: an ally is the
// viewer or a member of the viewer's settlement.
//
// Ruby: User#relation with a User.
func (t *Turn) RelationToUser(userID int) (string, error) {
	if t.Viewer == nil {
		return RelationNeutral, nil
	}
	if t.Viewer.ID == userID {
		return RelationAlly, nil
	}
	home, err := t.homeOf(t.Viewer.ID)
	if err != nil || home == 0 {
		return RelationNeutral, err
	}
	theirs, err := t.homeOf(userID)
	if err != nil || theirs != home {
		return RelationNeutral, err
	}
	return RelationAlly, nil
}

// RelationToSettlement returns the viewer's relation to a settlement: an
// ally is the viewer's own.
//
// Ruby: User#relation with a Settlement.
func (t *Turn) RelationToSettlement(settlementID int) (string, error) {
	if t.Viewer == nil {
		return RelationNeutral, nil
	}
	home, err := t.homeOf(t.Viewer.ID)
	if err != nil || home == 0 || home != settlementID {
		return RelationNeutral, err
	}
	return RelationAlly, nil
}

// AltitudeMod returns the extra AP for moving between two terrains of
// different heights. ok is false when the move is impossible: more than
// one level up, or more than one level down. userID may be 0 for nobody.
//
// Ruby: altitude_mod.
func (t *Turn) AltitudeMod(dest, start *data.Terrain, userID int) (mod int, ok bool, err error) {
	switch dest.Altitude - start.Altitude {
	case -1, 0:
		return 0, true, nil
	case 1:
		if userID != 0 {
			climber, err := t.HasSkill(userID, "mountaineering")
			if err != nil {
				return 0, false, err
			}
			if climber {
				return 1, true, nil
			}
		}
		return 2, true, nil
	default:
		return 0, false, nil
	}
}

// APCost returns the AP it costs to enter dest. start is the terrain the
// player is leaving, or nil to ignore the difference in height. userID is
// the player, or 0 to price the move for someone with no skills. ok is
// false when the move is impossible.
//
// Ruby: ap_cost. Where the cost depends on skills, the player pays the
// lowest cost they qualify for.
func (t *Turn) APCost(dest, start *data.Terrain, userID int) (ap float64, ok bool, err error) {
	mod := 0
	if start != nil {
		if mod, ok, err = t.AltitudeMod(dest, start, userID); err != nil || !ok {
			return 0, false, err
		}
	}
	cost, found := dest.AP.Default, dest.AP.HasDefault
	if userID != 0 {
		// In key order, so the queries are made in the same order each time.
		for _, key := range sortedKeys(dest.AP.Skills) {
			has, err := t.HasSkill(userID, key)
			if err != nil {
				return 0, false, err
			}
			if v := dest.AP.Skills[key]; has && (!found || v < cost) {
				cost, found = v, true
			}
		}
	}
	if !found {
		return 0, false, nil
	}
	return cost + float64(mod), true, nil
}

// APRecovery returns the AP a player regains each hour where they stand.
// A building's bonus applies to everyone on its tile, inside it or not.
//
// Ruby: ap_recovery.
func (t *Turn) APRecovery(u *store.User) (float64, error) {
	if u.HP == 0 {
		return 1, nil
	}
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return 0, err
	}
	ap := data.APRecovery
	if b := t.Building(tile); b != nil {
		ap += b.APRecovery
	}
	return ap + t.Terrain(tile).APRecovery, nil
}

// The stats of an item that ItemStat can work out.
const (
	StatAccuracy = "accuracy"
	StatEffect   = "effect"
)

// ItemBuildingBonus returns what a stat of an item is multiplied by for a
// player standing on a tile with a building that helps: 1 unless the
// building has a bonus for the item's use and the player has the skill to
// work in it.
//
// Ruby: item_building_bonus, for the :effect and :accuracy stats.
func (t *Turn) ItemBuildingBonus(item *data.Item, stat string, u *store.User) (float64, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return 0, err
	}
	b := t.Building(tile)
	if b == nil || b.UseSkill == "" || item.Use == "" {
		return 1, nil
	}
	if has, err := t.HasSkill(u.ID, b.UseSkill); err != nil || !has {
		return 1, err
	}
	bonuses := b.EffectBonus
	if stat == StatAccuracy {
		bonuses = b.AccuracyBonus
	}
	if bonus, ok := bonuses[item.Use]; ok {
		return bonus, nil
	}
	return 1, nil
}

// ItemStat returns the accuracy or the effect of an item in a player's
// hands: the best value among the skills the player has, times any bonus
// from the building they are in, rounded down. An item without the stat
// has accuracy 100 and effect 0.
//
// Ruby: item_stat. That filtered the shared $Data hash in place with
// delete_if; this only reads.
func (t *Turn) ItemStat(item *data.Item, stat string, u *store.User) (int, error) {
	by, missing := item.Effect, 0
	if stat == StatAccuracy {
		by, missing = item.Accuracy, 100
	}
	if by == nil {
		return missing, nil
	}
	best, found := by.Default, by.HasDefault
	for _, key := range sortedKeys(by.Skills) {
		has, err := t.HasSkill(u.ID, key)
		if err != nil {
			return 0, err
		}
		if v := by.Skills[key]; has && (!found || v > best) {
			best, found = v, true
		}
	}
	if !found {
		// The Ruby crashed here; no item in the data lacks a default.
		return missing, nil
	}
	bonus, err := t.ItemBuildingBonus(item, stat, u)
	if err != nil {
		return 0, err
	}
	return int(math.Floor(best * bonus)), nil
}

// UserActions returns the actions to offer a player standing on tile, in
// the order the Ruby listed them.
//
// Ruby: user_actions. A building's actions are offered to everyone on its
// tile, inside it or not.
func (t *Turn) UserActions(u *store.User, tile store.Tile) []string {
	if !t.CanAct(u) {
		return []string{ActNoAP}
	}
	var acts []string
	if u.HP > 0 {
		acts = append(acts, ActAttack, ActBuild, ActCraft)
		if tile.BuildingID != 0 {
			acts = append(acts, ActWrite)
		}
		if b := t.Building(tile); b != nil {
			acts = append(acts, b.Actions...)
		}
		acts = append(acts, t.Terrain(tile).Actions...)
	} else {
		acts = append(acts, ActOffer)
	}
	return append(acts, ActSearch, ActGive, ActUse, ActDrop, ActSpeak)
}

// Buildable is something a player could build on a tile: a new building,
// or the repair of the one that is there.
type Buildable struct {
	Building *data.Building
	// Repair is true for a repair. The costs below are then a fraction of
	// the building's own; otherwise they are the building's.
	Repair    bool
	BuildAP   int
	BuildXP   int
	Materials map[string]int
}

// Repair returns what it costs to repair the building on a tile, which
// rises with the damage.
//
// Ruby: Building#repair.
func (t *Turn) Repair(b *data.Building, hp int) Buildable {
	multiplier := 0.0
	switch ratio := float64(hp) / float64(b.MaxHP); {
	case ratio < 0.33:
		multiplier = 0.66
	case ratio < 0.67:
		multiplier = 0.33
	}
	r := Buildable{
		Building:  b,
		Repair:    true,
		BuildAP:   int(float64(b.BuildAP) * (multiplier + 0.33)),
		BuildXP:   int(float64(b.BuildXP) * multiplier),
		Materials: make(map[string]int, len(b.Materials)),
	}
	for item, amount := range b.Materials {
		r.Materials[item] = int(float64(amount) * multiplier)
	}
	return r
}

// Improvements returns what could be built on a tile whatever the player's
// skills: the repair of a damaged building, or else every building that
// follows from the one that is there (or from bare ground).
//
// Ruby: Building#improvements.
func (t *Turn) Improvements(tile store.Tile) []Buildable {
	prereq := ""
	if b := t.Building(tile); b != nil {
		if tile.BuildingHP < b.MaxHP {
			return []Buildable{t.Repair(b, tile.BuildingHP)}
		}
		prereq = b.Key
	}
	var list []Buildable
	for b := range t.Data.Buildings.All() {
		if b.Prereq == prereq {
			list = append(list, Buildable{
				Building: b, BuildAP: b.BuildAP, BuildXP: b.BuildXP, Materials: b.Materials,
			})
		}
	}
	return list
}

// BuildList returns the improvements to a tile that a player has the skill
// to build.
//
// Ruby: build_list.
func (t *Turn) BuildList(userID int, tile store.Tile) ([]Buildable, error) {
	var list []Buildable
	for _, b := range t.Improvements(tile) {
		has, err := t.HasSkill(userID, b.Building.BuildSkill)
		if err != nil {
			return nil, err
		}
		if has {
			list = append(list, b)
		}
	}
	return list, nil
}

// CraftList returns the items a player has the skill to craft.
//
// Ruby: craft_list.
func (t *Turn) CraftList(userID int) ([]*data.Item, error) {
	var list []*data.Item
	for item := range t.Data.Items.All() {
		if !item.Craftable {
			continue
		}
		has, err := t.HasSkill(userID, item.CraftSkill)
		if err != nil {
			return nil, err
		}
		if has {
			list = append(list, item)
		}
	}
	return list, nil
}

// ChopTreeAP returns the AP a player pays to chop a tree.
//
// Ruby: chop_tree_ap.
func (t *Turn) ChopTreeAP(userID int) (int, error) {
	if has, err := t.HasSkill(userID, "lumberjack"); err != nil || !has {
		return 8, err
	}
	return 4, nil
}

// HarvestAP returns the AP a player pays to harvest a field.
//
// Ruby: harvest_ap.
func (t *Turn) HarvestAP(userID int) (int, error) {
	n, err := t.Tx.InventoryAmount(userID, t.Data.Items.Key("stone_sickle").ID)
	if err != nil || n <= 0 {
		return 16, err
	}
	return 8, nil
}

// ValidLocation reports whether floor z exists at (x, y): the ground
// anywhere, and the inside of a building that has one.
//
// Ruby: valid_location?.
func (t *Turn) ValidLocation(x, y, z int) (bool, error) {
	tile, err := t.Tx.Tile(x, y)
	if err != nil {
		return false, err
	}
	floors := 0
	if b := t.Building(tile); b != nil {
		floors = b.Floors
	}
	return 0 <= z && z <= floors, nil
}

// TileDir returns the label of the button that takes a player to the tile
// at (x, y): a compass point for a neighbouring tile, "Enter" or "Exit"
// for the player's own, and "" when there is no such move.
//
// Ruby: tile_dir.
func (t *Turn) TileDir(u *store.User, x, y int) (string, error) {
	here := u.X == x && u.Y == y
	switch {
	case u.Z != 0 && here:
		return "Exit", nil
	case u.Z != 0:
		return "", nil
	case !here:
		return OffsetToDir(x-u.X, y-u.Y, 0, false), nil
	}
	if ok, err := t.ValidLocation(x, y, 1); err != nil || !ok {
		return "", err
	}
	return "Enter", nil
}

// sortedKeys returns the keys of m in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
