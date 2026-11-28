// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package data holds the static game data: every animal, building, item,
// region, skill and terrain, and the weapon classes.
//
// It replaces the $Data hash of data.rb and the accessors over it in
// functions.rb (db_table, db_row, db_field, all_where, row_where and
// id_to_key). The data lives in data.json, which is embedded in the binary
// and is the source of truth; see PORTING.md section 5.1.
//
// The database stores numeric ids and the data cross-references by key, so
// each table can be looked up either way.
//
// Loaded data is read-only. The server is long-lived and every request
// shares one copy, so a caller that needs to change a row (as item_stat did
// with delete_if) must copy it first.
package data

import (
	"cmp"
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"iter"
	"maps"
	"slices"
)

//go:embed data.json
var dataJSON []byte

// Data is the whole of the static game data.
type Data struct {
	Animals   Table[*Animal]
	Buildings Table[*Building]
	Items     Table[*Item]
	Regions   Table[*Region]
	Skills    Table[*Skill]
	Terrains  Table[*Terrain]

	// WeaponClasses is keyed by class: blunt, slash and stab. Weapon
	// classes have no numeric id.
	WeaponClasses map[string]*WeaponClass
}

// Load decodes and validates the embedded data. A member the structs do not
// know, an id used twice, or a reference to a key that does not exist is an
// error, so a misspelling stops the server at startup.
func Load() (*Data, error) {
	return Parse(dataJSON)
}

// Parse decodes and validates data in the format of data.json.
func Parse(src []byte) (*Data, error) {
	var file struct {
		Animal      map[string]*Animal      `json:"animal"`
		Building    map[string]*Building    `json:"building"`
		Item        map[string]*Item        `json:"item"`
		Region      map[string]*Region      `json:"region"`
		Skill       map[string]*Skill       `json:"skill"`
		Terrain     map[string]*Terrain     `json:"terrain"`
		WeaponClass map[string]*WeaponClass `json:"weapon_class"`
	}
	if err := json.Unmarshal(src, &file, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("data: %w", err)
	}

	d := &Data{WeaponClasses: file.WeaponClass}
	v := &validator{d: d}
	d.Animals = newTable(v, "animal", file.Animal)
	d.Buildings = newTable(v, "building", file.Building)
	d.Items = newTable(v, "item", file.Item)
	d.Regions = newTable(v, "region", file.Region)
	d.Skills = newTable(v, "skill", file.Skill)
	d.Terrains = newTable(v, "terrain", file.Terrain)
	if err := v.validate(); err != nil {
		return nil, err
	}
	return d, nil
}

// Ident is the identity every row of a Table carries.
type Ident struct {
	// Key is the name the data uses to refer to the row, such as
	// "stone_axe". It is the row's member name in data.json.
	Key string `json:"-"`
	// ID is the number the database stores for the row.
	ID int `json:"id"`
}

func (i *Ident) ident() *Ident { return i }

// row is implemented by a pointer to any struct that embeds Ident.
type row interface {
	comparable
	ident() *Ident
}

// Table is one kind of row, indexed by key and by id.
type Table[T row] struct {
	rows  []T // in id order
	byKey map[string]T
	byID  map[int]T
}

// newTable indexes rows, reporting bad or repeated ids to v.
func newTable[T row](v *validator, name string, rows map[string]T) Table[T] {
	var zero T
	t := Table[T]{
		byKey: make(map[string]T, len(rows)),
		byID:  make(map[int]T, len(rows)),
	}
	for _, key := range slices.Sorted(maps.Keys(rows)) {
		r := rows[key]
		if r == zero {
			v.errorf("%s %s: null row", name, key)
			continue
		}
		id := r.ident()
		id.Key = key
		t.byKey[key] = r
		if id.ID <= 0 {
			v.errorf("%s %s: id %d is not positive", name, key, id.ID)
			continue
		}
		if other, ok := t.byID[id.ID]; ok {
			v.errorf("%s %s: id %d is already used by %s", name, key, id.ID, other.ident().Key)
			continue
		}
		t.byID[id.ID] = r
		t.rows = append(t.rows, r)
	}
	slices.SortFunc(t.rows, func(a, b T) int {
		return cmp.Compare(a.ident().ID, b.ident().ID)
	})
	return t
}

// Key returns the row with the given key, or nil if there is none.
// It is db_row called with a symbol.
func (t Table[T]) Key(key string) T {
	return t.byKey[key]
}

