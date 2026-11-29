// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// ErrUnknownTickGroup is returned for a group of ticks that does not exist.
const ErrUnknownTickGroup = cerrs.Error("unknown tick group")

// TickGroup names a group of ticks that run together on one schedule.
//
// Ruby: the three cron scripts, crons-ap.rb, crons-hunger.rb and
// crons-day.rb.
type TickGroup string

const (
	// TickAP runs every hour, on the hour.
	TickAP TickGroup = "ap"
	// TickHunger runs at 00:00, 08:00 and 16:00 UTC.
	TickHunger TickGroup = "hunger"
	// TickDay runs at 00:00 UTC.
	TickDay TickGroup = "day"
)

// TickGroups lists the groups in the order they run when more than one is
// due at the same moment.
var TickGroups = []TickGroup{TickAP, TickHunger, TickDay}

// Period returns how often the group runs. Every period divides a day, and
// the runs are counted from midnight UTC. An unknown group has no period.
//
// Ruby: the schedules in cronjobs.
func (g TickGroup) Period() time.Duration {
	switch g {
	case TickAP:
		return time.Hour
	case TickHunger:
		return 8 * time.Hour
	case TickDay:
		return 24 * time.Hour
	}
	return 0
}

// Boundary returns the latest moment at or before now when the group was
// due to run.
func (g TickGroup) Boundary(now time.Time) time.Time {
	secs := int64(g.Period() / time.Second)
	if secs == 0 {
		return now
	}
	unix := now.Unix()
	return time.Unix(unix-((unix%secs)+secs)%secs, 0).UTC()
}

// Tick runs every tick of a group, in the order the cron script ran them.
// The turn needs no viewer.
//
// Ruby: crons-ap.rb, crons-hunger.rb and crons-day.rb.
func (t *Turn) Tick(g TickGroup) error {
	var ticks []func() error
	switch g {
	case TickAP:
		ticks = []func() error{t.TickRestoreAP, t.TickCampfires, t.TickMoveAnimals}
	case TickHunger:
		ticks = []func() error{t.TickHunger}
	case TickDay:
		ticks = []func() error{
			t.TickChangeLeader, t.TickGrowFields, t.TickInactive, t.TickRestoreSearch, t.TickRestoreIP,
			t.TickSpawnAnimals, t.TickTerrainTransitions, t.TickRotFood, t.TickDamageBuildings,
		}
	default:
		return fmt.Errorf("%q: %w", string(g), ErrUnknownTickGroup)
	}
	for _, tick := range ticks {
		if err := tick(); err != nil {
			return err
		}
	}
	return nil
}

// tileMessage leaves a message on the ground floor of a tile, from nobody.
//
// Ruby: the mysql_insert('messages', ...) calls in the ticks.
func (t *Turn) tileMessage(typ, text string, x, y int) error {
	_, err := t.Tx.InsertMessage(store.Message{Type: typ, Text: text, X: x, Y: y, Time: t.Now})
	return err
}

// TickRestoreAP gives every active player the AP they recover in an hour
// where they stand.
//
// Ruby: tick_restore_ap.
func (t *Turn) TickRestoreAP() error {
	users, err := t.Tx.ActiveUsers()
	if err != nil {
		return err
	}
	for _, u := range users {
		ap, err := t.APRecovery(u)
		if err != nil {
			return err
		}
		if _, err := t.Tx.ChangeAP(u.ID, int(math.Round(ap*10))); err != nil {
			return err
		}
	}
	return nil
}

// TickCampfires burns every campfire down by one hp, one time in two. A
// fire with one hp left burns away, and one that had five is seen to get
// low.
//
// Ruby: tick_campfires. The fire is removed there and not destroyed, so
// what was written on it stays on the tile.
func (t *Turn) TickCampfires() error {
	tiles, err := t.Tx.TilesWithBuilding(t.Data.Buildings.Key("campfire").ID)
	if err != nil {
		return err
	}
	for _, tile := range tiles {
		if t.Rand.IntN(2) != 0 {
			continue
		}
		hp, msg := tile.BuildingHP, ""
		switch {
		case hp <= 1:
			tile.BuildingID, tile.BuildingHP = 0, 0
			msg = "The campfire burned away to nothing"
		default:
			tile.BuildingHP--
			if hp == 5 {
				msg = "The campfire began to get low"
			}
		}
		if err := t.Tx.UpdateTile(tile); err != nil {
			return err
		}
		if msg != "" {
			if err := t.tileMessage(store.MsgGame, msg, tile.X, tile.Y); err != nil {
				return err
			}
		}
	}
	return nil
}

