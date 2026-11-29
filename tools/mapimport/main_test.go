// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/data"
)

func load(t *testing.T) *data.Data {
	t.Helper()
	d, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// commands returns the paint commands of a script, without its comments.
func commands(t *testing.T, script []byte) []paint {
	t.Helper()
	var out []paint
	for line := range strings.Lines(string(script)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		var p paint
		if err := json.Unmarshal([]byte(line), &p, json.RejectUnknownMembers(true)); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		out = append(out, p)
	}
	return out
}

// The script in the repository is the one the command writes now.
func TestDevMapIsCurrent(t *testing.T) {
	want, err := convert(load(t), source, additions, defaultDX, defaultDY)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../scripts/dev-map.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("scripts/dev-map.jsonl is out of date: go run ./tools/mapimport -o scripts/dev-map.jsonl")
	}
}

// Every terrain the table gives is one the data has.
func TestTerrains(t *testing.T) {
	d := load(t)
	for theirs, ours := range terrains {
		if ours != skip && d.Terrains.Key(ours) == nil {
			t.Errorf("%s: no terrain %q", theirs, ours)
		}
	}
}

func TestConvert(t *testing.T) {
	// Two rows of three, and a tile on its own; "nothing" is left out.
	src := "X\tY\tRegion\tTerrain\n" +
		"0\t0\tferals\tgrassland_1\n" +
		"1\t0\tferals\tgrassland_1\n" +
		"2\t0\tferals\tcliff_face_high\n" +
		"0\t1\tferals\tgrassland_1\n" +
		"1\t1\tferals\tgrassland_1\n" +
		"2\t1\thermit_lake\tlake_deep\r\n" +
		"3\t1\tferals\tnothing\n" +
		"\n" +
		"5\t3\twestwood\tforest_3\n"
	extra := "X\tY\tRegion\tTerrain\n" + "16\t-17\tWestwood\tthick_forest\n"
	script, err := convert(load(t), []byte(src), []byte(extra), 10, -20)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(script), "# The map for development and testing: 8 tiles, x 10..16 and y -20..-17.\n") {
		t.Errorf("header:\n%s", script)
	}
	want := []paint{
		{Do: "paint", Terrain: "grassland", Region: "Ferals", X: 10, Y: -20, W: 2, H: 2},
		{Do: "paint", Terrain: "low_cliff_face", Region: "Ferals", X: 12, Y: -20},
		{Do: "paint", Terrain: "deep_lake", Region: "Hermit_Lake", X: 12, Y: -19},
		{Do: "paint", Terrain: "forest", Region: "Westwood", X: 15, Y: -17},
		{Do: "paint", Terrain: "thick_forest", Region: "Westwood", X: 16, Y: -17},
	}
	got := commands(t, script)
	if len(got) != len(want) {
		t.Fatalf("commands = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("command %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// The rectangles cover every tile of the map once, with its own ground.
func TestRectangles(t *testing.T) {
	d := load(t)
	w, err := read(d, bytes.NewReader(source), defaultDX, defaultDY)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := add(d, w, bytes.NewReader(additions)); err != nil || n != 118 {
		t.Fatalf("add = %d, %v", n, err)
	}
	painted := world{}
	for _, p := range rectangles(w) {
		for x := p.X; x < p.X+max(p.W, 1); x++ {
			for y := p.Y; y < p.Y+max(p.H, 1); y++ {
				at := [2]int{x, y}
				if _, twice := painted[at]; twice {
					t.Fatalf("tile %v is painted twice", at)
				}
				painted[at] = ground{p.Terrain, p.Region}
			}
		}
	}
	if len(painted) != len(w) {
		t.Fatalf("%d tiles painted, want %d", len(painted), len(w))
	}
	for at, g := range w {
		if painted[at] != g {
			t.Errorf("tile %v = %v, want %v", at, painted[at], g)
		}
	}
}

func TestConvertErrors(t *testing.T) {
	const head = "X\tY\tRegion\tTerrain\n"
	for _, tc := range []struct{ name, src, extra, want string }{
		{"fields", head + "0\t0\tferals\n", "", "3 fields"},
		{"x", head + "a\t0\tferals\tmarsh\n", "", "x:"},
		{"y", head + "0\tb\tferals\tmarsh\n", "", "y:"},
		{"region", head + "0\t0\tatlantis\tmarsh\n", "", `unknown region "atlantis"`},
		{"terrain", head + "0\t0\tferals\tlava\n", "", `unknown terrain "lava"`},
		{"twice", head + "0\t0\tferals\tmarsh\n0\t0\tferals\tnothing\n", "", "named twice"},
		{"added fields", head + "0\t0\tferals\tmarsh\n", head + "1\t1\tFerals\n", "additions: line 2: 3 fields"},
		{"added x", head + "0\t0\tferals\tmarsh\n", head + "a\t1\tFerals\tmarsh\n", "x:"},
		{"added y", head + "0\t0\tferals\tmarsh\n", head + "1\tb\tFerals\tmarsh\n", "y:"},
		{"added region", head + "0\t0\tferals\tmarsh\n", head + "1\t1\tferals\tmarsh\n", `unknown region "ferals"`},
		{"added terrain", head + "0\t0\tferals\tmarsh\n", head + "1\t1\tFerals\trockyflat\n", `unknown terrain "rockyflat"`},
		{"added twice", head + "0\t0\tferals\tmarsh\n", head + "0\t0\tFerals\tmarsh\n", "on the map already"},
		{"empty", head + "0\t0\tferals\tnothing\n", "", "no tiles"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := convert(load(t), []byte(tc.src), []byte(tc.extra), 0, 0)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q in it", err, tc.want)
			}
		})
	}
}
