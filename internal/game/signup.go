// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package game holds the rules of Shintolin. It knows nothing of HTTP and
// writes no SQL: it works on the rows the store hands it, inside the
// transaction its caller opened.
//
// It replaces the game logic of functions.rb. Each function names the Ruby
// it came from.
package game

import (
	"errors"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

const (
	// StartingNoobcakes is the food a new player begins with: three days'
	// worth, edible only at level one.
	StartingNoobcakes = 9

	// wildSpawn is the side of the square around the origin in which a
	// player who joins no settlement starts: rand(40) - 20 on each axis.
	wildSpawn = 40
	// settlementSpawn is the side of the square around a settlement's
	// totem in which its new players start: rand(5) - 2 on each axis.
	settlementSpawn = 5
	// spawnTries is how many tiles are tried for one a new player can
	// walk off before the last of them is taken as it is.
	spawnTries = 100
)

// NewPlayer is what Signup needs to create a player.
type NewPlayer struct {
	Name string
	// PasswordHash is the password as it will be stored.
	PasswordHash string
	Email        string
	// SettlementID is the settlement the player asked to start in, or 0.
	SettlementID int
}

// Signup creates a player and returns the new id. It returns
// store.ErrNameTaken if the name is in use.
//
// A player who asks for a settlement that takes new players joins it and
// starts within two tiles of its totem. Anyone else, including a player who
// asks for a settlement that does not exist or is closed, joins nothing and
// starts within twenty tiles of the origin.
//
// The starting tile is one a player with no skills may enter: not deep
// water, and not a cliff face. The Ruby did not check, so a new player
// could begin in the middle of a lake and never leave it (PORTING.md
// section 7). Tiles are picked at random until one will do; when the first
// will, the dice are thrown exactly as the Ruby threw them.
//
// Ruby: signup.cgi from the Settlement lookup onwards. The checks on the
// form before that are in the web package.
func Signup(tx *store.Tx, d *data.Data, rng *Rand, now time.Time, p NewPlayer) (int, error) {
	n := store.NewUser{Name: p.Name, Password: p.PasswordHash, Email: p.Email, Now: now}

	var settlement *store.Settlement
	if p.SettlementID != 0 {
		s, err := tx.SettlementByID(p.SettlementID)
		switch {
		case err == nil:
			settlement = s
		case !errors.Is(err, store.ErrNotFound):
			return 0, err
		}
	}
	if settlement != nil && settlement.AllowNewUsers {
		n.SettlementID = settlement.ID
	}
	for range spawnTries {
		if n.SettlementID != 0 {
			n.X = settlement.X + rng.IntN(settlementSpawn) - settlementSpawn/2
			n.Y = settlement.Y + rng.IntN(settlementSpawn) - settlementSpawn/2
		} else {
			n.X = rng.IntN(wildSpawn) - wildSpawn/2
			n.Y = rng.IntN(wildSpawn) - wildSpawn/2
		}
		ok, err := canStartAt(tx, d, n.X, n.Y)
		if err != nil {
			return 0, err
		}
		if ok {
			break
		}
	}

	id, err := tx.CreateUser(n)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ChangeInventory(id, d.Items.Key("noobcake").ID, StartingNoobcakes); err != nil {
		return 0, err
	}
	return id, nil
}

// canStartAt reports whether a new player may start on a tile: whether its
// terrain can be entered by a player with no skills. A tile that is not on
// the map is wilderness, which can.
func canStartAt(tx *store.Tx, d *data.Data, x, y int) (bool, error) {
	tile, err := tx.Tile(x, y)
	if err != nil {
		return false, err
	}
	terrain := d.Terrains.ID(tile.Terrain)
	if terrain == nil {
		terrain = d.Terrains.Key("wilderness")
	}
	return terrain.AP.HasDefault, nil
}