// TickMoveAnimals lets every animal wander one tile.
//
// Ruby: tick_move_animals. An animal of a kind the data does not know
// crashed it; here such an animal stays where it is.
func (t *Turn) TickMoveAnimals() error {
	animals, err := t.Tx.AllAnimals()
	if err != nil {
		return err
	}
	for _, a := range animals {
		species := t.Data.Animals.ID(a.TypeID)
		if species == nil {
			continue
		}
		if _, err := t.moveAnimal(a, species); err != nil {
			return err
		}
	}
	return nil
}

// The damage of going hungry.
const (
	hungerDays    = 24 * time.Hour // how long ago a player may have acted and still get hungry
	starveHP      = 3              // hp lost by a starving player
	starveMaxHP   = 2              // max hp lost by a starving player
	starveMaxHPTo = 25             // the least max hp starving leaves
)

// TickHunger makes the players who are in play hungrier: the active ones
// who have acted in the last day or whose AP is not exactly full. One who
// has no hunger left eats a piece of food if they carry any, and otherwise
// loses 3 hp and 2 max hp.
//
// Ruby: tick_hunger. Food eaten this way keeps the damage off and nothing
// more: it does not raise the player's hunger, so they eat again at the
// next tick.
func (t *Turn) TickHunger() error {
	users, err := t.Tx.UsersInPlay(data.MaxAP*10, t.Now.Add(-hungerDays))
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.Hunger != 0 {
			if _, err := t.Tx.ChangeUserStat(u.ID, store.UserHunger, -1, 0); err != nil {
				return err
			}
			continue
		}
		ate, err := t.autoEat(u)
		if err != nil {
			return err
		}
		if ate {
			continue
		}
		hp, err := t.Tx.ChangeUserStat(u.ID, store.UserHP, -starveHP, 0)
		if err != nil {
			return err
		}
		maxHP, err := t.Tx.ChangeUserStat(u.ID, store.UserMaxHP, -starveMaxHP, starveMaxHPTo)
		if err != nil {
			return err
		}
		// A max hp that was already below 25 is raised to it, and the
		// message then reports a loss of less than nothing.
		for _, lost := range []struct {
			amount int
			what   string
		}{{hp, "hp"}, {maxHP, "max hp"}} {
			if lost.amount == 0 {
				continue
			}
			msg := "$ACTOR, weakened by lack of food, lost <b>" + strconv.Itoa(-lost.amount) + " " + lost.what + "</b>"
			if _, err := t.Tx.PutMessage(store.MsgAction, msg, u.ID, u.ID, t.Now); err != nil {
				return err
			}
		}
	}
	return nil
}

// autoEat has a hungry player eat one of the first kind of food they carry,
// and reports whether they had any.
//
// Ruby: the "if user has food, auto eat" loop in tick_hunger. It walked
// the foods in hash order; here they are tried in id order.
func (t *Turn) autoEat(u *store.User) (bool, error) {
	for item := range t.Data.Items.All() {
		if item.Use != data.UseFood {
			continue
		}
		n, err := t.Tx.InventoryAmount(u.ID, item.ID)
		if err != nil {
			return false, err
		}
		if n <= 0 {
			continue
		}
		if _, err := t.Tx.ChangeInventory(u.ID, item.ID, -1); err != nil {
			return false, err
		}
		_, err = t.Tx.PutMessage(store.MsgAction,
			"Feeling hungry, $ACTOR ate "+AAn(item.Name), u.ID, u.ID, t.Now)
		return true, err
	}
	return false, nil
}

