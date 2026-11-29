// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"html"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/playbymail/shintolin/internal/store"
)

// What a player says of themselves on their profile, and what a leader
// says of a settlement on its page.

// The most characters each piece of a profile or of a settlement's page
// may have. The lines have the lengths of their columns in the original
// schema; the Ruby left MySQL to cut what was too long. A description was
// a mediumtext, and had no limit worth the name.
const (
	MaxDescriptionLength = 5000
	MaxURLLength         = 100
	MaxMottoLength       = 100
	MaxTitleLength       = 32
)

// What a player has when they have said nothing of themselves.
//
// Ruby: User#description, User#image and Settlement#image.
const (
	DefaultUserDescription = "A rather non-descript individual."
	DefaultUserImage       = "images/cave_art.jpg"
	DefaultSettlementImage = "images/p_huts.jpg"
)

// The edits profile.cgi and settlement.cgi take: the values of the action
// field of their forms.
const (
	EditDescription   = "description"
	EditImage         = "image"
	EditName          = "name"
	EditMotto         = "motto"
	EditTitle         = "title"
	EditWebsite       = "website"
	EditAllowNewUsers = "allow_new_users"
)

// clip cuts s to at most limit characters.
func clip(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit])
	}
	return s
}

// cleanLine tidies a line of text a player typed: it must be valid text,
// what cannot be shown is dropped, and it is cut to limit characters.
func cleanLine(s string, limit int) string {
	s = strings.Map(func(c rune) rune {
		if c == utf8.RuneError || !unicode.IsPrint(c) {
			return -1
		}
		return c
	}, strings.ToValidUTF8(s, ""))
	return strings.TrimSpace(clip(strings.TrimSpace(s), limit))
}

// cleanText tidies a description: several lines, each ended by a newline
// alone, with nothing in it that cannot be shown.
//
// Ruby: insert_breaks, which turned each carriage return into <br> and
// dropped the newlines, so the breaks were stored. Here the text is stored
// as typed and DescriptionHTML makes the breaks when it is shown.
func cleanText(s string, limit int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.Map(func(c rune) rune {
		if c != '\n' && !unicode.IsPrint(c) {
			return -1
		}
		return c
	}, s)
	return strings.TrimSpace(clip(strings.TrimSpace(s), limit))
}

// DescriptionHTML returns a description as HTML: escaped, with a <br> at
// the end of each line.
//
// Ruby: insert_breaks, at the other end; see cleanText.
func DescriptionHTML(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>")
}

// ExternalURL returns the address a player gave for a picture or a
// website in a form that is safe to link to: an http or https address with
// a host. An address with no scheme is taken to be http. It returns "" for
// anything else.
//
// Ruby: http, which put http:// before whatever it was given, a
// javascript: address included, and made https://example.com into
// http://https://example.com.
func ExternalURL(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if lower := strings.ToLower(s); !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		if strings.Contains(s, "://") {
			return "" // some other scheme
		}
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}

// EditProfile changes one piece of a player's own profile: the description
// or the address of the picture. Any other edit does nothing.
//
// Ruby: input_action in profile.cgi. The text is stored as typed, cut to
// its limit; it is escaped, and the address checked, when it is shown.
func (t *Turn) EditProfile(u *store.User, edit, text string) error {
	switch edit {
	case EditDescription:
		return t.Tx.SetDescription(u.ID, cleanText(text, MaxDescriptionLength))
	case EditImage:
		return t.Tx.SetImage(u.ID, cleanLine(text, MaxURLLength))
	}
	return nil
}

// EditSettlement changes one piece of a settlement's page for its leader.
// It returns what to tell the editor, as HTML, which is nothing when the
// edit was made; an edit by anyone but the leader, or one the page does
// not have, does nothing.
//
// Ruby: input_action in settlement.cgi, which said nothing either way.
// New: a name must be one settle would take, and one that another
// settlement has is refused. The Ruby stored any name, the empty one and
// another settlement's included.
func (t *Turn) EditSettlement(editor *store.User, s *store.Settlement, edit, text string) (string, error) {
	if editor == nil || s.LeaderID == 0 || s.LeaderID != editor.ID {
		return "", nil
	}
	switch edit {
	case EditAllowNewUsers:
		s.AllowNewUsers = text == "1"
	case EditDescription:
		s.Description = cleanText(text, MaxDescriptionLength)
	case EditImage:
		s.Image = cleanLine(text, MaxURLLength)
	case EditMotto:
		s.Motto = cleanLine(text, MaxMottoLength)
	case EditTitle:
		s.Title = cleanLine(text, MaxTitleLength)
	case EditWebsite:
		s.Website = cleanLine(text, MaxURLLength)
	case EditName:
		name := settlementName(text)
		if name == "" {
			return "You must choose a name for your community.", nil
		}
		other, err := t.Tx.SettlementByName(name)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
		if other != nil && other.ID != s.ID {
			return "There is already a settlement of that name.", nil
		}
		s.Name = name
	default:
		return "", nil
	}
	return "", t.Tx.UpdateSettlement(s)
}

// EditTile sets the terrain of a tile for the map editor, and puts the
// tile in a region. A tile that already has that terrain is left as it
// is, region and all, and wilderness that has no row is not given one.
//
// Ruby: update_tile in edit-map.cgi. A new tile has the hp the column
// gave it there, 3, and no building.
func (t *Turn) EditTile(x, y, terrainID, regionID int) error {
	tile, err := t.Tx.Tile(x, y)
	if err != nil {
		return err
	}
	if t.Terrain(tile).ID == terrainID {
		return nil
	}
	if !tile.Exists {
		return t.Tx.SetTile(store.Tile{X: x, Y: y, RegionID: regionID, HP: newTileHP, Terrain: terrainID})
	}
	tile.Terrain, tile.RegionID = terrainID, regionID
	return t.Tx.UpdateTile(tile)
}

// newTileHP is the hp of a tile the map editor makes: the default of the
// column in the original schema.
const newTileHP = 3
