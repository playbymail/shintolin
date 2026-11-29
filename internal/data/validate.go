// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package data

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// validator collects every problem found in the data, so that one run
// reports them all.
type validator struct {
	d    *Data
	errs []error
}

func (v *validator) errorf(format string, args ...any) {
	v.errs = append(v.errs, fmt.Errorf("data: "+format, args...))
}

// The values the rules know how to handle. A value outside these sets would
// be silently ignored by the game, which is what validation is here to stop.
var (
	itemUses     = []string{UseWeapon, UseFood, UseHeal, UseRevive, UseNoobcake}
	xpTypes      = []string{XPWander, XPCraft, XPHerbal, XPWarrior}
	skillTypes   = []string{SkillCrafter, SkillHerbalist, SkillWanderer, SkillWarrior}
	responses    = []string{ResponseFlee, ResponseAttack}
	specials     = []string{SpecialSettlement, SpecialTerrain}
	levels       = []string{"village"}
	sizes        = []string{"small", "large", "big"} // "big": see PORTING.md section 7
	tileActions  = []string{"chop_tree", "dig", "fill", "harvest", "quarry", "sow", "water"}
	buildActions = []string{"add_fuel", "give", "join", "take"}
)

// pinned lists the rows that the Ruby code refers to by a literal id
// instead of by key. The port uses the keys, but the ids are also in every
// existing database, so they must not drift.
var pinned = []struct {
	table string
	key   string
	id    int
}{
	{"building", "totem", 4},
	{"building", "campfire", 5},
	{"item", "stick", 1},
	{"item", "log", 15},
	{"item", "wheat", 21},
	{"item", "fist", 24},
	{"region", "Wilderness", 3},
	{"skill", "lumberjack", 15},
	{"skill", "mountaineering", 17},
	{"terrain", "grassland", 1},
	{"terrain", "forest", 2},
	{"terrain", "wilderness", 3},
	{"terrain", "cleared_wood", 4},
	{"terrain", "thick_forest", 6},
	{"terrain", "woodland", 7},
	{"terrain", "dirt_track", 8},
	{"terrain", "empty_field", 9},
	{"terrain", "pine_forest_1", 21},
	{"terrain", "pine_forest_2", 22},
	{"terrain", "pine_forest_3", 23},
	{"terrain", "wheat_field", 91},
}

// validate checks every cross-reference and enumerated value.
func (v *validator) validate() error {
	v.animals()
	v.buildings()
	v.items()
	v.regions()
	v.skills()
	v.terrains()
	v.weaponClasses()
	v.pins()
	return errors.Join(v.errs...)
}

// oneOf checks that value, if set, is in allowed.
func (v *validator) oneOf(where, field, value string, allowed []string) {
	if value != "" && !slices.Contains(allowed, value) {
		v.errorf("%s: %s %q is not one of %q", where, field, value, allowed)
	}
}

// allOf checks every value against allowed.
func (v *validator) allOf(where, field string, values, allowed []string) {
	for _, value := range values {
		v.oneOf(where, field, value, allowed)
	}
}

// ref checks that key, if set, names a row of table.
func ref[T row](v *validator, where, field string, t Table[T], key string) {
	var zero T
	if key != "" && t.Key(key) == zero {
		v.errorf("%s: %s refers to unknown %q", where, field, key)
	}
}

// refs checks that every key names a row of table.
func refs[T row](v *validator, where, field string, t Table[T], keys []string) {
	for _, key := range keys {
		if key == "" {
			v.errorf("%s: %s has an empty entry", where, field)
		}
		ref(v, where, field, t, key)
	}
}

// keyRefs checks that every key of m names a row of table.
func keyRefs[T row, V any](v *validator, where, field string, t Table[T], m map[string]V) {
	refs(v, where, field, t, slices.Sorted(maps.Keys(m)))
}

// bySkill checks the skills a skill-dependent number refers to.
func (v *validator) bySkill(where, field string, b *BySkill) {
	if b == nil {
		return
	}
	keyRefs(v, where, field, v.d.Skills, b.Skills)
	if !b.HasDefault && len(b.Skills) == 0 {
		v.errorf("%s: %s has no value at all", where, field)
	}
}

func (v *validator) required(where, field, value string) {
	if value == "" {
		v.errorf("%s: %s is missing", where, field)
	}
}