// TickChangeLeader makes the resident with the most supporters the leader
// of each settlement. With no supporters at all there is no leader, and
// among equals the one who signed up first leads.
//
// Ruby: tick_change_leader.
func (t *Turn) TickChangeLeader() error {
	settlements, err := t.Tx.AllSettlements()
	if err != nil {
		return err
	}
	for _, s := range settlements {
		ids, err := t.Tx.InhabitantIDs(s.ID)
		if err != nil {
			return err
		}
		leader, most := 0, 0
		for _, id := range ids {
			n, err := t.Tx.CountSupporters(s.ID, id)
			if err != nil {
				return err
			}
			if n > most {
				leader, most = id, n
			}
		}
		s.LeaderID = leader
		if err := t.Tx.UpdateSettlement(s); err != nil {
			return err
		}
	}
	return nil
}

// tickCropLimit is the most a crop grows to by itself.
const tickCropLimit = 200

// TickGrowFields grows every crop by three times the hp of its tile, in
// Summer only.
//
// Ruby: tick_grow_fields.
func (t *Turn) TickGrowFields() error {
	if t.Season() != data.Summer {
		return nil
	}
	tiles, err := t.Tx.TilesWithTerrain(t.Data.Terrains.Key("wheat_field").ID)
	if err != nil {
		return err
	}
	for _, tile := range tiles {
		if _, err := t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileBuildingHP, tile.HP*3, tickCropLimit); err != nil {
			return err
		}
	}
	return nil
}

// idleDays is how long a player may do nothing and stay active.
const idleDays = 5 * 24 * time.Hour

// TickInactive marks the players who have done nothing for five days as
// inactive. They come back with their next action.
//
// Ruby: tick_inactive.
func (t *Turn) TickInactive() error {
	return t.Tx.DeactivateIdle(t.Now.Add(-idleDays))
}

