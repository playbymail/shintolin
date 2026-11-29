// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// playScript runs a script through the play subcommand and returns the
// result of each command.
func playScript(t *testing.T, script string, args ...string) ([]playResult, string, error) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(script)
	defer func() { stdin = old }()

	var stdout bytes.Buffer
	full := append([]string{"-env", "test", "play"}, args...)
	err := run(t.Context(), full, &stdout, io.Discard)

	var results []playResult
	for line := range strings.Lines(stdout.String()) {
		var res playResult
		if err := json.Unmarshal([]byte(line), &res, json.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("output line %q: %v", line, err)
		}
		results = append(results, res)
	}
	return results, stdout.String(), err
}

// fixed are the flags of a world in memory that plays the same every time.
var fixed = []string{"-db", store.Memory, "-seed", "7", "-now", "2026-06-01T12:00:00Z"}

const playWorld = `
# a forest to stand in
{"do":"paint","terrain":"forest","region":"Midlands","x":-20,"y":-20,"w":41,"h":41}
{"do":"signup","name":"Ug"}
{"do":"signup","name":"Og","password":"secret12"}
`

func TestPlay(t *testing.T) {
	script := playWorld + `
{"do":"look","as":"Ug"}
{"do":"act","as":"Ug","action":"move","x":1,"y":-1}
{"do":"act","as":"Ug","action":"say","text":"hello <b>","option":"shout"}
{"do":"act","as":"Ug","action":"drop","item":"noobcake","number":4}
{"do":"admin","task":"grant-ap","players":["Ug","Og"]}
{"do":"look","as":"Og"}
{"do":"tick","group":"ap"}
{"do":"wait","for":"90m"}
{"do":"look","as":"Ug"}
{"do":"skill","as":"Ug","buy":"construction"}
{"do":"vote","as":"Ug","candidate":"Og"}
{"do":"act","as":"Ug","action":"give","item":"noobcake","number":1,"target":{"user":"Og"}}
{"do":"act","as":"Ug","action":"attack","target":{"animal":99}}
{"do":"act","as":"Ug","action":"attack","target":{"building":[0,0]}}
{"do":"act","as":"Ug","action":"refresh"}
`
	rs, out, err := playScript(t, script, fixed...)
	if err != nil {
		t.Fatalf("play: %v\n%s", err, out)
	}
	if len(rs) != 18 {
		t.Fatalf("%d results, want 18\n%s", len(rs), out)
	}
	start := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	for i, r := range rs {
		if !r.OK || r.Error != "" {
			t.Errorf("result %d: %+v", i, r)
		}
	}
	paint, ug, og, look := rs[0], rs[1], rs[2], rs[3]
	if paint.Line != 3 || paint.Do != "paint" || paint.Tiles != 41*41 || !paint.Now.Equal(start) {
		t.Errorf("paint = %+v", paint)
	}
	if p := ug.Player; p == nil || p.ID != 1 || p.Name != "Ug" || p.HP != 50 || p.AP != 100 ||
		p.Inventory["noobcake"] != 9 || p.Weight != 9 || p.Skills == nil {
		t.Errorf("signup = %+v", ug.Player)
	}
	if og.Player == nil || og.Player.ID != 2 {
		t.Errorf("second signup = %+v", og.Player)
	}
	if sc := look.Scene; sc == nil || sc.Terrain != "forest" || sc.Region != "The Midlands" || sc.TileHP != 3 ||
		!strings.HasPrefix(sc.Description, "You are in a forest.") || !slices.Contains(sc.Actions, "search") ||
		sc.Building != "" || len(sc.Players) != 0 {
		t.Errorf("scene = %+v", look.Scene)
	}

	move := rs[4]
	if move.Outcome != "You head Northeast." || move.Player.X != ug.Player.X+1 || move.Player.Y != ug.Player.Y-1 ||
		move.Player.AP >= 100 {
		t.Errorf("move = %q, %+v", move.Outcome, move.Player)
	}
	// The outcome is text; the HTML is as the game made it, escaped.
	say := rs[5]
	if say.Outcome != `You shout "hello <b>".` || !strings.Contains(say.HTML, "hello &lt;b&gt;") {
		t.Errorf("say = %q, %q", say.Outcome, say.HTML)
	}
	if drop := rs[6]; drop.Player.Inventory["noobcake"] != 5 || drop.Player.Weight != 5 {
		t.Errorf("drop = %q, %+v", drop.Outcome, drop.Player)
	}
	if admin := rs[7]; len(admin.Changed) != 2 || admin.Changed[0] != "Ug has 999 AP" {
		t.Errorf("admin = %+v", admin.Changed)
	}
	if rs[8].Player.AP != 999 {
		t.Errorf("ap after grant-ap = %v", rs[8].Player.AP)
	}
	if wait := rs[10]; !wait.Now.Equal(start.Add(90 * time.Minute)) {
		t.Errorf("clock after wait = %v", wait.Now)
	}
	after := rs[11]
	if after.Player.AP != 100 || !after.Now.Equal(start.Add(90*time.Minute)) {
		t.Errorf("after the ap tick: ap %v at %v", after.Player.AP, after.Now)
	}
	if len(after.Scene.Messages) != 1 || !strings.HasPrefix(after.Scene.Messages[0], `You shouted "hello <b>"`) {
		t.Errorf("messages = %q", after.Scene.Messages)
	}
	// The game refuses these; a refusal is an outcome, not a failure.
	if got := rs[12].Outcome; got != "You do not have sufficient crafter xp to buy that skill." {
		t.Errorf("skill = %q", got)
	}
	if got := rs[13].Outcome; got != "You are not currently a member of any settlement." {
		t.Errorf("vote = %q", got)
	}
	if got := rs[14].Outcome; got != "Og is not in the vicinity." {
		t.Errorf("give = %q", got)
	}
	// An attack on what is not there does nothing, as in the game.
	for _, i := range []int{15, 16} {
		if rs[i].Outcome != "" || rs[i].Player == nil {
			t.Errorf("result %d = %+v", i, rs[i])
		}
	}
	if refresh := rs[17]; refresh.Outcome != "" || refresh.Player == nil {
		t.Errorf("refresh = %+v", refresh)
	}

	// The same seed and clock play the same game.
	_, again, err := playScript(t, script, fixed...)
	if err != nil || again != out {
		t.Errorf("a second run differs (%v):\n%s\n%s", err, out, again)
	}
}

