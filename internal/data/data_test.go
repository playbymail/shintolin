// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package data

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func load(t *testing.T) *Data {
	t.Helper()
	d, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return d
}

// The counts are the ones PORTING.md section 1 gives for data.rb.
func TestLoadCounts(t *testing.T) {
	d := load(t)
	for _, tc := range []struct {
		name      string
		got, want int
	}{
		{"animals", d.Animals.Len(), 14},
		{"buildings", d.Buildings.Len(), 17},
		{"items", d.Items.Len(), 48},
		{"regions", d.Regions.Len(), 28},
		{"skills", d.Skills.Len(), 37},
		{"terrains", d.Terrains.Len(), 34},
		{"weapon classes", len(d.WeaponClasses), 3},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestTableLookup(t *testing.T) {
	d := load(t)

	axe := d.Items.Key("stone_axe")
	if axe == nil || axe.ID != 8 || axe.Key != "stone_axe" || axe.Name != "stone axe" {
		t.Fatalf("Items.Key(stone_axe) = %+v", axe)
	}
	if d.Items.ID(8) != axe {
		t.Error("Items.ID(8) is not the stone axe")
	}
	if d.Items.Key("no_such_item") != nil || d.Items.ID(0) != nil || d.Items.ID(9999) != nil {
		t.Error("lookup of a missing row is not nil")
	}

	// Ids are not dense or in source order: longhouse1 is 21 and
	// cottage1 is 131. All must still come back in id order.
	var ids []int
	for b := range d.Buildings.All() {
		ids = append(ids, b.ID)
	}
	if !slices.IsSorted(ids) {
		t.Errorf("Buildings.All is not in id order: %v", ids)
	}
	if ids[len(ids)-1] != 131 {
		t.Errorf("last building id = %d, want 131", ids[len(ids)-1])
	}
}

func TestShapes(t *testing.T) {
	d := load(t)

	t.Run("plain number", func(t *testing.T) {
		acc := d.Items.Key("stick").Accuracy
		if acc == nil || !acc.HasDefault || acc.Default != 25 || len(acc.Skills) != 0 {
			t.Errorf("stick accuracy = %+v", acc)
		}
	})
	t.Run("by skill", func(t *testing.T) {
		acc := d.Items.Key("stone_spear").Accuracy
		if acc == nil || acc.Default != 30 || acc.Skills["spear2"] != 40 || acc.Skills["spear4"] != 50 {
			t.Errorf("stone_spear accuracy = %+v", acc)
		}
		if _, ok := acc.Skills["default"]; ok {
			t.Error("default was left among the skills")
		}
	})
	t.Run("absent", func(t *testing.T) {
		if log := d.Items.Key("log"); log.Accuracy != nil || log.Effect != nil {
			t.Errorf("log has accuracy %+v, effect %+v", log.Accuracy, log.Effect)
		}
	})
	t.Run("no default", func(t *testing.T) {
		ap := d.Terrains.Key("deep_lake").AP
		if ap.HasDefault || ap.Skills["swimming"] != 4 {
			t.Errorf("deep_lake ap = %+v", ap)
		}
	})
	t.Run("fractional ap", func(t *testing.T) {
		if ap := d.Terrains.Key("dirt_track").AP; ap.Default != 0.5 {
			t.Errorf("dirt_track ap = %+v", ap)
		}
	})
	t.Run("image by season", func(t *testing.T) {
		img := d.Terrains.Key("wheat_field").Image
		for season, want := range map[Season]string{
			Spring: "p_efield.jpg", Summer: "p_sfield.jpg",
			Autumn: "p_afield.jpg", Winter: "p_efield.jpg",
		} {
			if got := img.For(season); got != want {
				t.Errorf("wheat_field image in %s = %q, want %q", season, got, want)
			}
		}
		if got := d.Terrains.Key("grassland").Image.For(Winter); got != "p_grass.jpg" {
			t.Errorf("grassland image = %q", got)
		}
	})
	t.Run("transition odds", func(t *testing.T) {
		odds := d.Terrains.Key("forest").TransitionOdds
		if odds == nil || odds.For(Spring) != 15 || odds.For(Summer) != 30 || odds.For(Winter) != 0 {
			t.Errorf("forest transition_odds = %+v", odds)
		}
		// dirt_track has a plain integer.
		if odds := d.Terrains.Key("dirt_track").TransitionOdds; odds == nil || odds.For(Autumn) != 20 {
			t.Errorf("dirt_track transition_odds = %+v", odds)
		}
		if d.Terrains.Key("grassland").TransitionOdds != nil {
			t.Error("grassland has transition_odds")
		}
	})
	t.Run("season modifiers", func(t *testing.T) {
		wheat := d.Items.Key("wheat").SeasonMod
		if wheat[Autumn] != 0.5 {
			t.Errorf("wheat in autumn = %v", wheat[Autumn])
		}
		// Zero is a real modifier, and must not read as absent.
		if v, ok := wheat[Winter]; !ok || v != 0 {
			t.Errorf("wheat in winter = %v, %v; want 0, true", v, ok)
		}
		if _, ok := wheat[Spring]; ok {
			t.Error("wheat has a spring modifier")
		}
	})
	t.Run("descriptions", func(t *testing.T) {
		pine := d.Terrains.Key("pine_forest_1")
		if got := pine.Describe(Spring); got != "A number of tall pine trees tower above you here." {
			t.Errorf("pine_forest_1 in spring = %q", got)
		}
		if got := pine.Describe(Winter); !strings.Contains(got, "snow hanging") {
			t.Errorf("pine_forest_1 in winter = %q", got)
		}
	})
	t.Run("use and use_msg", func(t *testing.T) {
		if thyme := d.Items.Key("thyme"); thyme.Use != UseHeal || thyme.UseMsg != "" {
			t.Errorf("thyme use = %q, %q", thyme.Use, thyme.UseMsg)
		}
		if meat := d.Items.Key("raw_meat"); meat.Use != "" ||
			meat.UseMsg != "You must cook the meat before it can be eaten." {
			t.Errorf("raw_meat use = %q, %q", meat.Use, meat.UseMsg)
		}
	})
	t.Run("search", func(t *testing.T) {
		got := d.Terrains.Key("grassland").Search
		want := []Find{{Item: "onion", Odds: 12}, {Item: "thyme", Odds: 12}, {Item: "wheat", Odds: 5}}
		if !slices.Equal(got, want) {
			t.Errorf("grassland search = %+v", got)
		}
		wild := d.Terrains.Key("wilderness").Search
		if len(wild) != 2 || wild[0].Item != "" || wild[0].Odds != 90 ||
			wild[0].Message != "You can't expect to find anything in the wilderness!" {
			t.Errorf("wilderness search = %+v", wild)
		}
	})
	t.Run("optional integers", func(t *testing.T) {
		if hp := d.Buildings.Key("dirt_track").BuildHP; hp == nil || *hp != 0 {
			t.Errorf("dirt_track build_hp = %v, want 0", hp)
		}
		if hp := d.Buildings.Key("hut").BuildHP; hp != nil {
			t.Errorf("hut build_hp = %d, want none", *hp)
		}
		if odds := d.Terrains.Key("empty_field").RestoreOdds; odds == nil || *odds != 0 {
			t.Errorf("empty_field restore_odds = %v, want 0", odds)
		}
		if odds := d.Terrains.Key("forest").RestoreOdds; odds != nil {
			t.Errorf("forest restore_odds = %d, want none", *odds)
		}
	})
	t.Run("rewrites made by convert.rb", func(t *testing.T) {
		if !d.Animals.Key("beehive").Immobile {
			t.Error("beehive is not immobile")
		}
		if got := d.Animals.Key("mountain_lion").Habitats; !slices.Equal(got, []string{"open"}) {
			t.Errorf("mountain_lion habitats = %v", got)
		}
		if g := d.Terrains.Key("grassland"); !g.BuildSmall || !g.BuildLarge {
			t.Error("grassland does not allow building")
		}
		if d.Skills.Key("agriculture").Prereq != "" || d.Skills.Key("artisanship").Prereq != "carpentry" {
			t.Error("skill prereqs are wrong")
		}
	})
}

// Every image the data names must be one the server can serve.
func TestTerrainImagesExist(t *testing.T) {
	d := load(t)
	dir := filepath.Join("..", "web", "static", "images")
	for terrain := range d.Terrains.All() {
		for _, season := range Seasons {
			name := terrain.Image.For(season)
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Errorf("terrain %s, %s: %v", terrain.Key, season, err)
			}
		}
	}
}

// minimal is the smallest document that passes validation: only the rows
// that the rules refer to by a literal id.
const minimal = `{
  "animal": {},
  "building": {
    "totem":    {"id": 4, "name": "totem pole", "size": "small", "max_hp": 30},
    "campfire": {"id": 5, "name": "campfire", "size": "small", "max_hp": 30}
  },
  "item": {
    "stick": {"id": 1, "name": "stick", "plural": "sticks"},
    "log":   {"id": 15, "name": "log", "plural": "logs"},
    "wheat": {"id": 21, "name": "wheat", "plural": "wheat"},
    "fist": {"id": 24, "name": "fist", "plural": "fists"}
  },
  "region": {"Wilderness": {"id": 3, "name": "The Wilderness"}},
  "skill": {
    "lumberjack": {"id": 15, "name": "lumberjack", "type": "crafter"},
    "mountaineering": {"id": 17, "name": "mountaineering", "type": "wanderer"}
  },
  "terrain": {
    "grassland":   {"id": 1, "ap": 1, "image": "a.jpg", "description": "d"},
    "wilderness":  {"id": 3, "ap": 2, "image": "a.jpg", "description": "d"},
    "forest": {"id": 2, "ap": 1, "image": "a.jpg", "description": "d"},
    "cleared_wood": {"id": 4, "ap": 1, "image": "a.jpg", "description": "d"},
    "thick_forest": {"id": 6, "ap": 1, "image": "a.jpg", "description": "d"},
    "woodland": {"id": 7, "ap": 1, "image": "a.jpg", "description": "d"},
    "pine_forest_1": {"id": 21, "ap": 1, "image": "a.jpg", "description": "d"},
    "pine_forest_2": {"id": 22, "ap": 1, "image": "a.jpg", "description": "d"},
    "pine_forest_3": {"id": 23, "ap": 1, "image": "a.jpg", "description": "d"},
    "dirt_track":  {"id": 8, "ap": 0.5, "image": "a.jpg", "description": "d"},
    "empty_field": {"id": 9, "ap": 1, "image": "a.jpg", "description": "d"},
    "wheat_field": {"id": 91, "ap": 1, "image": "a.jpg", "description": "d"}
  },
  "weapon_class": {"blunt": {"hit_msg": "h", "miss_msg": "m"}}
}`

func TestParseMinimal(t *testing.T) {
	if _, err := Parse([]byte(minimal)); err != nil {
		t.Fatalf("Parse(minimal): %v", err)
	}
}

// Each case breaks the minimal document in one way and names a fragment of
// the error that must result.
func TestParseRejects(t *testing.T) {
	for _, tc := range []struct {
		name     string
		old, new string
		want     string
	}{
		{"unknown member",
			`"plural": "sticks"`, `"plural": "sticks", "wieght": 1`, "wieght"},
		{"duplicate id",
			`"log":   {"id": 15`, `"log":   {"id": 1`, "id 1 is already used by"},
		{"zero id",
			`"log":   {"id": 15`, `"log":   {"id": 0`, "id 0 is not positive"},
		{"pinned id moved",
			`"wheat": {"id": 21`, `"wheat": {"id": 22`, "depend on it being 21"},
		{"pinned row missing",
			`"wilderness":  {"id": 3,`, `"wasteland":  {"id": 3,`, "terrain wilderness: missing"},
		{"unknown material",
			`"plural": "sticks"`, `"plural": "sticks", "materials": {"twig": 1}`,
			`item stick: materials refers to unknown "twig"`},
		{"unknown tool",
			`"plural": "sticks"`, `"plural": "sticks", "tools": ["adze"]`,
			`item stick: tools refers to unknown "adze"`},
		{"unknown craft skill",
			`"plural": "sticks"`, `"plural": "sticks", "craft_skill": "whittling"`,
			`craft_skill refers to unknown "whittling"`},
		{"unknown craft building",
			`"plural": "sticks"`, `"plural": "sticks", "craft_building": "forge"`,
			`craft_building refers to unknown "forge"`},
		{"unknown use",
			`"plural": "sticks"`, `"plural": "sticks", "use": "wepon"`, `use "wepon" is not one of`},
		{"weapon without class",
			`"plural": "sticks"`, `"plural": "sticks", "use": "weapon"`, "weapon_class is missing"},
		{"unknown weapon class",
			`"plural": "sticks"`, `"plural": "sticks", "use": "weapon", "weapon_class": "pierce"`,
			`weapon_class refers to unknown "pierce"`},
		{"unknown skill in accuracy",
			`"plural": "sticks"`, `"plural": "sticks", "accuracy": {"default": 1, "club9": 2}`,
			`accuracy refers to unknown "club9"`},
		{"unknown season modifier",
			`"plural": "sticks"`, `"plural": "sticks", "season_mod": {"Fall": 1}`, `unknown season "Fall"`},
		{"unknown season in image",
			`"wilderness":  {"id": 3, "ap": 2, "image": "a.jpg"`,
			`"wilderness":  {"id": 3, "ap": 2, "image": {"default": "a.jpg", "Fall": "b.jpg"}`,
			`"Fall" is neither a season`},
		{"image without default",
			`"wilderness":  {"id": 3, "ap": 2, "image": "a.jpg"`,
			`"wilderness":  {"id": 3, "ap": 2, "image": {"Spring": "b.jpg"}`,
			"image has no default"},
		{"no description",
			`"id": 91, "ap": 1, "image": "a.jpg", "description": "d"`,
			`"id": 91, "ap": 1, "image": "a.jpg", "descriptions": {"Spring": "s"}`,
			"terrain wheat_field: no description for Summer"},
		{"transition without odds",
			`"id": 91, "ap": 1,`, `"id": 91, "ap": 1, "transition": "empty_field",`,
			"transition is set without transition_odds"},
		{"unknown transition",
			`"id": 91, "ap": 1,`, `"id": 91, "ap": 1, "transition": "meadow", "transition_odds": 5,`,
			`transition refers to unknown "meadow"`},
		{"unknown search item",
			`"id": 91, "ap": 1,`, `"id": 91, "ap": 1, "search": [{"item": "gem", "odds": 5}],`,
			`search[0] refers to unknown "gem"`},
		{"message in dig",
			`"id": 91, "ap": 1,`, `"id": 91, "ap": 1, "dig": [{"message": "no", "odds": 5}],`,
			"dig does not allow"},
		{"unknown terrain action",
			`"id": 91, "ap": 1,`, `"id": 91, "ap": 1, "actions": ["plough"],`,
			`actions "plough" is not one of`},
		{"unknown skill in ap",
			`"id": 91, "ap": 1,`, `"id": 91, "ap": {"wading": 1},`, `ap refers to unknown "wading"`},
		{"unknown prereq skill",
			`"type": "wanderer"`, `"type": "wanderer", "prereq": "hiking"`,
			`prereq refers to unknown "hiking"`},
		{"skill prereq loop",
			`"type": "wanderer"`, `"type": "wanderer", "prereq": "mountaineering"`, "prereq chain loops"},
		{"unknown skill type",
			`"type": "wanderer"`, `"type": "wizard"`, `type "wizard" is not one of`},
		{"unknown animal in region",
			`"name": "The Wilderness"`, `"name": "The Wilderness", "animals_per_100": {"yeti": 1}`,
			`animals_per_100 refers to unknown "yeti"`},
		{"unknown habitat",
			`"animal": {}`,
			`"animal": {"yeti": {"id": 1, "name": "yeti", "plural": "yetis", "max_hp": 9, "habitats": ["tundra"]}}`,
			`unknown terrain class "tundra"`},
		{"unknown loot",
			`"animal": {}`,
			`"animal": {"yeti": {"id": 1, "name": "yeti", "plural": "yetis", "max_hp": 9, "habitats": [""], "loot": {"fur": 1}}}`,
			`loot refers to unknown "fur"`},
		{"attacker without damage",
			`"animal": {}`,
			`"animal": {"yeti": {"id": 1, "name": "yeti", "plural": "yetis", "max_hp": 9, "habitats": [""], "when_attacked": {"attack": 50}}}`,
			"can attack but lacks"},
		{"unknown building prereq",
			`"name": "campfire",`, `"name": "campfire", "prereq": "hearth",`,
			`prereq refers to unknown "hearth"`},
		{"unknown building action",
			`"name": "campfire",`, `"name": "campfire", "actions": ["stoke"],`,
			`actions "stoke" is not one of`},
		{"unknown building size",
			`"name": "campfire", "size": "small"`, `"name": "campfire", "size": "huge"`,
			`size "huge" is not one of`},
		{"terrain building without terrain",
			`"name": "campfire",`, `"name": "campfire", "special": "terrain", "build_hp": 0,`,
			"terrain_type is missing"},
		{"bonus without use skill",
			`"name": "campfire",`, `"name": "campfire", "effect_bonus": {"heal": 2},`,
			"effect_bonus is set without use_skill"},
		{"weapon class without messages",
			`{"hit_msg": "h", "miss_msg": "m"}`, `{"hit_msg": "h"}`, "miss_msg is missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Count(minimal, tc.old) != 1 {
				t.Fatalf("test bug: %q occurs %d times in the minimal document",
					tc.old, strings.Count(minimal, tc.old))
			}
			_, err := Parse([]byte(strings.Replace(minimal, tc.old, tc.new, 1)))
			if err == nil {
				t.Fatal("Parse succeeded")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error does not mention %q:\n%v", tc.want, err)
			}
		})
	}
}

// Validation reports every problem, not just the first.
func TestParseReportsAllErrors(t *testing.T) {
	src := strings.Replace(minimal, `"plural": "sticks"`,
		`"plural": "sticks", "materials": {"twig": 1}, "craft_skill": "whittling"`, 1)
	_, err := Parse([]byte(src))
	if err == nil {
		t.Fatal("Parse succeeded")
	}
	for _, want := range []string{"twig", "whittling"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q:\n%v", want, err)
		}
	}
}
