// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"github.com/playbymail/shintolin/internal/data"
	"zombiezen.com/go/sqlite"
)

// ItemAmount is a number of one kind of item.
type ItemAmount struct {
	ItemID int
	Amount int
}

// changeItems is the logic shared by ChangeInventory and ChangeStockpile.
// where selects the one row for the holder and item, with placeholders
// numbered from ?1 and filled by key; insert adds that row with the amount
// as its last placeholder.
//
// Ruby: mysql_change_inv. A row whose amount reaches zero is kept, as it
// was there; the listing methods leave such rows out.
func (tx *Tx) changeItems(table, where, insert string, key []any, change int) (int, error) {
	_, found, err := tx.queryInt("SELECT amount FROM "+table+" WHERE "+where, key...)
	if err != nil {
		return 0, err
	}
	if found {
		bound := data.MaxItems
		if change < 0 {
			bound = 0
		}
		return tx.bounded(table, "amount", where, key, change, bound)
	}
	if change < 0 {
		// Taking items the holder does not have does nothing.
		return 0, nil
	}
	// The Ruby inserted the amount as given. Nothing gives more than
	// MaxItems at once, so capping it here changes no outcome.
	change = min(change, data.MaxItems)
	args := append(append(make([]any, 0, len(key)+1), key...), change)
	if err := tx.exec(insert, args...); err != nil {
		return 0, err
	}
	return change, nil
}

// ChangeInventory adds change of an item to what a user carries (negative
// to take away) and returns the amount actually added. A user never holds
// fewer than zero or more than data.MaxItems of an item, so the result can
// be smaller than asked: taking 5 from a user with 2 returns -2.
//
// Ruby: mysql_change_inv with a user.
func (tx *Tx) ChangeInventory(userID, itemID, change int) (int, error) {
	return tx.changeItems("inventories",
		"user_id = ?1 AND item_id = ?2",
		"INSERT INTO inventories (user_id, item_id, amount) VALUES (?, ?, ?)",
		[]any{userID, itemID}, change)
}

// ChangeStockpile does for the stockpile on the tile at (x, y) what
// ChangeInventory does for a user. Items dropped on the ground are in the
// tile's stockpile whether or not a stockpile has been built there.
//
// Ruby: mysql_change_inv with a Tile or a Building, and
// mysql_change_stockpile. The latter had no upper limit, but was only used
// by tick_rot_food to turn food into as much rotten food.
func (tx *Tx) ChangeStockpile(x, y, itemID, change int) (int, error) {
	return tx.changeItems("stockpiles",
		"x = ?1 AND y = ?2 AND item_id = ?3",
		"INSERT INTO stockpiles (x, y, item_id, amount) VALUES (?, ?, ?, ?)",
		[]any{x, y, itemID}, change)
}

func (tx *Tx) itemAmounts(query string, args ...any) ([]ItemAmount, error) {
	var items []ItemAmount
	err := tx.query(query, func(stmt *sqlite.Stmt) error {
		items = append(items, ItemAmount{ItemID: stmt.ColumnInt(0), Amount: stmt.ColumnInt(1)})
		return nil
	}, args...)
	return items, err
}

// Inventory returns what a user carries, in item id order. Items the user
// has none of are left out.
func (tx *Tx) Inventory(userID int) ([]ItemAmount, error) {
	return tx.itemAmounts(`SELECT item_id, amount FROM inventories
		WHERE user_id = ? AND amount > 0 ORDER BY item_id`, userID)
}

// InventoryAmount returns how many of an item a user carries.
//
// Ruby: user_item_amount.
func (tx *Tx) InventoryAmount(userID, itemID int) (int, error) {
	n, _, err := tx.queryInt(
		"SELECT amount FROM inventories WHERE user_id = ? AND item_id = ?", userID, itemID)
	return n, err
}

// Stockpile returns the items on the tile at (x, y), in item id order.
// Items there are none of are left out.
//
// Ruby: mysql_select('stockpiles', tile, {'amount' => 0}) in
// search_hidden_items and html_inventory.
func (tx *Tx) Stockpile(x, y int) ([]ItemAmount, error) {
	return tx.itemAmounts(`SELECT item_id, amount FROM stockpiles
		WHERE x = ? AND y = ? AND amount > 0 ORDER BY item_id`, x, y)
}

// StockpileAmount returns how many of an item are on the tile at (x, y).
//
// Ruby: stockpile_item_amount.
func (tx *Tx) StockpileAmount(x, y, itemID int) (int, error) {
	n, _, err := tx.queryInt(
		"SELECT amount FROM stockpiles WHERE x = ? AND y = ? AND item_id = ?", x, y, itemID)
	return n, err
}

// Holding is a row of inventories: some of one item carried by one user.
type Holding struct {
	UserID int
	ItemAmount
}

// Pile is a row of stockpiles: some of one item lying on one tile.
type Pile struct {
	X, Y int
	ItemAmount
}

// AllInventories returns every item every user carries, ordered by user
// and then item. Rows with none of the item are left out.
//
// Ruby: mysql_select_all('inventories') in tick_rot_food.
func (tx *Tx) AllInventories() ([]Holding, error) {
	var all []Holding
	err := tx.query(`SELECT user_id, item_id, amount FROM inventories
		WHERE amount > 0 ORDER BY user_id, item_id`,
		func(stmt *sqlite.Stmt) error {
			all = append(all, Holding{
				UserID:     stmt.ColumnInt(0),
				ItemAmount: ItemAmount{ItemID: stmt.ColumnInt(1), Amount: stmt.ColumnInt(2)},
			})
			return nil
		})
	return all, err
}

// AllStockpiles returns every item on every tile, ordered by y, x and then
// item. Rows with none of the item are left out.
//
// Ruby: mysql_select_all('stockpiles') in tick_rot_food.
func (tx *Tx) AllStockpiles() ([]Pile, error) {
	var all []Pile
	err := tx.query(`SELECT x, y, item_id, amount FROM stockpiles
		WHERE amount > 0 ORDER BY y, x, item_id`,
		func(stmt *sqlite.Stmt) error {
			all = append(all, Pile{
				X: stmt.ColumnInt(0), Y: stmt.ColumnInt(1),
				ItemAmount: ItemAmount{ItemID: stmt.ColumnInt(2), Amount: stmt.ColumnInt(3)},
			})
			return nil
		})
	return all, err
}