func (v *validator) animals() {
	classes := make(map[string]bool)
	for t := range v.d.Terrains.All() {
		classes[t.Class] = true
	}
	for a := range v.d.Animals.All() {
		where := "animal " + a.Key
		v.required(where, "name", a.Name)
		v.required(where, "plural", a.Plural)
		if a.MaxHP <= 0 {
			v.errorf("%s: max_hp %d is not positive", where, a.MaxHP)
		}
		if len(a.Habitats) == 0 {
			v.errorf("%s: habitats is empty", where)
		}
		for _, class := range a.Habitats {
			if !classes[class] {
				v.errorf("%s: habitats refers to unknown terrain class %q", where, class)
			}
		}
		v.allOf(where, "when_attacked", slices.Sorted(maps.Keys(a.WhenAttacked)), responses)
		if a.WhenAttacked[ResponseAttack] > 0 && (a.AttackDmg <= 0 || a.HitMsg == "") {
			v.errorf("%s: can attack but lacks attack_dmg or hit_msg", where)
		}
		keyRefs(v, where, "loot", v.d.Items, a.Loot)
	}
}

func (v *validator) buildings() {
	for b := range v.d.Buildings.All() {
		where := "building " + b.Key
		v.required(where, "name", b.Name)
		v.oneOf(where, "special", b.Special, specials)
		v.oneOf(where, "build_xp_type", b.BuildXPType, xpTypes)
		v.oneOf(where, "settlement_level", b.SettlementLevel, levels)
		v.allOf(where, "actions", b.Actions, buildActions)
		ref(v, where, "build_skill", v.d.Skills, b.BuildSkill)
		ref(v, where, "use_skill", v.d.Skills, b.UseSkill)
		ref(v, where, "prereq", v.d.Buildings, b.Prereq)
		keyRefs(v, where, "materials", v.d.Items, b.Materials)
		refs(v, where, "tools", v.d.Items, b.Tools)
		for field, bonus := range map[string]map[string]float64{
			"effect_bonus":   b.EffectBonus,
			"craft_ap_bonus": b.CraftAPBonus,
			"accuracy_bonus": b.AccuracyBonus,
		} {
			v.allOf(where, field, slices.Sorted(maps.Keys(bonus)), itemUses)
			if len(bonus) > 0 && b.UseSkill == "" {
				v.errorf("%s: %s is set without use_skill, so it never applies", where, field)
			}
		}

		if b.Special == SpecialTerrain {
			v.required(where, "terrain_type", b.TerrainType)
			ref(v, where, "terrain_type", v.d.Terrains, b.TerrainType)
			if b.BuildHP == nil {
				v.errorf("%s: a terrain building needs build_hp", where)
			}
			continue
		}
		if b.TerrainType != "" {
			v.errorf("%s: terrain_type is set but special is not %q", where, SpecialTerrain)
		}
		v.required(where, "size", b.Size)
		v.oneOf(where, "size", b.Size, sizes)
		if b.MaxHP <= 0 {
			v.errorf("%s: max_hp %d is not positive", where, b.MaxHP)
		}
	}
}

func (v *validator) items() {
	for i := range v.d.Items.All() {
		where := "item " + i.Key
		v.required(where, "name", i.Name)
		v.required(where, "plural", i.Plural)
		v.oneOf(where, "use", i.Use, itemUses)
		if i.Use != "" && i.UseMsg != "" {
			v.errorf("%s: has both use and use_msg", where)
		}
		v.bySkill(where, "accuracy", i.Accuracy)
		v.bySkill(where, "effect", i.Effect)
		if i.Use == UseWeapon {
			v.required(where, "weapon_class", i.WeaponClass)
		}
		if i.WeaponClass != "" && v.d.WeaponClasses[i.WeaponClass] == nil {
			v.errorf("%s: weapon_class refers to unknown %q", where, i.WeaponClass)
		}
		v.oneOf(where, "craft_xp_type", i.CraftXPType, xpTypes)
		ref(v, where, "craft_skill", v.d.Skills, i.CraftSkill)
		ref(v, where, "craft_building", v.d.Buildings, i.CraftBuilding)
		keyRefs(v, where, "materials", v.d.Items, i.Materials)
		refs(v, where, "tools", v.d.Items, i.Tools)
		keyRefs(v, where, "extra_products", v.d.Items, i.ExtraProducts)
		if i.Craftable && len(i.Materials) == 0 {
			v.errorf("%s: craftable but has no materials", where)
		}
		for season := range i.SeasonMod {
			if !season.Valid() {
				v.errorf("%s: season_mod has unknown season %q", where, season)
			}
		}
	}
}

