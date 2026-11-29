// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"html"
	"html/template"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// This file holds the pages that are maps, and the settle page, which the
// game screen sends a player to as it does to the map.

// mapPage is what map.html lays out.
type mapPage struct {
	Map [][]mapTile
}

// bigMapReach is how far the map page shows in each direction: it is nine
// tiles across.
const bigMapReach = 4

// bigMap shows a player the land around them, further than the game screen
// does. Only a player with the tracking skill sees the animals and the
// people on it.
//
// Ruby: map.cgi, which crashed without a login.
func (s *server) bigMap(w http.ResponseWriter, r *http.Request) {
	var page mapPage
	ok := s.asPlayer(w, r, func(t *game.Turn, session *store.Session) error {
		u := t.Viewer
		tile, err := t.Tx.Tile(u.X, u.Y)
		if err != nil {
			return err
		}
		tracking, err := t.HasSkill(u.ID, "tracking")
		if err != nil {
			return err
		}
		sc := &screen{turn: t, user: u, tile: tile}
		page.Map, err = sc.mapTiles(bigMapReach, tracking)
		return err
	})
	if ok {
		s.render(w, r, "map.html", page)
	}
}

// settlePage is what settle.html lays out.
type settlePage struct {
	Msg       string
	Can       bool
	MaxLength int
}

// settle shows a player whether a settlement may be founded where they
// stand, and the form that names it. The form posts to game.cgi.
//
// Ruby: settle.cgi. Its Return button went to game.php.
func (s *server) settle(w http.ResponseWriter, r *http.Request) {
	page := settlePage{MaxLength: game.MaxSettlementName}
	ok := s.asPlayer(w, r, func(t *game.Turn, session *store.Session) (err error) {
		page.Can, page.Msg, err = t.CanSettle(t.Viewer.X, t.Viewer.Y)
		return err
	})
	if ok {
		s.render(w, r, "settle.html", page)
	}
}

// The world map shows worldBlocks blocks each way, each worldBlock tiles
// across, with the origin in the middle of the middle block.
//
// Ruby: size and the ranges of world.cgi.
const (
	worldBlock  = 10
	worldBlocks = 11
)

// worldSquare is one block of the world map: the picture of its commonest
// terrain, and the link to its settlement or the name of its region.
type worldSquare struct {
	Image string
	Label template.HTML
}

