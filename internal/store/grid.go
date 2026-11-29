// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"fmt"

	"zombiezen.com/go/sqlite"
)

// Tile is a row of grid. BuildingID 0 means there is no building.
type Tile struct {
	X, Y       int
	RegionID   int
	HP         int
	Terrain    int
	BuildingID int
	BuildingHP int
	// Exists is false for a tile that has no row. Such a tile is
	// wilderness, and updates to it do nothing.
	Exists bool
}

// The values an unknown tile reads as: wilderness in The Wilderness.
// PORTING.md section 7 lists this as behaviour to preserve.
const (
	wildernessTerrain = 3
	wildernessRegion  = 3
	wildernessHP      = 3
)

const tileColumns = "x, y, region_id, hp, terrain, building_id, building_hp"

func scanTile(stmt *sqlite.Stmt) Tile {
	return Tile{
		X:          stmt.ColumnInt(0),
		Y:          stmt.ColumnInt(1),
		RegionID:   stmt.ColumnInt(2),
		HP:         stmt.ColumnInt(3),
		Terrain:    stmt.ColumnInt(4),
		BuildingID: stmt.ColumnInt(5),
		BuildingHP: stmt.ColumnInt(6),
		Exists:     true,
	}
}

// Unmapped returns what the tile at (x, y) reads as when it has no row:
// wilderness with full hp and no building, and Exists false. It is for
// callers that have read a rectangle with TilesInRect and must fill in the
// tiles that query left out.
func Unmapped(x, y int) Tile {
	return Tile{
		X: x, Y: y,
		RegionID: wildernessRegion,
		HP:       wildernessHP,
		Terrain:  wildernessTerrain,
	}
}

// Tile returns the tile at (x, y). A tile with no row comes back as
// wilderness with full hp and no building, and Exists false.
//
// Ruby: mysql_tile.
func (tx *Tx) Tile(x, y int) (Tile, error) {
	tile := Unmapped(x, y)
	err := tx.query("SELECT "+tileColumns+" FROM grid WHERE x = ? AND y = ?",
		func(stmt *sqlite.Stmt) error {
			tile = scanTile(stmt)
			return nil
		}, x, y)
	return tile, err
}

// TilesInRect returns the tiles that have rows in the rectangle from
// (x0, y0) to (x1, y1) inclusive, ordered by y and then x. Tiles with no
// row are wilderness and are left out.
//
// Ruby: mysql_select('grid', {'x' => range, 'y' => range}) in world.cgi.
// It is also the one query per map that PORTING.md section 5.4 asks for.
func (tx *Tx) TilesInRect(x0, y0, x1, y1 int) ([]Tile, error) {
	var tiles []Tile
	err := tx.query("SELECT "+tileColumns+` FROM grid
		WHERE x BETWEEN ? AND ? AND y BETWEEN ? AND ? ORDER BY y, x`,
		func(stmt *sqlite.Stmt) error {
			tiles = append(tiles, scanTile(stmt))
			return nil
		}, x0, x1, y0, y1)
	return tiles, err
}

// tiles runs a query that selects tiles.
func (tx *Tx) tiles(query string, args ...any) ([]Tile, error) {
	var tiles []Tile
	err := tx.query(query, func(stmt *sqlite.Stmt) error {
		tiles = append(tiles, scanTile(stmt))
		return nil
	}, args...)
	return tiles, err
}

// AllTiles returns every tile that has a row, ordered by y and then x.
//
// Ruby: mysql_select_all('grid') in the daily ticks.
func (tx *Tx) AllTiles() ([]Tile, error) {
	return tx.tiles("SELECT " + tileColumns + " FROM grid ORDER BY y, x")
}

// TilesWithBuilding returns the tiles that have the given building, ordered
// by y and then x.
//
// Ruby: mysql_select('grid', {'building_id'=>5}) in tick_campfires.
func (tx *Tx) TilesWithBuilding(buildingID int) ([]Tile, error) {
	return tx.tiles("SELECT "+tileColumns+" FROM grid WHERE building_id = ? ORDER BY y, x", buildingID)
}

// TilesWithTerrain returns the tiles of the given terrain, ordered by y and
// then x.
//
// Ruby: mysql_select('grid', {'terrain'=>91}) in tick_grow_fields.
func (tx *Tx) TilesWithTerrain(terrainID int) ([]Tile, error) {
	return tx.tiles("SELECT "+tileColumns+" FROM grid WHERE terrain = ? ORDER BY y, x", terrainID)
}