// TickRestoreSearch gives each mapped tile its chance (ten in a hundred,
// unless its terrain says otherwise) of getting back one hp, up to three.
//
// Ruby: tick_restore_search. A dirt track would instead become grassland
// with one hp, but the data gives a dirt track no chance at all, so that
// never happens; tracks grow over in TickTerrainTransitions.
func (t *Turn) TickRestoreSearch() error {
	tiles, err := t.Tx.AllTiles()
	if err != nil {
		return err
	}
	track, grass := t.Data.Terrains.Key("dirt_track"), t.Data.Terrains.Key("grassland")
	for _, tile := range tiles {
		odds := 10
		if terrain := t.Data.Terrains.ID(tile.Terrain); terrain != nil && terrain.RestoreOdds != nil {
			odds = *terrain.RestoreOdds
		}
		if t.Rand.IntN(100) >= odds {
			continue
		}
		if tile.Terrain == track.ID {
			tile.HP, tile.Terrain = 1, grass.ID
			err = t.Tx.UpdateTile(tile)
		} else {
			_, err = t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileHP, 1, 3)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// TickRestoreIP lets every address make a new day's requests.
//
// Ruby: tick_restore_ip.
func (t *Turn) TickRestoreIP() error {
	return t.Tx.ResetIPHits()
}

// TickSpawnAnimals adds animals to each region that has them, on tiles
// where they can live. A region gets none of an animal until it has 300
// tiles of that animal's habitat.
//
// Ruby: tick_spawn_animals and habitats. The whole-number division by 300
// is PORTING.md section 7's; regions and animals are taken in id order.
func (t *Turn) TickSpawnAnimals() error {
	for region := range t.Data.Regions.All() {
		if len(region.AnimalsPer100) == 0 {
			continue
		}
		tiles, err := t.Tx.TilesInRegion(region.ID)
		if err != nil {
			return err
		}
		for species := range t.Data.Animals.All() {
			rate, ok := region.AnimalsPer100[species.Key]
			if !ok {
				continue
			}
			var habitat []store.Tile
			for _, tile := range tiles {
				if class := t.Terrain(tile).Class; class != "" && slices.Contains(species.Habitats, class) {
					habitat = append(habitat, tile)
				}
			}
			spawn := float64(len(habitat)/300) * rate * (t.Rand.Float64() + 0.5)
			freq := spawn / float64(len(habitat))
			for _, tile := range habitat {
				if t.Rand.Float64() >= freq {
					continue
				}
				_, err := t.Tx.InsertAnimal(store.Animal{TypeID: species.ID, X: tile.X, Y: tile.Y, HP: species.MaxHP})
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// TickTerrainTransitions gives each mapped tile whose terrain turns into
// another its chance of doing so, which depends on the season: forest
// thickens, tracks and fallow fields grow over, and wheat dies in Winter.
//
// Ruby: tick_terrain_transitions.
func (t *Turn) TickTerrainTransitions() error {
	tiles, err := t.Tx.AllTiles()
	if err != nil {
		return err
	}
	season := t.Season()
	for _, tile := range tiles {
		terrain := t.Data.Terrains.ID(tile.Terrain)
		if terrain == nil || terrain.Transition == "" || terrain.TransitionOdds == nil {
			continue
		}
		if t.Rand.IntN(100) >= terrain.TransitionOdds.For(season) {
			continue
		}
		tile.Terrain = t.Data.Terrains.Key(terrain.Transition).ID
		if err := t.Tx.UpdateTile(tile); err != nil {
			return err
		}
	}
	return nil
}

// TickRotFood turns some of the food in every inventory and on every tile
// into rotten food: each piece has data.FoodRotChance of going off.
//
// Ruby: tick_rot_food.
func (t *Turn) TickRotFood() error {
	rotten := t.Data.Items.Key("rotten_food").ID
	// rots returns how much of a holding goes off.
	rots := func(held store.ItemAmount) int {
		if item := t.Data.Items.ID(held.ItemID); item == nil || item.Use != data.UseFood {
			return 0
		}
		return t.Rand.Binomial(held.Amount, data.FoodRotChance)
	}

	invs, err := t.Tx.AllInventories()
	if err != nil {
		return err
	}
	for _, inv := range invs {
		n := rots(inv.ItemAmount)
		if n == 0 {
			continue
		}
		if _, err := t.Tx.ChangeInventory(inv.UserID, inv.ItemID, -n); err != nil {
			return err
		}
		if _, err := t.Tx.ChangeInventory(inv.UserID, rotten, n); err != nil {
			return err
		}
	}

	piles, err := t.Tx.AllStockpiles()
	if err != nil {
		return err
	}
	for _, pile := range piles {
		n := rots(pile.ItemAmount)
		if n == 0 {
			continue
		}
		if _, err := t.Tx.ChangeStockpile(pile.X, pile.Y, pile.ItemID, -n); err != nil {
			return err
		}
		if _, err := t.Tx.ChangeStockpile(pile.X, pile.Y, rotten, n); err != nil {
			return err
		}
	}
	return nil
}

// TickDamageBuildings sends a storm across one region in ten. Each
// building in its path takes up to 9 damage, two times in three; a totem
// pole takes none. A building with no more hp than the damage is destroyed.
//
// Ruby: tick_damage_buildings. A building the data does not know crashed
// it; here the storm passes such a building by.
func (t *Turn) TickDamageBuildings() error {
	for region := range t.Data.Regions.All() {
		if t.Rand.Float64() > 0.1 {
			continue
		}
		tiles, err := t.Tx.TilesInRegion(region.ID)
		if err != nil {
			return err
		}
		for _, tile := range tiles {
			if tile.BuildingID == 0 {
				continue
			}
			dmg := t.Rand.IntN(15) - 5
			if dmg <= 0 {
				continue
			}
			b := t.Building(tile)
			if b == nil || b.Special == data.SpecialSettlement {
				continue
			}
			v := victim{kind: TargetBuilding, tile: tile, building: b, hp: tile.BuildingHP}
			if _, err := t.dealDamage(v, dmg); err != nil {
				return err
			}
			msg := "A storm blew across " + region.Name + ", doing " + strconv.Itoa(dmg) + " damage to " + AAn(b.Name)
			if err := t.tileMessage(store.MsgPersistent, msg, tile.X, tile.Y); err != nil {
				return err
			}
		}
	}
	return nil
}
