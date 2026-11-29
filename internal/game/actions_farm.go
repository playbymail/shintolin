// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"slices"
	"strconv"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// The actions of the land: dig, fill, sow, water and harvest.
//
// A crop is kept on its tile: the terrain is the wheat field, the tile's
// building hp is the size of the crop, and the tile's hp is how fertile
// the ground is.

// MaxCrop is the largest crop a tile can hold. The Ruby set no limit when
// watering; the column was an unsigned byte, and MySQL stopped it there.
const MaxCrop = 255

// carries reports whether a player has at least one of an item.
//
// Ruby: user_has_item? with one item.
func (t *Turn) carries(userID int, key string) (bool, error) {
	n, err := t.Tx.InventoryAmount(userID, t.Data.Items.Key(key).ID)
	return n > 0, err
}

// Dig has a player with a digging stick dig a hole on their tile. What may
// turn up depends on the terrain.
//
// Ruby: dig. Quirks kept: only a find costs AP (2) and pays XP, so a hole
// with nothing in it is free, though the stick may break either way; and
// the outcome has a space after it, with the news of a broken stick there.
func (t *Turn) Dig(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	terrain := t.Terrain(tile)
	if !slices.Contains(terrain.Actions, ActDig) {
		return "You cannot dig here.", nil
	}
	if has, err := t.carries(u.ID, "digging_stick"); err != nil {
		return "", err
	} else if !has {
		return "You need a digging stick to dig here.", nil
	}

	chances := make([]float64, len(terrain.Dig))
	for i, find := range terrain.Dig {
		chances[i] = float64(find.Odds)
	}
	msg := "You dig a hole, but find nothing of use."
	if i, found := t.Rand.Select(chances, 100); found {
		if item := t.Data.Items.Key(terrain.Dig[i].Item); item != nil {
			if _, err := t.Tx.ChangeInventory(u.ID, item.ID, 1); err != nil {
				return "", err
			}
			if err := t.spendAP(u.ID, 2); err != nil {
				return "", err
			}
			if _, err := t.Tx.GiveXP(u.ID, data.XPWander, 1); err != nil {
				return "", err
			}
			msg = "Digging a hole, you find " + item.Desc + "."
		}
	}
	broke, err := t.breakAttempt(u.ID, t.Data.Items.Key("digging_stick"))
	if err != nil {
		return "", err
	}
	return msg + " " + broke, nil
}

// Fill has a player fill a pot with water where there is some, for 1 AP.
//
// Ruby: fill.
func (t *Turn) Fill(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if !slices.Contains(t.Terrain(tile).Actions, ActFill) {
		return "You cannot fill a pot here.", nil
	}
	if has, err := t.carries(u.ID, "pot"); err != nil {
		return "", err
	} else if !has {
		return "You don't have any container to fill with water.", nil
	}

	if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("water_pot").ID, 1); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("pot").ID, -1); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, 1); err != nil {
		return "", err
	}
	return "You fill a pot with water.", nil
}

// Sow has a player with the skill plant an empty field in Spring, for ten
// of the seed and 15 AP. One sowing in five wears the ground down.
//
// Ruby: sow. Quirks kept: the message left for others says wheat whatever
// was sown, and worn ground is never found to be overfarmed. The Ruby meant
// to turn a field with 1 hp or less into a dirt track, but tested a number
// range against the string the database gave it, which is never true.
// Fixed: "You cannot plant #{item[:plural]}." was shown as written, and an
// item the data does not know crashed; here it does nothing.
func (t *Turn) Sow(u *store.User, item *data.Item) (string, error) {
	if t.Season() != data.Spring {
		return "Crops can only be planted in Spring.", nil
	}
	if has, err := t.HasSkill(u.ID, "agriculture"); err != nil {
		return "", err
	} else if !has {
		return "You have not yet discovered the secrets of agriculture.", nil
	}
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if tile.Terrain != t.Data.Terrains.Key("empty_field").ID {
		return "You cannot plant anything here.", nil
	}
	if item == nil {
		return "", nil
	}
	if !item.Plantable {
		return "You cannot plant " + item.Plural + ".", nil
	}
	if n, err := t.Tx.InventoryAmount(u.ID, item.ID); err != nil {
		return "", err
	} else if n < 10 {
		return "You must have at least ten " + item.Plural + " to plant a field.", nil
	}

	// Possibly decrease the tile's fertility.
	if t.Rand.IntN(5) == 1 {
		if _, err := t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileHP, -1, 0); err != nil {
			return "", err
		}
	}
	// Only the terrain changes: read the tile again so the hp is not put back.
	if tile, err = t.Tx.Tile(u.X, u.Y); err != nil {
		return "", err
	}
	tile.Terrain = t.Data.Terrains.Key("wheat_field").ID
	if err := t.Tx.UpdateTile(tile); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeInventory(u.ID, item.ID, -10); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, 15); err != nil {
		return "", err
	}
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR sowed the field with wheat", u.ID, 0, t.Now); err != nil {
		return "", err
	}
	return "You sow the field with " + item.Plural + ".", nil
}

