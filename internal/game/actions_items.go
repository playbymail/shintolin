// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"html"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// The actions that move items about: search, drop, take and give.
//
// In all of them an item the data does not know does nothing, and an
// amount below zero counts as zero. The Ruby passed the amount straight to
// mysql_change_inv, where a negative one ran the transfer backwards:
// "drop -5" made five of anything out of thin air, and "give -5" picked
// another player's pocket. PORTING.md section 7.

// resourceMsg tells a player how rich a tile is, from the total of the
// odds of finding something there. Only a forager can tell more than that
// a tile is bare.
//
// Ruby: the hp_msg of search. Its bands were ranges of whole numbers, so a
// total such as 10.5 fell between two of them, the message was nil, and
// adding it to the outcome crashed. The bands meet here.
func resourceMsg(total float64, forager bool) string {
	switch {
	case total <= 0:
		return "This area appears to have been picked clean."
	case !forager:
		return ""
	case total < 11:
		return "This area appears to have very limited resources."
	case total < 21:
		return "This area appears to have limited resources."
	case total < 31:
		return "This area appears to have average resources."
	default:
		return "This area appears to have abundant resources."
	}
}

// Search has a player look for something useful on their tile, for 1 AP.
// What can be found depends on the terrain; the odds fall in the lean
// seasons and as the tile is picked over. Finding an item may wear the
// tile down. With nothing found, the player may instead come across items
// someone dropped there.
//
// Ruby: search.
func (t *Turn) Search(u *store.User) (string, error) {
	if err := t.spendAP(u.ID, 1); err != nil {
		return "", err
	}
	if u.Z != 0 {
		return "You look around the building, but find nothing of use.", nil
	}
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	finds := t.Terrain(tile).Search
	if len(finds) == 0 {
		return "There appears to be nothing to find here.", nil
	}

	season := t.Season()
	chances := make([]float64, len(finds))
	total := 0.0
	for i, find := range finds {
		odds := float64(find.Odds)
		if item := t.Data.Items.Key(find.Item); item != nil {
			if mod, ok := item.SeasonMod[season]; ok {
				odds *= mod
			}
		}
		switch tile.HP {
		case 0:
			odds = 0
		case 1:
			odds *= 0.5
		case 2:
			odds *= 0.75
		}
		chances[i] = odds
		total += odds
	}
	forager, err := t.HasSkill(u.ID, "foraging")
	if err != nil {
		return "", err
	}
	resources := resourceMsg(total, forager)

	i, found := t.Rand.Select(chances, 100)
	if !found {
		msg, err := t.searchHiddenItems(u, tile)
		if err != nil {
			return "", err
		}
		if msg == "" {
			msg = "Searching the area, you find nothing of use."
		}
		return msg + " " + resources, nil
	}
	item := t.Data.Items.Key(finds[i].Item)
	if item == nil {
		// Not an item but something to tell the player.
		return finds[i].Message, nil
	}

	if t.Rand.Float64() < data.SearchDmgChance {
		// Unmapped wilderness has no row to wear down.
		if _, err := t.Tx.ChangeTileStat(tile.X, tile.Y, store.TileHP, -1, 0); err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	if _, err := t.Tx.ChangeInventory(u.ID, item.ID, 1); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, data.XPWander, 1); err != nil {
		return "", err
	}
	return "Searching the area, you find " + item.Desc + ". " + resources, nil
}

// searchHiddenItems may turn up items lying on the ground: the more of an
// item there is, the likelier it is found, and a hundred are certain to
// be. The player picks up at most ten. It returns "" when nothing turns
// up. A proper stockpile is not searched.
//
// Ruby: search_hidden_items.
func (t *Turn) searchHiddenItems(u *store.User, tile store.Tile) (string, error) {
	if storesItems(t.Building(tile)) {
		return "", nil
	}
	pile, err := t.Tx.Stockpile(tile.X, tile.Y)
	if err != nil {
		return "", err
	}
	chances := make([]float64, len(pile))
	for i, held := range pile {
		chances[i] = float64(held.Amount)
	}
	i, found := t.Rand.Select(chances, 100)
	if !found {
		return "", nil
	}
	item := t.Data.Items.ID(pile[i].ItemID)
	if item == nil {
		return "", nil
	}
	taken, err := t.Tx.ChangeStockpile(tile.X, tile.Y, item.ID, -10)
	if err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeInventory(u.ID, item.ID, -taken); err != nil {
		return "", err
	}
	return "Searching the area, you find " + DescribeItems(-taken, item, true, " ") +
		" which someone has abandoned.", nil
}

