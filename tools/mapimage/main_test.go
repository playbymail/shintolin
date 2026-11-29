// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pictures = "../../internal/web/static/images"

func drawn(t *testing.T, script string, opt options) (image.Image, error) {
	t.Helper()
	dir := t.TempDir()
	in, out := filepath.Join(dir, "map.jsonl"), filepath.Join(dir, "map.png")
	if err := os.WriteFile(in, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{in}, pictures, out, opt); err != nil {
		return nil, err
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img, nil
}

func TestRender(t *testing.T) {
	// Grass at 5..7, 5..6 with a later lake over one tile of it; the
	// signup is not a paint command and is passed over.
	script := `# a comment
{"do":"paint","terrain":"grassland","region":"Midlands","x":5,"y":5,"w":3,"h":2}

{"do":"signup","name":"Ug"}
{"do":"paint","terrain":"deep_lake","region":"Midlands","x":6,"y":5}
`
	img, err := drawn(t, script, options{cell: 10, season: "Summer", plain: true})
	if err != nil {
		t.Fatal(err)
	}
	// Three tiles by two, a tile of margin all round, and the last line.
	if got := img.Bounds().Size(); got != image.Pt(51, 41) {
		t.Fatalf("size = %v", got)
	}
	at := func(x, y int) color.RGBA { return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) }
	grass, lake := at(15, 15), at(25, 15)
	if grass.G <= grass.R || grass.G <= grass.B {
		t.Errorf("grass = %v, want it green", grass)
	}
	if lake.B <= lake.R || lake == grass {
		t.Errorf("lake = %v, want it blue", lake)
	}
	if at(35, 25) != grass || at(15, 25) != grass {
		t.Error("the rest of the grass is not grass")
	}
	for _, p := range []image.Point{{5, 5}, {45, 35}, {10, 15}, {15, 20}} {
		if at(p.X, p.Y) != background {
			t.Errorf("pixel %v = %v, want the background", p, at(p.X, p.Y))
		}
	}

	// With the marks the image takes in the starting square, and the
	// origin is red.
	img, err = drawn(t, script, options{cell: 4, season: "Winter"})
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(42*4+1, 42*4+1) {
		t.Fatalf("size with the square = %v", got)
	}
	if got := color.RGBAModel.Convert(img.At(21*4+2, 21*4+2)); got != mark {
		t.Errorf("origin = %v", got)
	}
	if got := color.RGBAModel.Convert(img.At(4, 50)); got != mark {
		t.Errorf("edge of the starting square = %v", got)
	}
}

func TestRenderErrors(t *testing.T) {
	ok := options{cell: 10, season: "Summer"}
	for _, tc := range []struct {
		name, script string
		opt          options
		want         string
	}{
		{"terrain", `{"do":"paint","terrain":"lava","x":0,"y":0}`, ok, `terrain "lava"`},
		{"json", `{"do":`, ok, "line 1"},
		{"too big", `{"do":"paint","terrain":"marsh","x":0,"y":0,"w":101,"h":100}`, ok, "101 by 100"},
		{"negative", `{"do":"paint","terrain":"marsh","x":0,"y":0,"w":-1}`, ok, "-1 by 0"},
		{"nothing", `{"do":"signup","name":"Ug"}`, ok, "no tiles"},
		{"cell", `{"do":"paint","terrain":"marsh","x":0,"y":0}`, options{cell: 1, season: "Summer"}, "cell 1"},
		{"season", `{"do":"paint","terrain":"marsh","x":0,"y":0}`, options{cell: 10, season: "Monsoon"}, `season "Monsoon"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := drawn(t, tc.script, tc.opt); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q in it", err, tc.want)
			}
		})
	}
	if err := run([]string{"../../scripts/dev-map.jsonl"}, t.TempDir(), filepath.Join(t.TempDir(), "x.png"), ok); err == nil {
		t.Error("no error without the pictures")
	}
}
