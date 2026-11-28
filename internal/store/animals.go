// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"fmt"

	"zombiezen.com/go/sqlite"
)

// Animal is a row of animals. TypeID is the id of a data.Animal.
type Animal struct {
	ID      int
	TypeID  int
	X, Y, Z int
	HP      int
}

const animalColumns = "id, type_id, x, y, z, hp"

func scanAnimal(stmt *sqlite.Stmt) Animal {
	return Animal{
		ID:     stmt.ColumnInt(0),
		TypeID: stmt.ColumnInt(1),
		X:      stmt.ColumnInt(2),
		Y:      stmt.ColumnInt(3),
		Z:      stmt.ColumnInt(4),
		HP:     stmt.ColumnInt(5),
	}
}

func (tx *Tx) animals(query string, args ...any) ([]Animal, error) {
	var animals []Animal
	err := tx.query(query, func(stmt *sqlite.Stmt) error {
		animals = append(animals, scanAnimal(stmt))
		return nil
	}, args...)
	return animals, err
}

// InsertAnimal adds an animal and returns its id. The id in a is ignored.
// Ids are never reused, so a stale attack form cannot hit a newer animal.
//
// Ruby: mysql_insert('animals', ...) in tick_spawn_animals.
func (tx *Tx) InsertAnimal(a Animal) (int, error) {
	err := tx.exec("INSERT INTO animals (type_id, x, y, z, hp) VALUES (?, ?, ?, ?, ?)",
		a.TypeID, a.X, a.Y, a.Z, a.HP)
	if err != nil {
		return 0, err
	}
	return int(tx.conn.LastInsertRowID()), nil
}

// AnimalByID returns the animal with the given id, or ErrNotFound.
//
// Ruby: mysql_row('animals', id) in Animal#mysql.
func (tx *Tx) AnimalByID(id int) (Animal, error) {
	animals, err := tx.animals("SELECT "+animalColumns+" FROM animals WHERE id = ?", id)
	if err != nil {
		return Animal{}, err
	}
	if len(animals) == 0 {
		return Animal{}, fmt.Errorf("animal: %w", ErrNotFound)
	}
	return animals[0], nil
}

// AnimalsAt returns the animals on a tile, in id order.
//
// Ruby: mysql_select('animals', {x, y}).
func (tx *Tx) AnimalsAt(x, y int) ([]Animal, error) {
	return tx.animals("SELECT "+animalColumns+" FROM animals WHERE x = ? AND y = ? ORDER BY id", x, y)
}

// AllAnimals returns every animal, in id order.
//
// Ruby: mysql_select_all('animals') in tick_move_animals.
func (tx *Tx) AllAnimals() ([]Animal, error) {
	return tx.animals("SELECT " + animalColumns + " FROM animals ORDER BY id")
}

// UpdateAnimal writes an animal's position and hp, or returns ErrNotFound.
//
// Ruby: the mysql_update('animals', ...) calls in move_animal and
// deal_damage.
func (tx *Tx) UpdateAnimal(a Animal) error {
	err := tx.exec("UPDATE animals SET x = ?, y = ?, z = ?, hp = ? WHERE id = ?",
		a.X, a.Y, a.Z, a.HP, a.ID)
	if err != nil {
		return err
	}
	if !tx.changed() {
		return fmt.Errorf("animal %d: %w", a.ID, ErrNotFound)
	}
	return nil
}

// DeleteAnimal removes an animal. Removing one that is already gone is not
// an error.
//
// Ruby: mysql_delete('animals', id) in deal_damage.
func (tx *Tx) DeleteAnimal(id int) error {
	return tx.exec("DELETE FROM animals WHERE id = ?", id)
}