// Drop has a player put items on the ground, where a search may find them.
// It costs nothing. A player drops no more than they have.
//
// Ruby: drop. Dropping nothing reads "You drop .", as it did.
func (t *Turn) Drop(u *store.User, item *data.Item, amount int) (string, error) {
	if item == nil {
		return "", nil
	}
	dropped, err := t.Tx.ChangeInventory(u.ID, item.ID, -max(amount, 0))
	if err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeStockpile(u.X, u.Y, item.ID, -dropped); err != nil {
		return "", err
	}
	return "You drop " + DescribeItems(-dropped, item, true, " ") + ".", nil
}

// Take has a player take items from the stockpile on their tile, for 1 AP.
// A stockpile in a settlement serves only its citizens.
//
// Ruby: take.
func (t *Turn) Take(u *store.User, amount int, item *data.Item) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if !storesItems(t.Building(tile)) {
		return "There is nothing you can take here.", nil
	}
	settlement, err := t.SettlementAt(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if settlement != nil {
		home, err := t.homeOf(u.ID)
		if err != nil {
			return "", err
		}
		if home != settlement.ID {
			return "You are not a citizen of " + html.EscapeString(settlement.Name) +
				", and cannot take items from their stockpile.", nil
		}
	}
	if item == nil {
		return "", nil
	}

	taken, err := t.Tx.ChangeStockpile(u.X, u.Y, item.ID, -max(amount, 0))
	if err != nil {
		return "", err
	}
	if taken == 0 {
		return "There aren't any " + item.Plural + " on the stockpile.", nil
	}
	if _, err := t.Tx.ChangeInventory(u.ID, item.ID, -taken); err != nil {
		return "", err
	}
	desc := DescribeItems(-taken, item, true, " ")
	if err := t.spendAP(u.ID, 1); err != nil {
		return "", err
	}
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR took "+desc+" from the stockpile", u.ID, 0, t.Now); err != nil {
		return "", err
	}
	return "You take " + desc + " from the stockpile.", nil
}

// Give has a player hand items to another player on the same tile and
// floor, or leave them on the stockpile of their tile, for 1 AP. With no
// target, or one that does not exist, nothing happens.
//
// Ruby: give. Quirks kept: giving costs its AP and leaves its message even
// when the giver has none of the item ("You give  to Og."), and whatever
// would take the receiver past Max_Items of an item is lost. An animal as
// the target crashed the Ruby; here nothing happens.
func (t *Turn) Give(u *store.User, target Target, amount int, item *data.Item) (string, error) {
	var receiver *store.User
	name := ""
	switch target.Kind {
	case TargetUser:
		r, err := t.Tx.UserByID(target.ID)
		if errors.Is(err, store.ErrNotFound) {
			return "", nil
		} else if err != nil {
			return "", err
		}
		receiver, name = r, html.EscapeString(r.Name)
		if r.X != u.X || r.Y != u.Y || r.Z != u.Z {
			return name + " is not in the vicinity.", nil
		}
	case TargetBuilding:
		tile, err := t.Tx.Tile(target.X, target.Y)
		if err != nil {
			return "", err
		}
		b := t.Building(tile)
		if b == nil {
			return "", nil
		}
		name = "the " + b.Name
		if tile.X != u.X || tile.Y != u.Y {
			return name + " is not in the vicinity.", nil
		}
		if !storesItems(b) {
			return "You cannot leave items in " + name + ".", nil
		}
	default:
		return "", nil
	}
	if item == nil {
		return "", nil
	}

	given, err := t.Tx.ChangeInventory(u.ID, item.ID, -max(amount, 0))
	if err != nil {
		return "", err
	}
	desc := DescribeItems(-given, item, true, " ")
	if receiver != nil {
		if _, err := t.Tx.ChangeInventory(receiver.ID, item.ID, -given); err != nil {
			return "", err
		}
		_, err = t.Tx.PutMessage(store.MsgAction, "$ACTOR gave "+desc+" to $TARGET", u.ID, receiver.ID, t.Now)
	} else {
		if _, err := t.Tx.ChangeStockpile(u.X, u.Y, item.ID, -given); err != nil {
			return "", err
		}
		_, err = t.Tx.PutMessage(store.MsgPersistent, "$ACTOR dropped "+desc+" on the stockpile", u.ID, 0, t.Now)
	}
	if err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, 1); err != nil {
		return "", err
	}
	return "You give " + desc + " to " + name + ".", nil
}