// world shows the whole world to anyone, a hundred tiles to a square.
//
// Ruby: world.cgi. Quirks kept: only tiles that have rows are counted, so
// one tile of grass in a hundred of unmapped wilderness makes a block
// grass; the picture is the terrain's usual one, whatever the season; a
// block with two settlements names neither, but its region; and nobody is
// logged in here, so every settlement is neutral. Terrains that are equally
// common were chosen between by the order of a hash; the lowest id wins.
// The Ruby made two queries a block; this makes two in all.
func (s *server) world(w http.ResponseWriter, r *http.Request) {
	const half = worldBlocks / 2
	// The block at (i, j) covers the tiles from lo(i) to lo(i)+worldBlock-1.
	lo := func(i int) int { return (i-half)*worldBlock - worldBlock/2 }
	block := func(x int) int { return (x - lo(0)) / worldBlock }

	var rows [][]worldSquare
	now := s.cfg.Now()
	err := s.cfg.Store.View(r.Context(), func(tx *store.Tx) error {
		t := &game.Turn{Tx: tx, Data: s.cfg.Data, Now: now, Rand: s.cfg.Rand}
		x0, x1 := lo(0), lo(worldBlocks)-1
		tiles, err := tx.TilesInRect(x0, x0, x1, x1)
		if err != nil {
			return err
		}
		towns, err := tx.SettlementsInRect(x0, x0, x1, x1)
		if err != nil {
			return err
		}
		var counts [worldBlocks][worldBlocks]map[int]int
		for _, tile := range tiles {
			m := &counts[block(tile.Y)][block(tile.X)]
			if *m == nil {
				*m = make(map[int]int)
			}
			(*m)[tile.Terrain]++
		}
		var settled [worldBlocks][worldBlocks][]*store.Settlement
		for _, town := range towns {
			at := &settled[block(town.Y)][block(town.X)]
			*at = append(*at, town)
		}

		wilderness := s.cfg.Data.Terrains.Key("wilderness").Image.Default
		for j := range worldBlocks {
			var row []worldSquare
			for i := range worldBlocks {
				sq := worldSquare{Image: wilderness}
				most, count := 0, 0
				for _, id := range slices.Sorted(maps.Keys(counts[j][i])) {
					if n := counts[j][i][id]; n > count {
						most, count = id, n
					}
				}
				if terrain := s.cfg.Data.Terrains.ID(most); terrain != nil && terrain.Image.Default != "" {
					sq.Image = terrain.Image.Default
				}
				sq.Image = data.ImageFolder + sq.Image

				if here := settled[j][i]; len(here) == 1 {
					link, err := t.SettlementLink(here[0])
					if err != nil {
						return err
					}
					sq.Label = template.HTML(link)
				} else {
					centre, err := tx.Tile((i-half)*worldBlock, (j-half)*worldBlock)
					if err != nil {
						return err
					}
					sq.Label = template.HTML(html.EscapeString(t.RegionName(centre)))
				}
				row = append(row, sq)
			}
			rows = append(rows, row)
		}
		return nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "world.html", struct{ Rows [][]worldSquare }{rows})
}

// The sizes of the map editor's map: what it shows when not told, and the
// most it will show. The Ruby had no most.
const (
	editMapSize    = 19
	editMapMaxSize = 41
	// editMapMaxCoord bounds the x and y the editor centres on, far beyond
	// any map, so that its sums cannot overflow: at the largest int the
	// loop over the rows never ended.
	editMapMaxCoord = 1_000_000
)

// editMapPage is what edit-map.html lays out.
type editMapPage struct {
	X, Y, Size int
	Moves      []editMove
	Regions    []selectOption
	Map        [][]mapTile
}

// editMove is one of the buttons that shift the editor's map.
type editMove struct {
	Label  string
	Action string
	Page   *editMapPage
}

// tileField matches the name of the text box of a tile: its x and y.
var tileField = regexp.MustCompile(`^(-?[0-9]+),(-?[0-9]+)$`)

// editMap is the map editor: a map with the id of each tile's terrain in a
// box to change, and a region for the changed tiles to join.
//
// Ruby: edit-map.cgi. Differences:
//
//   - Only an administrator may use it. The Ruby let anyone redraw the
//     world.
//   - A terrain or a region the data does not know is not stored. The Ruby
//     stored any number.
//   - The map is at most 41 tiles across, and is read with one query.
//   - Its centre is at most editMapMaxCoord from (0, 0) either way.
func (s *server) editMap(w http.ResponseWriter, r *http.Request) {
	var page editMapPage
	ok := s.asAdmin(w, r, func(t *game.Turn, session *store.Session) error {
		page.X, page.Y, page.Size = formInt(r, "x"), formInt(r, "y"), formInt(r, "size")
		if page.Size == 0 {
			page.Size = editMapSize
		}
		page.Size = min(max(page.Size, 1), editMapMaxSize)
		page.X, page.Y = clampCoord(page.X), clampCoord(page.Y)
		region := formInt(r, "option")

		if r.Method == http.MethodPost {
			step := page.Size - 1
			switch r.PostForm.Get("action") {
			case "north":
				page.Y -= step
			case "south":
				page.Y += step
			case "west":
				page.X -= step
			case "east":
				page.X += step
			case "edit":
				if err := editTiles(t, r, region); err != nil {
					return err
				}
			}
		}
		page.X, page.Y = clampCoord(page.X), clampCoord(page.Y)

		for _, label := range []string{"West", "North", "South", "East"} {
			page.Moves = append(page.Moves, editMove{Label: label, Action: strings.ToLower(label), Page: &page})
		}
		for reg := range t.Data.Regions.All() {
			page.Regions = append(page.Regions, selectOption{
				Value: strconv.Itoa(reg.ID), Label: reg.Name, Selected: reg.ID == region,
			})
		}

		reach := page.Size / 2
		found, err := t.Tx.TilesInRect(page.X-reach, page.Y-reach, page.X+reach, page.Y+reach)
		if err != nil {
			return err
		}
		mapped := make(map[[2]int]store.Tile, len(found))
		for _, tile := range found {
			mapped[[2]int{tile.X, tile.Y}] = tile
		}
		season := t.Season()
		for y := page.Y - reach; y <= page.Y+reach; y++ {
			var row []mapTile
			for x := page.X - reach; x <= page.X+reach; x++ {
				tile, ok := mapped[[2]int{x, y}]
				if !ok {
					tile = store.Unmapped(x, y)
				}
				terrain := t.Terrain(tile)
				sq := mapTile{
					Image: data.ImageFolder + terrain.Image.For(season),
					Edit: &tileEdit{
						Region: t.RegionName(tile),
						Name:   strconv.Itoa(x) + "," + strconv.Itoa(y),
						Value:  terrain.ID,
					},
				}
				if b := t.Building(tile); b != nil {
					sq.Building = game.Capitalize(b.Name)
				}
				row = append(row, sq)
			}
			page.Map = append(page.Map, row)
		}
		return nil
	})
	if ok {
		s.render(w, r, "edit-map.html", page)
	}
}

// clampCoord bounds a coordinate the map editor centres on to
// editMapMaxCoord either way.
//
// Ruby: none; the Ruby's integers did not overflow.
func clampCoord(n int) int {
	return min(max(n, -editMapMaxCoord), editMapMaxCoord)
}

// editTiles stores the terrains the editor's form sent, one field for each
// tile, and puts the tiles that changed in the region chosen.
//
// Ruby: the "edit" branch of input_action in edit-map.cgi.
func editTiles(t *game.Turn, r *http.Request, regionID int) error {
	if t.Data.Regions.ID(regionID) == nil {
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(r.PostForm)) {
		m := tileField.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		x, errX := strconv.Atoi(m[1])
		y, errY := strconv.Atoi(m[2])
		terrain, errT := strconv.Atoi(r.PostForm.Get(name))
		if errX != nil || errY != nil || errT != nil || t.Data.Terrains.ID(terrain) == nil {
			continue
		}
		if err := t.EditTile(x, y, terrain, regionID); err != nil {
			return err
		}
	}
	return nil
}

// terrains lists the id of every terrain, for the map editor.
//
// Ruby: terrain.cgi, which was open to anyone, and sorted the ids as
// strings: 1, 10, 11, 2. They are in order here.
func (s *server) terrains(w http.ResponseWriter, r *http.Request) {
	var list []*data.Terrain
	ok := s.asAdmin(w, r, func(t *game.Turn, _ *store.Session) error {
		list = slices.Collect(t.Data.Terrains.All())
		return nil
	})
	if ok {
		s.render(w, r, "terrain.html", list)
	}
}

// markovParagraphs and markovWords are how much nonsense the page makes.
//
// Ruby: 5.times { markov.chain(50) } in markov.cgi.
const (
	markovParagraphs = 5
	markovWords      = 50
	// markovMessages is how many of a player's messages are read. The
	// Ruby read them all.
	markovMessages = 1000
)

// markov shows a player nonsense made out of what a player, named by id,
// has said on the chat page.
//
// Ruby: markov.cgi. It meant to add what a player had said in the game
// when the player was the one asking, but compared the id from the cookie
// with the one from the query as a number with a string, so it never did;
// chat is all anyone gets. The page needs a session, and the words are
// escaped. With nothing said, the Ruby crashed; the page is empty.
func (s *server) markov(w http.ResponseWriter, r *http.Request) {
	var paragraphs []string
	ok := s.asPlayer(w, r, func(t *game.Turn, _ *store.Session) error {
		said, err := t.Tx.ChatTextBy(formInt(r, "id"), markovMessages)
		if err != nil {
			return err
		}
		source := ""
		for _, text := range said {
			// A message is stored as HTML; the template escapes it again.
			source += " " + html.UnescapeString(text)
		}
		paragraphs = game.Markov(t.Rand, source, markovParagraphs, markovWords)
		return nil
	})
	if ok {
		s.render(w, r, "markov.html", paragraphs)
	}
}