// Water has a player pour a pot of water on the crop on their tile, for
// 1 AP. In Spring and Summer a small crop may grow by up to 3; a crop of 15
// or more is as likely to be waterlogged, and may lose up to 10.
//
// Ruby: water. Quirks kept: water that grows nothing wears the ground down
// by one, which is every pot poured in Autumn or Winter, and the outcome
// then ends in a space.
func (t *Turn) Water(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if !slices.Contains(t.Terrain(tile).Actions, ActWater) {
		return "You cannot water here.", nil
	}
	if has, err := t.carries(u.ID, "water_pot"); err != nil {
		return "", err
	} else if !has {
		return "You dont have any water.", nil
	}

	growth := 0
	if season := t.Season(); season == data.Spring || season == data.Summer {
		if tile.BuildingHP < 15 {
			growth = t.Rand.IntN(4)
		} else {
			growth = t.Rand.IntN(14) - 10
		}
	}
	if growth > 0 {
		if _, err := t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileBuildingHP, growth, MaxCrop); err != nil {
			return "", err
		}
	} else {
		if _, err := t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileBuildingHP, growth, 0); err != nil {
			return "", err
		}
		if _, err := t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileHP, -1, 0); err != nil {
			return "", err
		}
	}
	if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("water_pot").ID, -1); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("pot").ID, 1); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, 1); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, data.XPHerbal, 1); err != nil {
		return "", err
	}
	msg := "You pour a pot of water on the field. "
	switch {
	case growth > 0:
		msg += "You can almost hear the wheat growing."
	case growth < 0:
		msg += "This area appears to be be waterlogged, damaging the crops."
	}
	return msg, nil
}

// Harvest has a player with the skill and a blade cut up to ten measures
// of wheat from the field on their tile in Autumn. A sickle halves the AP.
// A field with nothing left on it is an empty field again.
//
// Ruby: harvest. Quirks kept: a field with no crop costs its AP and yields
// "0 measures", and no XP is paid.
func (t *Turn) Harvest(u *store.User) (string, error) {
	if t.Season() != data.Autumn {
		return "You must wait until Autumn before the crops can be harvested.", nil
	}
	if has, err := t.HasSkill(u.ID, "agriculture"); err != nil {
		return "", err
	} else if !has {
		return "You have not yet discovered the secrets of agriculture.", nil
	}
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if tile.Terrain != t.Data.Terrains.Key("wheat_field").ID {
		return "There is nothing to harvest here.", nil
	}
	blade := false
	for _, key := range []string{"hand_axe", "stone_axe", "stone_sickle"} {
		has, err := t.carries(u.ID, key)
		if err != nil {
			return "", err
		}
		blade = blade || has
	}
	if !blade {
		return "You need an sickle or an axe to harvest crops.", nil
	}

	ap, err := t.HarvestAP(u.ID)
	if err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, float64(ap)); err != nil {
		return "", err
	}
	cut, err := t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileBuildingHP, -10, 0)
	if err != nil {
		return "", err
	}
	size := -cut
	if tile.BuildingHP-size == 0 {
		tile.BuildingHP = 0
		tile.Terrain = t.Data.Terrains.Key("empty_field").ID
		if err := t.Tx.UpdateTile(tile); err != nil {
			return "", err
		}
	}
	if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("wheat").ID, size); err != nil {
		return "", err
	}
	measures := strconv.Itoa(size) + " measures of wheat from the field"
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR harvested "+measures, u.ID, 0, t.Now); err != nil {
		return "", err
	}
	return "You harvest " + measures + ".", nil
}
