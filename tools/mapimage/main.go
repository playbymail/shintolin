// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command mapimage draws the map that a script of paint commands makes, as
// a PNG: one square to a tile, in the average colour of the picture the
// game shows for the tile's terrain.
//
//	go run ./tools/mapimage [-o tmp/dev-map.png] [-cell 10] [-season Summer] [script ...]
//
// The scripts are those of "shintolin play"; scripts/dev-map.jsonl when
// none is named. Only their paint commands are read, in order, so a later
// one paints over an earlier one. North is up. A tile no command paints is
// left dark, and a thin dark line parts each tile from the next.
//
// The square that new players start in (-20..19 each way) is outlined in
// red, and the origin is a red square. -plain leaves both out.
//
// The pictures are read from -images, which is internal/web/static/images
// when the command is run from the root of the repository.
package main

import (
	"bufio"
	"encoding/json/v2"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/playbymail/shintolin/internal/data"
)

var (
	background = color.RGBA{0x30, 0x30, 0x30, 0xff}
	mark       = color.RGBA{0xd0, 0x10, 0x10, 0xff}
)

// The square around the origin in which new players start.
const startLo, startHi = -20, 19

// maxTiles is the most tiles one paint command may cover, as in play.
const maxTiles = 10000

// command is a line of a script; of a paint command, the members read.
type command struct {
	Do      string `json:"do"`
	Terrain string `json:"terrain"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
}

// options are what the flags set.
type options struct {
	cell   int
	season data.Season
	plain  bool
}

func main() {
	out := flag.String("o", "tmp/dev-map.png", "the image to write")
	images := flag.String("images", "internal/web/static/images", "the directory of the terrains' pictures")
	cell := flag.Int("cell", 10, "the side of a tile in pixels, with its line")
	season := flag.String("season", "Summer", "the season to draw: Spring, Summer, Autumn or Winter")
	plain := flag.Bool("plain", false, "leave out the starting square and the origin")
	flag.Parse()
	scripts := flag.Args()
	if len(scripts) == 0 {
		scripts = []string{"scripts/dev-map.jsonl"}
	}
	if err := run(scripts, *images, *out, options{*cell, data.Season(*season), *plain}); err != nil {
		fmt.Fprintln(os.Stderr, "mapimage:", err)
		os.Exit(1)
	}
}

func run(scripts []string, images, out string, opt options) error {
	if opt.cell < 2 || opt.cell > 64 {
		return fmt.Errorf("cell %d: want 2 to 64", opt.cell)
	}
	if !opt.season.Valid() {
		return fmt.Errorf("season %q: want Spring, Summer, Autumn or Winter", opt.season)
	}
	d, err := data.Load()
	if err != nil {
		return err
	}
	tiles := map[image.Point]*data.Terrain{}
	for _, name := range scripts {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		err = read(d, f, tiles)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(tiles) == 0 {
		return fmt.Errorf("the scripts paint no tiles")
	}
	dir := os.DirFS(images)
	img, err := render(tiles, func(name string) (fsFile, error) { return dir.Open(name) }, opt)
	if err != nil {
		return err
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// read applies the paint commands of a script to the tiles.
func read(d *data.Data, r io.Reader, tiles map[image.Point]*data.Terrain) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var c command
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		if c.Do != "paint" {
			continue
		}
		terrain := d.Terrains.Key(c.Terrain)
		if terrain == nil {
			return fmt.Errorf("line %d: terrain %q: no such key", n, c.Terrain)
		}
		w, h := max(c.W, 1), max(c.H, 1)
		if c.W < 0 || c.H < 0 || w*h > maxTiles {
			return fmt.Errorf("line %d: %d by %d tiles", n, c.W, c.H)
		}
		for x := c.X; x < c.X+w; x++ {
			for y := c.Y; y < c.Y+h; y++ {
				tiles[image.Pt(x, y)] = terrain
			}
		}
	}
	return sc.Err()
}

// render draws the tiles. open opens a terrain's picture by its name.
func render(tiles map[image.Point]*data.Terrain, open func(string) (fsFile, error), opt options) (*image.RGBA, error) {
	var box image.Rectangle
	for at := range tiles {
		box = box.Union(image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))})
	}
	if !opt.plain {
		box = box.Union(image.Rect(startLo, startLo, startHi+1, startHi+1))
	}
	box = box.Inset(-1) // a tile's width of margin
	cell := opt.cell
	img := image.NewRGBA(image.Rect(0, 0, box.Dx()*cell+1, box.Dy()*cell+1))
	draw.Draw(img, img.Bounds(), image.NewUniform(background), image.Point{}, draw.Src)

	// square is where a tile is drawn: its cell, less the line.
	square := func(at image.Point) image.Rectangle {
		x, y := (at.X-box.Min.X)*cell, (at.Y-box.Min.Y)*cell
		return image.Rect(x+1, y+1, x+cell, y+cell)
	}
	colours := map[string]color.RGBA{}
	for at, terrain := range tiles {
		name := terrain.Image.For(opt.season)
		c, ok := colours[name]
		if !ok {
			var err error
			if c, err = average(open, name); err != nil {
				return nil, fmt.Errorf("terrain %s: %w", terrain.Key, err)
			}
			colours[name] = c
		}
		draw.Draw(img, square(at), image.NewUniform(c), image.Point{}, draw.Src)
	}
	if !opt.plain {
		lo, hi := square(image.Pt(startLo, startLo)), square(image.Pt(startHi, startHi))
		r := image.Rectangle{Min: lo.Min.Sub(image.Pt(1, 1)), Max: hi.Max}
		red := image.NewUniform(mark)
		for _, edge := range []image.Rectangle{
			image.Rect(r.Min.X, r.Min.Y, r.Max.X+1, r.Min.Y+1), image.Rect(r.Min.X, r.Max.Y, r.Max.X+1, r.Max.Y+1),
			image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y+1), image.Rect(r.Max.X, r.Min.Y, r.Max.X+1, r.Max.Y+1),
		} {
			draw.Draw(img, edge, red, image.Point{}, draw.Src)
		}
		draw.Draw(img, square(image.Pt(0, 0)), red, image.Point{}, draw.Src)
	}
	return img, nil
}

// fsFile is what a picture is read from.
type fsFile = interface {
	io.Reader
	io.Closer
}

// average returns the mean colour of a picture.
func average(open func(string) (fsFile, error), name string) (color.RGBA, error) {
	if name == "" || name != filepath.Base(name) {
		return color.RGBA{}, fmt.Errorf("picture %q: not a file name", name)
	}
	f, err := open(name)
	if err != nil {
		return color.RGBA{}, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("%s: %w", name, err)
	}
	var r, g, b, n uint64
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			pr, pg, pb, _ := img.At(x, y).RGBA()
			r, g, b, n = r+uint64(pr>>8), g+uint64(pg>>8), b+uint64(pb>>8), n+1
		}
	}
	if n == 0 {
		return color.RGBA{}, fmt.Errorf("%s: an empty picture", name)
	}
	return color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 0xff}, nil
}
