// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"fmt"
	"time"

	"zombiezen.com/go/sqlite"
)

// Settlement is a row of settlements.
type Settlement struct {
	ID          int
	Name        string
	X, Y        int
	Founded     time.Time
	Type        string // village, town, city or metropolis
	Description string
	Motto       string
	Image       string
	// Title is what the leader is called.
	Title string
	// LeaderID is 0 when the settlement has no leader.
	LeaderID int
	Website  string
	// AllowNewUsers lets new players choose to start in the settlement.
	AllowNewUsers bool
}

const settlementColumns = `id, name, x, y, founded, type, description, motto, image,
	title, leader_id, website, allow_new_users`

func (tx *Tx) settlements(query string, args ...any) ([]*Settlement, error) {
	var settlements []*Settlement
	err := tx.query(query, func(stmt *sqlite.Stmt) error {
		settlements = append(settlements, &Settlement{
			ID:            stmt.ColumnInt(0),
			Name:          stmt.ColumnText(1),
			X:             stmt.ColumnInt(2),
			Y:             stmt.ColumnInt(3),
			Founded:       fromUnix(stmt.ColumnInt64(4)),
			Type:          stmt.ColumnText(5),
			Description:   stmt.ColumnText(6),
			Motto:         stmt.ColumnText(7),
			Image:         stmt.ColumnText(8),
			Title:         stmt.ColumnText(9),
			LeaderID:      stmt.ColumnInt(10),
			Website:       stmt.ColumnText(11),
			AllowNewUsers: stmt.ColumnBool(12),
		})
		return nil
	}, args...)
	return settlements, err
}

func (tx *Tx) oneSettlement(query string, args ...any) (*Settlement, error) {
	settlements, err := tx.settlements(query, args...)
	if err != nil {
		return nil, err
	}
	if len(settlements) == 0 {
		return nil, fmt.Errorf("settlement: %w", ErrNotFound)
	}
	return settlements[0], nil
}

// CreateSettlement founds a village with the given name at (x, y) and
// returns its id. Everything else takes its default: no leader, the title
// "Leader", closed to new players. It returns ErrNameTaken if the name is
// in use; names that differ only by case count as the same name.
//
// Ruby: the name check and mysql_insert('settlements', ...) in settle.
func (tx *Tx) CreateSettlement(name string, x, y int, now time.Time) (int, error) {
	_, taken, err := tx.queryInt("SELECT 1 FROM settlements WHERE name = ?", name)
	if err != nil {
		return 0, err
	}
	if taken {
		return 0, fmt.Errorf("settlement %q: %w", name, ErrNameTaken)
	}
	err = tx.exec("INSERT INTO settlements (name, x, y, founded) VALUES (?, ?, ?, ?)",
		name, x, y, unix(now))
	if err != nil {
		return 0, err
	}
	return int(tx.conn.LastInsertRowID()), nil
}

// SettlementByID returns the settlement with the given id, or ErrNotFound.
//
// Ruby: mysql_row('settlements', id) in Settlement#mysql.
func (tx *Tx) SettlementByID(id int) (*Settlement, error) {
	return tx.oneSettlement("SELECT "+settlementColumns+" FROM settlements WHERE id = ?", id)
}

// SettlementByName returns the settlement with the given name, ignoring
// case, or ErrNotFound.
func (tx *Tx) SettlementByName(name string) (*Settlement, error) {
	return tx.oneSettlement("SELECT "+settlementColumns+" FROM settlements WHERE name = ?", name)
}

// AllSettlements returns every settlement, in id order.
//
// Ruby: mysql_select_all('settlements') in tick_change_leader and
// rankings.cgi.
func (tx *Tx) AllSettlements() ([]*Settlement, error) {
	return tx.settlements("SELECT " + settlementColumns + " FROM settlements ORDER BY id")
}

// SettlementsInRect returns the settlements whose totem is in the
// rectangle from (x0, y0) to (x1, y1) inclusive, in id order.
//
// Ruby: mysql_row('settlements', {'x' => range, 'y' => range}) in
// Tile#settlement_id and world.cgi. mysql_row gave nil when more than one
// row matched, so a tile near two totems belonged to neither; that choice
// is a rule, and is left to the caller.
func (tx *Tx) SettlementsInRect(x0, y0, x1, y1 int) ([]*Settlement, error) {
	return tx.settlements("SELECT "+settlementColumns+` FROM settlements
		WHERE x BETWEEN ? AND ? AND y BETWEEN ? AND ? ORDER BY id`, x0, x1, y0, y1)
}

// UpdateSettlement writes every column of a settlement except its id and
// founding date, or returns ErrNotFound.
//
// Ruby: the mysql_update('settlements', ...) calls in settlement.cgi and
// tick_change_leader.
func (tx *Tx) UpdateSettlement(s *Settlement) error {
	err := tx.exec(`UPDATE settlements SET name = ?, x = ?, y = ?, type = ?, description = ?,
		motto = ?, image = ?, title = ?, leader_id = ?, website = ?, allow_new_users = ?
		WHERE id = ?`,
		s.Name, s.X, s.Y, s.Type, s.Description, s.Motto, s.Image, s.Title,
		s.LeaderID, s.Website, s.AllowNewUsers, s.ID)
	if err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("settlement %d: %w", s.ID, ErrNotFound)
	}
	return nil
}

// DeleteSettlement removes a settlement and makes its members homeless.
//
// Ruby: the last two statements of destroy_settlement.
func (tx *Tx) DeleteSettlement(id int) error {
	if err := tx.exec("UPDATE accounts SET settlement_id = 0 WHERE settlement_id = ?", id); err != nil {
		return err
	}
	return tx.exec("DELETE FROM settlements WHERE id = ?", id)
}

// InhabitantIDs returns the ids of the active players who belong to a
// settlement, in order.
//
// Ruby: Settlement#inhabitant_ids.
func (tx *Tx) InhabitantIDs(settlementID int) ([]int, error) {
	var ids []int
	err := tx.query(`SELECT accounts.id FROM accounts JOIN users ON users.id = accounts.id
		WHERE accounts.settlement_id = ? AND users.active = 1 ORDER BY accounts.id`,
		func(stmt *sqlite.Stmt) error {
			ids = append(ids, stmt.ColumnInt(0))
			return nil
		}, settlementID)
	return ids, err
}

// CountSupporters returns how many members of a settlement support a
// player as its leader. A supporter who is knocked out or inactive does not
// count.
//
// Ruby: User#supporters.
func (tx *Tx) CountSupporters(settlementID, candidateID int) (int, error) {
	n, _, err := tx.queryInt(`SELECT COUNT(*) FROM accounts JOIN users ON users.id = accounts.id
		WHERE accounts.settlement_id = ? AND accounts.vote = ?
		AND users.hp > 0 AND users.active = 1`, settlementID, candidateID)
	return n, err
}

// CountSettlements returns the number of settlements.
//
// Ruby: the second COUNT(*) query in index.cgi.
func (tx *Tx) CountSettlements() (int, error) {
	n, _, err := tx.queryInt("SELECT COUNT(*) FROM settlements")
	return n, err
}

// SettlementsOpenToNewUsers returns the settlements a new player may choose
// to start in, in id order.
//
// Ruby: mysql_select('settlements', {'allow_new_users'=>1}) in index.cgi.
func (tx *Tx) SettlementsOpenToNewUsers() ([]*Settlement, error) {
	return tx.settlements("SELECT " + settlementColumns +
		" FROM settlements WHERE allow_new_users = 1 ORDER BY id")
}