func (v *validator) regions() {
	for r := range v.d.Regions.All() {
		where := "region " + r.Key
		v.required(where, "name", r.Name)
		keyRefs(v, where, "animals_per_100", v.d.Animals, r.AnimalsPer100)
	}
}

func (v *validator) skills() {
	for s := range v.d.Skills.All() {
		where := "skill " + s.Key
		v.required(where, "name", s.Name)
		v.required(where, "type", s.Type)
		v.oneOf(where, "type", s.Type, skillTypes)
		ref(v, where, "prereq", v.d.Skills, s.Prereq)

		// A prerequisite chain that loops would make the skill unbuyable.
		seen := map[string]bool{s.Key: true}
		for at := v.d.Skills.Key(s.Prereq); at != nil; at = v.d.Skills.Key(at.Prereq) {
			if seen[at.Key] {
				v.errorf("%s: prereq chain loops at %q", where, at.Key)
				break
			}
			seen[at.Key] = true
		}
	}
}

func (v *validator) terrains() {
	for t := range v.d.Terrains.All() {
		where := "terrain " + t.Key
		v.bySkill(where, "ap", &t.AP)
		v.allOf(where, "actions", t.Actions, tileActions)
		v.finds(where, "search", t.Search, true)
		v.finds(where, "dig", t.Dig, false)

		if !t.Image.HasDefault {
			v.errorf("%s: image has no default", where)
		}
		if t.Image.Default == "" {
			v.errorf("%s: image is missing", where)
		}
		for season := range t.Descriptions {
			if !season.Valid() {
				v.errorf("%s: descriptions has unknown season %q", where, season)
			}
		}
		for _, season := range Seasons {
			if t.Describe(season) == "" {
				v.errorf("%s: no description for %s", where, season)
			}
		}

		ref(v, where, "transition", v.d.Terrains, t.Transition)
		switch {
		case t.Transition != "" && t.TransitionOdds == nil:
			v.errorf("%s: transition is set without transition_odds", where)
		case t.Transition == "" && t.TransitionOdds != nil:
			v.errorf("%s: transition_odds is set without transition", where)
		case t.TransitionOdds != nil && !t.TransitionOdds.HasDefault:
			v.errorf("%s: transition_odds has no default", where)
		}
	}
}

// finds checks a search or dig list. Only search may hold messages.
func (v *validator) finds(where, field string, finds []Find, messages bool) {
	for n, f := range finds {
		at := fmt.Sprintf("%s[%d]", field, n)
		switch {
		case f.Item != "" && f.Message != "":
			v.errorf("%s: %s has both an item and a message", where, at)
		case f.Item == "" && f.Message == "":
			v.errorf("%s: %s has neither an item nor a message", where, at)
		case f.Message != "" && !messages:
			v.errorf("%s: %s is a message, which %s does not allow", where, at, field)
		}
		ref(v, where, at, v.d.Items, f.Item)
		if f.Odds < 0 || f.Odds > 100 {
			v.errorf("%s: %s odds %d are not a percentage", where, at, f.Odds)
		}
	}
}

func (v *validator) weaponClasses() {
	for _, key := range slices.Sorted(maps.Keys(v.d.WeaponClasses)) {
		where := "weapon_class " + key
		c := v.d.WeaponClasses[key]
		if c == nil {
			v.errorf("%s: null row", where)
			continue
		}
		v.required(where, "hit_msg", c.HitMsg)
		v.required(where, "miss_msg", c.MissMsg)
	}
}

func (v *validator) pins() {
	for _, p := range pinned {
		var r *Ident
		switch p.table {
		case "building":
			r = identOf(v.d.Buildings.Key(p.key))
		case "item":
			r = identOf(v.d.Items.Key(p.key))
		case "region":
			r = identOf(v.d.Regions.Key(p.key))
		case "skill":
			r = identOf(v.d.Skills.Key(p.key))
		case "terrain":
			r = identOf(v.d.Terrains.Key(p.key))
		}
		switch {
		case r == nil:
			v.errorf("%s %s: missing, but the rules depend on it", p.table, p.key)
		case r.ID != p.id:
			v.errorf("%s %s: id is %d, but the rules and the database depend on it being %d",
				p.table, p.key, r.ID, p.id)
		}
	}
}

// identOf returns the identity of r, or nil if r is a nil row.
func identOf[T row](r T) *Ident {
	var zero T
	if r == zero {
		return nil
	}
	return r.ident()
}
