// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
