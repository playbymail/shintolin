// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command mapimport turns the map of another port of Shintolin into a
// script of paint commands for "shintolin play". It wrote
// scripts/dev-map.jsonl, and its test fails when that file is not what it
// would write now.
//
//	go run ./tools/mapimport [-in map.tsv] [-dx 44] [-dy -38] [-o scripts/dev-map.jsonl]
//
// The map is shintolin.tsv, beside this file: a copy of
// data/map-backups/shintolin.tsv from github.com/JohnJuraz/shintolin-1
// (AGPL-3.0), a rewrite of the game for Node. It has a header line and then
// one tile to a line: X, Y, Region and Terrain, separated by tabs.
//
// That port renamed the terrains and added some. Each of its names is
// turned into a terrain this game already has (see terrains); no terrain is
// added for it. Its regions are this game's, in lower case.
//
// The map lies to the west and south of its own origin, so every tile is
// moved: -dx is added to its x and -dy to its y. The default puts the square that new players start
// in (-20..19 each way) on mapped ground.
//
// additions.tsv, also beside this file, is tiles of our own that are put on
// the map after that: the same four columns, but with the x and y of this
// game, as they are after the move, and with this game's names for the
// region and the terrain. It widens the Westwood by 118 tiles of forest and
// grassland along its western edge, which takes the region to 300 tiles of habitat
// for a stag, the fewest that the day's tick will put an animal on. A tile
// may not be in both files.
//
// Without -o the script goes to the standard output. A terrain or a region
// the command does not know, or a tile named twice, is an error, and
// nothing is written.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/playbymail/shintolin/internal/data"
)

//go:embed shintolin.tsv
var source []byte

//go:embed additions.tsv
var additions []byte

// The shift that wrote scripts/dev-map.jsonl. Of the square new players
// start in, it leaves two tiles unmapped, fewer than any other shift.
const (
	defaultDX = 44
	defaultDY = -38
)

// skip is the terrain of a tile that is not part of the world: the other
// port's "nothing", which nobody may enter. Such a tile is left unpainted.
const skip = ""

// terrains gives this game's terrain for each of the other port's.
//
// Where the other port has more steps than this game, the nearest is used:
// its three heights of cliff face are all the low cliff face, and its bare
// first step of a forest or a grassland (trodden to dirt) is the dirt
// track. Its second step of a forest reads and searches as grassland with
// the odd tree, which here is the cleared wood.
var terrains = map[string]string{
	"cliff_bottom":    "cliff_bottom",
	"cliff_face_high": "low_cliff_face",
	"cliff_face_low":  "low_cliff_face",
	"cliff_face_mid":  "low_cliff_face",
	"dirt":            "dirt_track",
	"floodplain":      "flood_plain",
	"forest_0":        "dirt_track",
	"forest_1":        "cleared_wood",
	"forest_2":        "woodland",
	"forest_3":        "forest",
	"forest_4":        "thick_forest",
	"forest_pine_0":   "dirt_track",
	"forest_pine_1":   "cleared_wood",
	"forest_pine_2":   "pine_forest_1",
	"forest_pine_3":   "pine_forest_2",
	"forest_pine_4":   "pine_forest_3",
	"grassland_0":     "dirt_track",
	"grassland_1":     "grassland",
	"hill_high_side":  "high_hillside",
	"hill_high_top":   "high_hilltop",
	"hill_low_side":   "low_hillside",
	"hill_low_top":    "low_hilltop",
	"hill_mid_side":   "mid_hillside",
	"hill_mid_top":    "mid_hilltop",
	"hotspring":       "hot_spring",
	"lake_deep":       "deep_lake",
	"lake_shallow":    "shallow_lake",
	"lake_shore":      "lake_shore",
	"marsh":           "marsh",
	"nothing":         skip,
	"river_deep":      "deep_river",
	"river_rapids":    "rapids",
	"river_shallow":   "shallow_river",
	"river_stream":    "stream",
	"rockyflat":       "rocky_flat",
	"sea_deep":        "deep_sea",
	"sea_shallow":     "shallow_sea",
	"sea_shore":       "sand_beach",
	"wilderness":      "wilderness",
}