// TilesInRegion returns the tiles of a region that have rows, ordered by y
// and then x.
//
// Ruby: the mysql_select('grid', {'region_id'=>...}) calls in
// tick_spawn_animals and tick_damage_buildings. Those also chose by terrain
// or by building in the query; the caller does that here.
func (tx *Tx) TilesInRegion(regionID int) ([]Tile, error) {
	return tx.tiles("SELECT "+tileColumns+" FROM grid WHERE region_id = ? ORDER BY y, x", regionID)
}

// SetTile writes the whole of a tile, creating its row if there is none.
// Only the map editor and tests create tiles.
//
// Ruby: the mysql_insert and mysql_update of 'grid' in edit-map.cgi.
func (tx *Tx) SetTile(t Tile) error {
	return tx.exec(`INSERT INTO grid (x, y, region_id, hp, terrain, building_id, building_hp)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (x, y) DO UPDATE SET
			region_id = excluded.region_id, hp = excluded.hp, terrain = excluded.terrain,
			building_id = excluded.building_id, building_hp = excluded.building_hp`,
		t.X, t.Y, t.RegionID, t.HP, t.Terrain, t.BuildingID, t.BuildingHP)
}

// UpdateTile writes the whole of a tile that already has a row. If it has
// none, nothing is written and UpdateTile returns ErrNotFound: actions on
// unmapped wilderness never bring a tile into being.
//
// Ruby: mysql_update('grid', {x, y}, {...}), which silently changed no
// rows in that case. Callers porting such a call may ignore ErrNotFound.
func (tx *Tx) UpdateTile(t Tile) error {
	err := tx.exec(`UPDATE grid SET region_id = ?, hp = ?, terrain = ?,
		building_id = ?, building_hp = ? WHERE x = ? AND y = ?`,
		t.RegionID, t.HP, t.Terrain, t.BuildingID, t.BuildingHP, t.X, t.Y)
	if err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("tile %d,%d: %w", t.X, t.Y, ErrNotFound)
	}
	return nil
}

// The tile columns ChangeTileStat can change.
const (
	TileHP         = "hp"
	TileBuildingHP = "building_hp"
)

// ChangeTileStat adds change to a tile's hp or building_hp, stopping at
// bound, and returns the amount it actually changed by. A positive change
// treats bound as a ceiling, a negative one as a floor. A tile with no row
// gives ErrNotFound.
//
// Ruby: the mysql_bounded_update('grid', ...) calls in search, sow, water,
// harvest and the ticks. Building hp doubles as the size of a growing crop.
func (tx *Tx) ChangeTileStat(x, y int, column string, change, bound int) (int, error) {
	switch column {
	case TileHP, TileBuildingHP:
	default:
		return 0, fmt.Errorf("tile column %q: %w", column, ErrBadColumn)
	}
	return tx.bounded("grid", column, "x = ?1 AND y = ?2", []any{x, y}, change, bound)
}

// Writing returns what is written on the building at (x, y) on floor z,
// or "" if nothing is.
//
// Ruby: the lookup in Building#writing.
func (tx *Tx) Writing(x, y, z int) (string, error) {
	var message string
	err := tx.query("SELECT message FROM writings WHERE x = ? AND y = ? AND z = ?",
		func(stmt *sqlite.Stmt) error {
			message = stmt.ColumnText(0)
			return nil
		}, x, y, z)
	return message, err
}

// SetWriting replaces what is written at (x, y) on floor z.
//
// Ruby: the insert-or-update of 'writings' in write.
func (tx *Tx) SetWriting(x, y, z int, message string) error {
	return tx.exec(`INSERT INTO writings (x, y, z, message) VALUES (?, ?, ?, ?)
		ON CONFLICT (x, y, z) DO UPDATE SET message = excluded.message`,
		x, y, z, message)
}

// DeleteWritings removes the writing on every floor at (x, y).
//
// Ruby: mysql_delete('writings', {x, y}) in destroy_building.
func (tx *Tx) DeleteWritings(x, y int) error {
	return tx.exec("DELETE FROM writings WHERE x = ? AND y = ?", x, y)
}

// CountTiles returns the number of tiles that have a row, which is the size
// of the mapped world.
//
// Ruby: the third COUNT(*) query in index.cgi.
func (tx *Tx) CountTiles() (int, error) {
	n, _, err := tx.queryInt("SELECT COUNT(*) FROM grid")
	return n, err
}