// ID returns the row with the given id, or nil if there is none.
// It is db_row called with a number.
func (t Table[T]) ID(id int) T {
	return t.byID[id]
}

// All returns the rows in id order. The Ruby walked a hash whose order was
// arbitrary; id order makes results reproducible under a fixed random seed.
func (t Table[T]) All() iter.Seq[T] {
	return slices.Values(t.rows)
}

// Len returns the number of rows.
func (t Table[T]) Len() int {
	return len(t.rows)
}

// Animal is a kind of animal.
type Animal struct {
	Ident
	Name   string `json:"name"`
	Plural string `json:"plural"`
	// Habitats lists the terrain classes the animal spawns in and moves
	// through.
	Habitats []string `json:"habitats"`
	MaxHP    int      `json:"max_hp"`
	// AttackDmg and HitMsg are set for animals that can attack.
	AttackDmg int    `json:"attack_dmg"`
	HitMsg    string `json:"hit_msg"`
	// WhenAttacked gives the percentage chance of each response, keyed by
	// ResponseFlee and ResponseAttack.
	WhenAttacked map[string]int `json:"when_attacked"`
	// Loot maps an item key to the amount dropped when the animal dies.
	Loot map[string]int `json:"loot"`
	// Immobile animals never move in the hourly tick.
	Immobile bool `json:"immobile"`
}

// The responses an animal can make to an attack (Animal.WhenAttacked).
const (
	ResponseFlee   = "flee"
	ResponseAttack = "attack"
)

// Building is something a player can build on a tile. A building whose
// Special is SpecialTerrain is not a building at all: building it changes
// the tile's terrain to TerrainType.
type Building struct {
	Ident
	Name string `json:"name"`
	// Size is "small" or "large", and decides which terrains allow the
	// building. The bakery has "big", which the rules treat as small.
	Size string `json:"size"`
	// Floors is 1 for a building that can be entered, otherwise 0.
	Floors     int     `json:"floors"`
	MaxHP      int     `json:"max_hp"`
	APRecovery float64 `json:"ap_recovery"`

	BuildAP int `json:"build_ap"`
	BuildXP int `json:"build_xp"`
	// BuildXPType is the kind of XP building gives; empty means XPCraft.
	BuildXPType string `json:"build_xp_type"`
	// BuildHP is the hp the building starts with, or for a terrain
	// building the hp the tile is set to. Nil means MaxHP.
	BuildHP    *int   `json:"build_hp"`
	BuildSkill string `json:"build_skill"`
	BuildMsg   string `json:"build_msg"`
	// Materials maps an item key to the amount used up.
	Materials map[string]int `json:"materials"`
	// Tools lists item keys that are needed but not used up.
	Tools []string `json:"tools"`
	// Prereq is the building that must already stand on the tile.
	Prereq string `json:"prereq"`
	// SettlementLevel, if set, restricts the building to settlements.
	SettlementLevel string `json:"settlement_level"`

	// Interior describes the inside, for buildings with a floor.
	Interior string `json:"interior"`
	// Actions lists the actions offered to a player on the tile.
	Actions []string `json:"actions"`
	// Unwritable buildings cannot be written on.
	Unwritable bool `json:"unwritable"`

	Special     string `json:"special"`
	TerrainType string `json:"terrain_type"`

	// UseSkill is the skill a player needs for the bonuses below to
	// apply. Each bonus maps an item use (Item.Use) to a multiplier.
	UseSkill      string             `json:"use_skill"`
	EffectBonus   map[string]float64 `json:"effect_bonus"`
	CraftAPBonus  map[string]float64 `json:"craft_ap_bonus"`
	AccuracyBonus map[string]float64 `json:"accuracy_bonus"`
}

// The values of Building.Special.
const (
	SpecialSettlement = "settlement"
	SpecialTerrain    = "terrain"
)