// paint is one command of the script: a rectangle of one terrain and
// region. The members are those of the play command's paint.
type paint struct {
	Do      string `json:"do"`
	Terrain string `json:"terrain"`
	Region  string `json:"region"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w,omitzero"`
	H       int    `json:"h,omitzero"`
}

// ground is what a tile is made of.
type ground struct{ terrain, region string }

// world is the map: the ground of each tile, by x and y.
type world map[[2]int]ground

func main() {
	in := flag.String("in", "", "the map to read (default: the copy built into the command)")
	out := flag.String("o", "", "the script to write (default: the standard output)")
	dx := flag.Int("dx", defaultDX, "what to add to every x")
	dy := flag.Int("dy", defaultDY, "what to add to every y")
	flag.Parse()
	if err := run(*in, *out, *dx, *dy); err != nil {
		fmt.Fprintln(os.Stderr, "mapimport:", err)
		os.Exit(1)
	}
}

func run(in, out string, dx, dy int) error {
	src := source
	if in != "" {
		var err error
		if src, err = os.ReadFile(in); err != nil {
			return err
		}
	}
	d, err := data.Load()
	if err != nil {
		return err
	}
	script, err := convert(d, src, additions, dx, dy)
	if err != nil {
		return err
	}
	if out == "" {
		_, err = os.Stdout.Write(script)
		return err
	}
	return os.WriteFile(out, script, 0o644)
}

// convert returns the script that paints the map in src, moved by dx and
// dy, with the tiles of extra put on it where they are.
func convert(d *data.Data, src, extra []byte, dx, dy int) ([]byte, error) {
	w, err := read(d, bytes.NewReader(src), dx, dy)
	if err != nil {
		return nil, err
	}
	added, err := add(d, w, bytes.NewReader(extra))
	if err != nil {
		return nil, fmt.Errorf("additions: %w", err)
	}
	var buf bytes.Buffer
	header(&buf, w, added, dx, dy)
	for _, p := range rectangles(w) {
		line, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// read parses the map and checks every name in it against the data.
func read(d *data.Data, r io.Reader, dx, dy int) (world, error) {
	regions := map[string]string{}
	for region := range d.Regions.All() {
		regions[strings.ToLower(region.Key)] = region.Key
	}
	w := world{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), "\r")
		if n == 1 || line == "" {
			continue // the header
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			return nil, fmt.Errorf("line %d: %d fields, want 4", n, len(f))
		}
		x, err := strconv.Atoi(f[0])
		if err != nil {
			return nil, fmt.Errorf("line %d: x: %w", n, err)
		}
		y, err := strconv.Atoi(f[1])
		if err != nil {
			return nil, fmt.Errorf("line %d: y: %w", n, err)
		}
		region, ok := regions[strings.ToLower(f[2])]
		if !ok {
			return nil, fmt.Errorf("line %d: unknown region %q", n, f[2])
		}
		terrain, ok := terrains[f[3]]
		if !ok {
			return nil, fmt.Errorf("line %d: unknown terrain %q", n, f[3])
		}
		at := [2]int{x + dx, y + dy}
		if _, dup := w[at]; dup {
			return nil, fmt.Errorf("line %d: tile %d,%d is named twice", n, x, y)
		}
		if terrain == skip {
			w[at] = ground{}
			continue
		}
		if d.Terrains.Key(terrain) == nil {
			return nil, fmt.Errorf("line %d: %q is %q, which the data does not have", n, f[3], terrain)
		}
		w[at] = ground{terrain, region}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	// The tiles that are not part of the world were kept until now so that
	// one named twice would be caught.
	for at, g := range w {
		if g == (ground{}) {
			delete(w, at)
		}
	}
	if len(w) == 0 {
		return nil, fmt.Errorf("the map has no tiles")
	}
	return w, nil
}

// add puts our own tiles on the map and returns how many there were. Their
// places and names are this game's, and none may be on the map already.
func add(d *data.Data, w world, r io.Reader) (int, error) {
	added := 0
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimRight(sc.Text(), "\r")
		if n == 1 || line == "" {
			continue // the header
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			return 0, fmt.Errorf("line %d: %d fields, want 4", n, len(f))
		}
		x, err := strconv.Atoi(f[0])
		if err != nil {
			return 0, fmt.Errorf("line %d: x: %w", n, err)
		}
		y, err := strconv.Atoi(f[1])
		if err != nil {
			return 0, fmt.Errorf("line %d: y: %w", n, err)
		}
		if d.Regions.Key(f[2]) == nil {
			return 0, fmt.Errorf("line %d: unknown region %q", n, f[2])
		}
		if d.Terrains.Key(f[3]) == nil {
			return 0, fmt.Errorf("line %d: unknown terrain %q", n, f[3])
		}
		at := [2]int{x, y}
		if _, dup := w[at]; dup {
			return 0, fmt.Errorf("line %d: tile %d,%d is on the map already", n, x, y)
		}
		w[at] = ground{f[3], f[2]}
		added++
	}
	return added, sc.Err()
}