// A script in files, against a database that is kept.
func TestPlayFiles(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "game.db")
	one, two := filepath.Join(dir, "one.jsonl"), filepath.Join(dir, "two.jsonl")
	if err := os.WriteFile(one, []byte(playWorld), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(two, []byte(`{"do":"act","as":"Og","action":"search"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rs, out, err := playScript(t, "", "-db", db, one, two)
	if err != nil || len(rs) != 4 {
		t.Fatalf("play: %v\n%s", err, out)
	}
	// Lines are counted across the files.
	if rs[3].Line != 6 || rs[3].Player.Name != "Og" || rs[3].Player.AP != 99 {
		t.Errorf("search = %+v", rs[3])
	}
	// The clock is the real one when -now is not given.
	if d := time.Since(rs[3].Now); d < 0 || d > time.Minute {
		t.Errorf("now = %v", rs[3].Now)
	}

	rs, out, err = playScript(t, `{"do":"look","as":"Og"}`, "-db", db)
	if err != nil || len(rs) != 1 || rs[0].Player.AP != 99 {
		t.Fatalf("second run: %v\n%s", err, out)
	}

	if _, _, err := playScript(t, "", "-db", db, filepath.Join(dir, "none.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing script: %v", err)
	}
}

func TestPlayErrors(t *testing.T) {
	for _, tc := range []struct{ name, command, want string }{
		{"not JSON", `look Ug`, "invalid character"},
		{"no do", `{"as":"Ug"}`, `do ""`},
		{"unknown do", `{"do":"dance"}`, `do "dance"`},
		{"unknown member", `{"do":"look","as":"Ug","speed":3}`, `"speed"`},
		{"member of another command", `{"do":"look","as":"Ug","action":"search"}`, `"action"`},
		{"wrong type", `{"do":"act","as":"Ug","action":"move","x":"1"}`, "bad command"},
		{"no player", `{"do":"look"}`, `"as" names no player`},
		{"unknown player", `{"do":"look","as":"Zog"}`, `player "Zog": user: not found`},
		{"unknown actor", `{"do":"act","as":"Zog","action":"search"}`, `player "Zog"`},
		{"unknown action", `{"do":"act","as":"Ug","action":"fly"}`, `action "fly"`},
		{"unknown item", `{"do":"act","as":"Ug","action":"drop","item":"gold"}`, `item "gold"`},
		{"unknown building", `{"do":"act","as":"Ug","action":"build","building":"castle"}`, `building "castle"`},
		{"two targets", `{"do":"act","as":"Ug","action":"attack","target":{"user":"Og","animal":1}}`, "target: want one"},
		{"empty target", `{"do":"act","as":"Ug","action":"attack","target":{}}`, "target: want one"},
		{"unknown target", `{"do":"act","as":"Ug","action":"attack","target":{"user":"Zog"}}`, `target "Zog"`},
		{"name taken", `{"do":"signup","name":"Ug"}`, `name "Ug"`},
		{"short name", `{"do":"signup","name":"U"}`, `name "U"`},
		{"unknown settlement", `{"do":"signup","name":"Zog","settlement":"Nowhere"}`, `settlement "Nowhere"`},
		{"long password", `{"do":"signup","name":"Zog","password":"` + strings.Repeat("x", 80) + `"}`, "password"},
		{"buy and sell", `{"do":"skill","as":"Ug","buy":"construction","sell":"construction"}`, "one of buy and sell"},
		{"neither", `{"do":"skill","as":"Ug"}`, "one of buy and sell"},
		{"unknown skill", `{"do":"skill","as":"Ug","buy":"flying"}`, `skill "flying"`},
		{"unknown candidate", `{"do":"vote","as":"Ug","candidate":"Zog"}`, `candidate "Zog"`},
		{"unknown group", `{"do":"tick","group":"week"}`, "unknown tick group"},
		{"unknown task", `{"do":"admin","task":"donors","players":["Ug"]}`, "unknown admin task"},
		{"no players", `{"do":"admin","task":"grant-ap","players":[]}`, "no players named"},
		{"unknown terrain", `{"do":"paint","terrain":"lava","region":"Midlands","x":0,"y":0}`, `terrain "lava"`},
		{"unknown region", `{"do":"paint","terrain":"forest","region":"Mordor","x":0,"y":0}`, `region "Mordor"`},
		{"too much paint", `{"do":"paint","terrain":"forest","region":"Midlands","x":0,"y":0,"w":101,"h":100}`, "tiles"},
		{"negative paint", `{"do":"paint","terrain":"forest","region":"Midlands","x":0,"y":0,"w":-1}`, "tiles"},
		{"bad wait", `{"do":"wait","for":"soon"}`, "duration"},
		{"backwards", `{"do":"wait","for":"-1h"}`, "duration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The command after the bad one is not run.
			script := playWorld + tc.command + "\n" + `{"do":"look","as":"Ug"}`
			rs, out, err := playScript(t, script, fixed...)
			if !errors.Is(err, ErrPlayFailed) {
				t.Fatalf("err = %v\n%s", err, out)
			}
			if len(rs) != 4 {
				t.Fatalf("%d results, want 4\n%s", len(rs), out)
			}
			bad := rs[3]
			if bad.OK || !strings.Contains(bad.Error, tc.want) || bad.Line != 6 {
				t.Errorf("result = %+v, want an error with %q", bad, tc.want)
			}
			if bad.Player != nil || bad.Scene != nil || bad.Outcome != "" || bad.Changed != nil {
				t.Errorf("a failed command reports more than its failure: %+v", bad)
			}
		})
	}

	t.Run("keep going", func(t *testing.T) {
		// A command that fails changes nothing: Ug is granted no AP
		// when Zog is not there.
		script := playWorld + `
{"do":"admin","task":"grant-ap","players":["Ug","Zog"]}
{"do":"look","as":"Ug"}
{"do":"dance"}
`
		rs, out, err := playScript(t, script, append([]string{"-keep-going"}, fixed...)...)
		if !errors.Is(err, ErrPlayFailed) || len(rs) != 6 {
			t.Fatalf("err = %v\n%s", err, out)
		}
		if rs[3].OK || !rs[4].OK || rs[5].OK {
			t.Errorf("ok = %v, %v, %v", rs[3].OK, rs[4].OK, rs[5].OK)
		}
		if rs[4].Player.AP != 100 {
			t.Errorf("ap = %v after a failed grant", rs[4].Player.AP)
		}
	})

	t.Run("flags", func(t *testing.T) {
		if _, _, err := playScript(t, "", "-db", store.Memory, "-now", "noon"); err == nil {
			t.Error("-now noon was taken")
		}
		if _, _, err := playScript(t, "", "-db", store.Memory, "-speed", "3"); err == nil {
			t.Error("an unknown flag was taken")
		}
	})
}

func TestPlainText(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "",
		"You head <b>North</b>.":  "You head North.",
		"one<br>two<br />  three": "one two three",
		`<a href="x?a=1&amp;b=2">Ug</a> &amp; Og &lt;3`: "Ug & Og <3",
		"<td>a</td><td>b</td>":                          "a b",
	} {
		if got := plainText(in); got != want {
			t.Errorf("plainText(%q) = %q, want %q", in, got, want)
		}
	}
}

// The scripts kept in the repository: the development map, and the
// play-through of PORTING.md section 8 on it. The play-through says what it
// expects of each step, so it passes when no command fails; it must do so
// whatever the dice and the season.
func TestPlaythrough(t *testing.T) {
	scripts := []string{"../../scripts/dev-map.jsonl", "../../scripts/playthrough.jsonl"}
	// The seeds are ones that start Ug and Og on ground they can leave. A
	// new player may begin anywhere in the starting square, and on this
	// map about one tile in twenty of it is deep lake, which nobody
	// without the swimming skill can cross: seeds 3, 9 and 26 do that.
	//
	// The hunt takes Og from the Westwood round the lake to the deer of
	// the Feral Hills, past hills too steep to climb.
	for _, tc := range []struct{ seed, now string }{
		{"1", "2026-06-01T12:00:00Z"}, // Winter
		{"2", "2026-06-04T00:00:00Z"}, // Spring
		{"5", "2026-06-07T05:00:00Z"}, // Summer
		{"4", "2026-06-10T23:00:00Z"}, // Autumn
		{"60", "2026-06-01T12:00:00Z"},
	} {
		t.Run(tc.seed, func(t *testing.T) {
			args := append([]string{"-db", store.Memory, "-seed", tc.seed, "-now", tc.now}, scripts...)
			rs, _, err := playScript(t, "", args...)
			if err != nil {
				last := rs[len(rs)-1]
				t.Fatalf("play: %v\nline %d, %s: %s", err, last.Line, last.Do, last.Error)
			}
			// What the script cannot say for itself.
			var ug, og, zed *playPlayer
			animals := 0
			for _, r := range rs {
				if r.Player != nil {
					switch r.Player.Name {
					case "Ug":
						ug = r.Player
					case "Og":
						og = r.Player
					case "Zed":
						zed = r.Player
					}
				}
				if r.Do == "hunt" && r.Times > 0 {
					animals++
				}
			}
			if ug.HP != 10 || ug.X != -27 || ug.Y != 0 || !slices.Contains(ug.Skills, "construction") || !slices.Contains(ug.Skills, "settling") {
				t.Errorf("Ug = %+v", ug)
			}
			if og.Inventory["pelt"] != 1 || og.XP["warrior"] == 0 || og.XP["herbal"] == 0 || og.Inventory["poultice"] != 0 {
				t.Errorf("Og = %+v", og)
			}
			// Zed chose Dunmoor, and so began within two tiles of it.
			if zed == nil || max(zed.X+27, -27-zed.X) > 2 || max(zed.Y, -zed.Y) > 2 {
				t.Errorf("Zed = %+v", zed)
			}
			if animals != 1 {
				t.Errorf("%d hunts, want 1", animals)
			}
		})
	}
}

// The development map gives every region enough habitat for its animals.
func TestDevMap(t *testing.T) {
	db := filepath.Join(t.TempDir(), "game.db")
	days := filepath.Join(t.TempDir(), "days.jsonl")
	if err := os.WriteFile(days, []byte(strings.Repeat(`{"do":"tick","group":"day"}`+"\n", 5)), 0o600); err != nil {
		t.Fatal(err)
	}
	if rs, out, err := playScript(t, "", "-db", db, "-seed", "1", "../../scripts/dev-map.jsonl", days); err != nil {
		t.Fatalf("play: %v\n%s", err, out)
	} else if len(rs) < 1000 {
		t.Fatalf("%d results", len(rs))
	}
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	err = st.View(t.Context(), func(tx *store.Tx) error {
		// New players start somewhere in -20..19 each way: all of it
		// mapped but two tiles on the edge, which are wilderness.
		missing := 0
		regions := map[int]bool{}
		for x := -20; x < 20; x++ {
			for y := -20; y < 20; y++ {
				tile, err := tx.Tile(x, y)
				if err != nil {
					return err
				}
				if !tile.Exists {
					missing++
					continue
				}
				regions[tile.RegionID] = true
			}
		}
		if missing != 2 {
			t.Errorf("%d tiles of the starting square are not mapped, want 2", missing)
		}
		if len(regions) != 5 {
			t.Errorf("regions of the starting square = %v, want 5", regions)
		}
		// The corners of the map, and one step past them.
		for _, c := range []struct {
			x, y   int
			exists bool
		}{{-30, -76, true}, {37, -76, true}, {5, 30, true}, {49, -43, true}, {-31, -76, false}, {50, -43, false}, {5, 31, false}} {
			if tile, err := tx.Tile(c.x, c.y); err != nil || tile.Exists != c.exists {
				t.Errorf("tile %d,%d: %+v, %v", c.x, c.y, tile, err)
			}
		}
		// A few days' ticks put animals in every region that can have
		// them. Gods Glade and the Northern Crags have none in the data,
		// and the Westwood, at 204 tiles, is short of the 300 tiles of
		// habitat that the first animal of a kind needs.
		animals, err := tx.AllAnimals()
		if err != nil {
			return err
		}
		homes := map[string]bool{}
		for _, a := range animals {
			tile, err := tx.Tile(a.X, a.Y)
			if err != nil {
				return err
			}
			homes[d.Regions.ID(tile.RegionID).Key] = true
		}
		want := []string{"Ferals", "Hermit_Lake", "Latis_Plains"}
		if got := slices.Sorted(maps.Keys(homes)); !slices.Equal(got, want) {
			t.Errorf("animals in %v, want %v (%d animals)", got, want, len(animals))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The commands that take more than one action.
func TestPlayMany(t *testing.T) {
	world := `
{"do":"paint","terrain":"grassland","region":"Midlands","x":-30,"y":-30,"w":61,"h":61}
{"do":"paint","terrain":"forest","region":"Midlands","x":-30,"y":-30,"w":61,"h":8}
{"do":"paint","terrain":"low_cliff_face","region":"Midlands","x":-30,"y":-22,"w":55,"h":1}
{"do":"paint","terrain":"deep_lake","region":"Midlands","x":24,"y":-29,"w":7,"h":1}
{"do":"signup","name":"Ug"}
{"do":"admin","task":"grant-ap","players":["Ug"]}
`
	script := world + `
{"do":"walk","as":"Ug","x":-28,"y":-25}
{"do":"walk","as":"Ug","x":-28,"y":-25}
{"do":"act","as":"Ug","action":"search","times":3}
{"do":"act","as":"Ug","action":"search","until":"you find a"}
{"do":"act","as":"Ug","action":"drop","item":"noobcake","number":9,"expect":"nine"}
{"do":"forage","as":"Ug","until_has":{"stick":3},"drop":["bark","chestnut","staff"]}
{"do":"wait","until":"Spring"}
{"do":"wait","until":"Spring"}
{"do":"wait","until":"Winter"}
{"do":"look","as":"Ug","expect":"forest"}
`
	rs, out, err := playScript(t, script, fixed...)
	if err != nil {
		t.Fatalf("play: %v\n%s", err, out)
	}
	rs = rs[6:]
	// The cliff runs most of the way across: the walk goes round its
	// end, which a straight line would not.
	if w := rs[0]; w.Player.X != -28 || w.Player.Y != -25 || w.Times < 50 {
		t.Errorf("walk = %d steps to %d,%d", w.Times, w.Player.X, w.Player.Y)
	}
	if w := rs[1]; w.Times != 0 || w.Player.AP != rs[0].Player.AP {
		t.Errorf("a walk to where the player stands took %d steps", w.Times)
	}
	if a := rs[2]; a.Times != 3 || a.Player.AP != rs[1].Player.AP-3 {
		t.Errorf("three searches: times %d, ap %v", a.Times, a.Player.AP)
	}
	if a := rs[3]; a.Times < 1 || !strings.Contains(a.Outcome, "you find a") {
		t.Errorf("search until = %+v", a)
	}
	// A forage keeps what was asked for and no more, and drops the rest.
	inv := rs[5].Player.Inventory
	if inv["stick"] != 3 || inv["bark"] != 0 || inv["chestnut"] != 0 || inv["staff"] != 0 {
		t.Errorf("forage: %d actions, %v", rs[5].Times, inv)
	}
	// 2026-06-01 is in Winter; Spring starts on the 3rd, and the next
	// Winter on the 12th.
	spring := time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC)
	if !rs[6].Now.Equal(spring) || !rs[7].Now.Equal(spring) || !rs[8].Now.Equal(spring.AddDate(0, 0, 9)) {
		t.Errorf("waits = %v, %v, %v", rs[6].Now, rs[7].Now, rs[8].Now)
	}
	if got := rs[9].Scene.Season; got != "Winter" {
		t.Errorf("season = %q", got)
	}

	for _, tc := range []struct{ name, command, want string }{
		{"expect", `{"do":"act","as":"Ug","action":"search","expect":"gold"}`, "not as expected"},
		{"until", `{"do":"act","as":"Ug","action":"search","times":3,"until":"gold"}`, "after 3 times"},
		{"look", `{"do":"look","as":"Ug","expect":"a castle"}`, "nothing Ug sees"},
		{"skill", `{"do":"skill","as":"Ug","buy":"construction","expect":"learned"}`, "not as expected"},
		{"vote", `{"do":"vote","as":"Ug","candidate":"Ug","expect":"support"}`, "not as expected"},
		{"times", `{"do":"act","as":"Ug","action":"search","times":2001}`, "times 2001"},
		{"negative times", `{"do":"forage","as":"Ug","until_has":{"stick":1},"times":-1}`, "times -1"},
		{"no way", `{"do":"walk","as":"Ug","x":27,"y":-29}`, "no way"},
		{"forage nothing", `{"do":"forage","as":"Ug","until_has":{}}`, "names no item"},
		{"forage unknown", `{"do":"forage","as":"Ug","until_has":{"gold":1}}`, `item "gold"`},
		{"forage unknown drop", `{"do":"forage","as":"Ug","until_has":{"stick":1},"drop":["gold"]}`, `item "gold"`},
		{"forage in vain", `{"do":"forage","as":"Ug","until_has":{"flint":1},"times":5}`, "after 5 actions"},
		{"no prey", `{"do":"hunt","as":"Ug","animal":"deer"}`, "no deer to hunt"},
		{"unknown prey", `{"do":"hunt","as":"Ug","animal":"dragon"}`, `animal "dragon"`},
		{"unknown weapon", `{"do":"hunt","as":"Ug","animal":"deer","item":"gun"}`, `item "gun"`},
		{"not leader", `{"do":"settlement","as":"Ug","name":"Dunmoor","set":"motto","value":"x"}`, `settlement "Dunmoor"`},
		{"bad edit", `{"do":"settlement","as":"Ug","name":"Dunmoor","set":"leader","value":"Ug"}`, `set "leader"`},
		{"wait both", `{"do":"wait","for":"1h","until":"Spring"}`, "one of for and until"},
		{"wait neither", `{"do":"wait"}`, "one of for and until"},
		{"wait season", `{"do":"wait","until":"Monsoon"}`, "want a season"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs, out, err := playScript(t, world+tc.command, fixed...)
			if !errors.Is(err, ErrPlayFailed) || len(rs) != 7 {
				t.Fatalf("err = %v\n%s", err, out)
			}
			if bad := rs[6]; bad.OK || !strings.Contains(bad.Error, tc.want) {
				t.Errorf("error = %q, want %q in it", bad.Error, tc.want)
			}
		})
	}

	// Inside a building there is no walking anywhere, and a player with
	// no AP is stuck.
	t.Run("stuck", func(t *testing.T) {
		script := world + `
{"do":"tick","group":"ap"}
{"do":"act","as":"Ug","action":"search","times":100}
{"do":"forage","as":"Ug","until_has":{"stick":1}}
`
		rs, out, err := playScript(t, script, fixed...)
		if !errors.Is(err, ErrPlayFailed) {
			t.Fatalf("err = %v\n%s", err, out)
		}
		if bad := rs[len(rs)-1]; !strings.Contains(bad.Error, "stuck") {
			t.Errorf("error = %q", bad.Error)
		}
	})
}