// Item is a kind of item.
type Item struct {
	Ident
	Name   string `json:"name"`
	Plural string `json:"plural"`
	Desc   string `json:"desc"`
	Weight int    `json:"weight"`

	// Use is what using the item does: one of the Use constants, or empty.
	Use string `json:"use"`
	// UseMsg is shown when a player uses an item that does nothing. In
	// data.rb this was a string in the :use field.
	UseMsg string `json:"use_msg"`
	// BreakOdds is the percentage chance the item breaks when used as a
	// weapon or a tool.
	BreakOdds int `json:"break_odds"`
	// Accuracy and Effect are nil when the item has none; item_stat then
	// falls back to a default that depends on the stat.
	Accuracy    *BySkill `json:"accuracy"`
	Effect      *BySkill `json:"effect"`
	WeaponClass string   `json:"weapon_class"`

	Craftable bool    `json:"craftable"`
	CraftAP   int     `json:"craft_ap"`
	CraftXP   float64 `json:"craft_xp"`
	// CraftXPType is the kind of XP crafting gives; empty means XPCraft.
	CraftXPType string `json:"craft_xp_type"`
	// CraftAmount is how many one craft makes; zero means one.
	CraftAmount   int            `json:"craft_amount"`
	CraftSkill    string         `json:"craft_skill"`
	CraftBuilding string         `json:"craft_building"`
	Materials     map[string]int `json:"materials"`
	Tools         []string       `json:"tools"`
	// ExtraProducts maps an item key to an amount also given by a craft.
	ExtraProducts map[string]int `json:"extra_products"`

	// Plantable items can be sown in a field.
	Plantable bool `json:"plantable"`
	// SeasonMod multiplies the odds of finding the item in a season. A
	// season that is absent leaves the odds alone; zero is a real value.
	SeasonMod map[Season]float64 `json:"season_mod"`
}

// The values of Item.Use.
const (
	UseWeapon   = "weapon"
	UseFood     = "food"
	UseHeal     = "heal"
	UseRevive   = "revive"
	UseNoobcake = "noobcake"
)

// The kinds of experience, as named by Building.BuildXPType and
// Item.CraftXPType.
const (
	XPWander  = "wander"
	XPCraft   = "craft"
	XPHerbal  = "herbal"
	XPWarrior = "warrior"
)

// Region is a named area of the map.
type Region struct {
	Ident
	Name string `json:"name"`
	// AnimalsPer100 maps an animal key to its spawn rate.
	AnimalsPer100 map[string]float64 `json:"animals_per_100"`
}

// Skill is something a player can buy with experience.
type Skill struct {
	Ident
	Name string `json:"name"`
	// Type is one of the SkillType constants.
	Type string `json:"type"`
	Desc string `json:"desc"`
	// Prereq is the skill that must be bought first; empty for none.
	Prereq string `json:"prereq"`
}

// The values of Skill.Type.
const (
	SkillCrafter   = "crafter"
	SkillHerbalist = "herbalist"
	SkillWanderer  = "wanderer"
	SkillWarrior   = "warrior"
)

// Terrain is a kind of tile.
type Terrain struct {
	Ident
	// AP is the cost to enter the tile.
	AP       BySkill `json:"ap"`
	Altitude int     `json:"altitude"`
	// XP is the chance of one wanderer XP on entering the tile.
	XP         float64 `json:"xp"`
	APRecovery float64 `json:"ap_recovery"`

	Image BySeason[string] `json:"image"`
	// Class groups terrains for animal habitats; it may be empty.
	Class string `json:"class"`
	// Description is used in a season that Descriptions does not cover.
	Description  string            `json:"description"`
	Descriptions map[Season]string `json:"descriptions"`

	BuildSmall bool `json:"build_small"`
	BuildLarge bool `json:"build_large"`
	// Actions lists the actions offered to a player on the tile.
	Actions []string `json:"actions"`

	Search []Find `json:"search"`
	Dig    []Find `json:"dig"`
	// RestoreOdds is the percentage chance the daily tick restores one hp
	// to the tile. Nil means the default of 10; zero is a real value.
	RestoreOdds *int `json:"restore_odds"`

	// Transition is the terrain the tile may turn into in the daily tick,
	// with the percentage chance in TransitionOdds.
	Transition     string         `json:"transition"`
	TransitionOdds *BySeason[int] `json:"transition_odds"`
}

// Describe returns the description of the terrain in season s.
// It is the lookup in Tile#description.
func (t *Terrain) Describe(s Season) string {
	if desc, ok := t.Descriptions[s]; ok {
		return desc
	}
	return t.Description
}

// Find is one possible result of searching or digging: an item, or a
// message shown in place of a find. In data.rb the two were told apart by
// the key being a symbol or a string.
type Find struct {
	Item    string `json:"item"`
	Message string `json:"message"`
	// Odds is the percentage chance, before season and tile modifiers.
	Odds int `json:"odds"`
}

// WeaponClass holds the message stems for one class of weapon.
type WeaponClass struct {
	HitMsg  string `json:"hit_msg"`
	MissMsg string `json:"miss_msg"`
}