// rectangles covers the map with paint commands, in order from the north
// and then from the west. A run of like tiles in a row is one rectangle,
// and it grows south for as long as the rows below have the same run.
func rectangles(w world) []paint {
	type run struct {
		x, w int
		ground
	}
	open := map[run]*paint{} // the rectangles that reach the row above
	var all []*paint
	x0, y0, x1, y1 := bounds(w)
	for y := y0; y <= y1; y++ {
		here := map[run]*paint{}
		for x := x0; x <= x1; x++ {
			g, ok := w[[2]int{x, y}]
			if !ok {
				continue
			}
			r := run{x: x, w: 1, ground: g}
			for w[[2]int{x + 1, y}] == g {
				x++
				r.w++
			}
			if p := open[r]; p != nil {
				p.H++
				here[r] = p
				continue
			}
			p := &paint{Do: "paint", Terrain: g.terrain, Region: g.region, X: r.x, Y: y, W: r.w, H: 1}
			all = append(all, p)
			here[r] = p
		}
		open = here
	}
	slices.SortFunc(all, func(a, b *paint) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X))
	})
	out := make([]paint, len(all))
	for i, p := range all {
		out[i] = *p
		// One tile each way is what paint does when w and h are left out.
		if out[i].W == 1 {
			out[i].W = 0
		}
		if out[i].H == 1 {
			out[i].H = 0
		}
	}
	return out
}

// bounds returns the corners of the map.
func bounds(w world) (x0, y0, x1, y1 int) {
	first := true
	for at := range w {
		if first {
			x0, y0, x1, y1, first = at[0], at[1], at[0], at[1], false
		}
		x0, y0, x1, y1 = min(x0, at[0]), min(y0, at[1]), max(x1, at[0]), max(y1, at[1])
	}
	return x0, y0, x1, y1
}

// header writes the comment at the top of the script.
func header(buf *bytes.Buffer, w world, added, dx, dy int) {
	x0, y0, x1, y1 := bounds(w)
	count := map[string]int{}
	for _, g := range w {
		count[g.region]++
	}
	var regions []string
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for key := range count {
			if !yield(key) {
				return
			}
		}
	}) {
		regions = append(regions, fmt.Sprintf("%s %d", key, count[key]))
	}
	fmt.Fprintf(buf, `# The map for development and testing: %d tiles, x %d..%d and y %d..%d.
# North is up: y falls going north, x rises going east.
#
#   shintolin -env agent play scripts/dev-map.jsonl
#
# Painting again puts back any tile whose terrain has changed since.
#
# Do not edit this file. tools/mapimport wrote it from the map of another
# port of the game, github.com/JohnJuraz/shintolin-1 (AGPL-3.0), with %d added
# to every x and %d to every y so that the square new players start in
# (-20..19 each way) is on mapped ground. %d of the tiles are our own, from
# tools/mapimport/additions.tsv. To change it:
#
#   go run ./tools/mapimport -o scripts/dev-map.jsonl
#
# Tiles by region: %s.
`, len(w), x0, x1, y0, y1, dx, dy, added, strings.Join(regions, ", "))
}
