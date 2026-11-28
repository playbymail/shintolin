// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strconv"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// Move takes a player one step: across the map when dz is 0, and otherwise
// in or out of the building on their tile.
//
// Ruby: move. Each offset must be -1, 0 or 1; the Ruby threw "bad number"
// and the request died, and here it is ErrBadMove. Quirks kept:
//
//   - A player inside a building with no inside (they were in a building
//     that has since gone) may walk straight off the tile.
//   - Going in or out costs 1 AP whatever the terrain, and is allowed with
//     any AP at all.
//   - An offset of nothing at all is a move onto the player's own tile, at
//     the full cost: "You head .".
func (t *Turn) Move(u *store.User, dx, dy, dz int) (string, error) {
	for _, d := range [...]int{dx, dy, dz} {
		if d < -1 || d > 1 {
			return "", ErrBadMove
		}
	}
	weight, err := t.Weight(u.ID)
	if err != nil {
		return "", err
	}
	if weight > data.MaxWeight {
		return "You are over-encumbered and cannot move.", nil
	}
	here, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}

	if dz != 0 {
		z := u.Z + dz
		if ok, err := t.ValidLocation(u.X, u.Y, z); err != nil || !ok {
			return "You cannot move there.", err
		}
		if err := t.Tx.SetPosition(u.ID, u.X, u.Y, z); err != nil {
			return "", err
		}
		if err := t.spendAP(u.ID, 1); err != nil {
			return "", err
		}
		switch z {
		case 0:
			return "You head outside.", nil
		case 1:
			return "You head inside.", nil
		}
		return "You move to floor " + strconv.Itoa(z), nil
	}

	dir := OffsetToDir(dx, dy, 0, true)
	if b := t.Building(here); u.Z != 0 && b != nil && b.Floors != 0 {
		return "You must leave the building before you can move " + dir + ".", nil
	}
	dest, err := t.Tx.Tile(u.X+dx, u.Y+dy)
	if err != nil {
		return "", err
	}
	terrain := t.Terrain(dest)
	ap, ok, err := t.APCost(terrain, t.Terrain(here), u.ID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "You cannot move there.", nil
	}
	if err := t.spendAP(u.ID, ap); err != nil {
		return "", err
	}
	if terrain.XP != 0 {
		if _, err := t.Tx.GiveXP(u.ID, data.XPWander, t.Rand.ToInt(terrain.XP)); err != nil {
			return "", err
		}
	}
	if err := t.Tx.SetPosition(u.ID, dest.X, dest.Y, 0); err != nil {
		return "", err
	}
	return "You head " + dir + ".", nil
}
