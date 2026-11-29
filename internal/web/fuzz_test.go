// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// fuzzMarker is put into every free-text field FuzzRequests sends. No
// template contains it, so a page that shows it unescaped is showing
// player text as HTML.
const fuzzMarker = "<q z>"

// fuzzTimeout is the longest one request may take before the fuzz target
// counts it as a hang.
const fuzzTimeout = 5 * time.Second

// newMemorySite is newSite over a database in memory, which a fuzz target
// can afford to make for every input.
func newMemorySite(t *testing.T) *site {
	t.Helper()
	st, err := store.Open(store.Memory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	d, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, store: st, now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	cfg := Config{Store: st, Data: d, Now: func() time.Time { return s.now },
		Rand: game.NewRand(1, 2), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if s.handler, err = NewHandler(cfg); err != nil {
		t.Fatal(err)
	}
	return s
}

// FuzzRequests sends a sequence of requests to every page, with fields
// chosen by the fuzzer, as a logged-in administrator, a second player and
// a stranger. No request may fail with a 5xx, take longer than
// fuzzTimeout, or bring back player text unescaped.
//
// Each step of prog is three bytes: the page and who asks, a choice within
// the page, and a number. a and b are free text, and are also read as
// numbers where a page wants one.
func FuzzRequests(f *testing.F) {
	f.Add([]byte{0, 0, 1, 1, 0, 0}, "hello", "1")
	f.Add([]byte{3, 1, 0, 4, 2, 1, 5, 0, 3}, "Dunmoor", "2")
	f.Add([]byte{6, 4, 0, 6, 9, 0, 0, 30, 2}, "-99999", "99999")
	f.Add([]byte{7, 0, 0, 8, 0, 0, 2, 1, 7}, "Zed", "secret")

	actionNames := game.Actions()
	f.Fuzz(func(t *testing.T, prog []byte, a, b string) {
		if len(prog) > 3*16 {
			prog = prog[:3*16]
		}
		s := newMemorySite(t)
		s.signUp("Ug", "secret")
		s.signUp("Og", "secret")
		d, err := data.Load()
		if err != nil {
			t.Fatal(err)
		}
		err = s.store.Update(t.Context(), func(tx *store.Tx) error {
			region := d.Regions.Key("Midlands").ID
			for x := 3; x <= 7; x++ {
				for y := 7; y <= 11; y++ {
					tile := store.Tile{X: x, Y: y, RegionID: region, HP: 3, Terrain: d.Terrains.Key("grassland").ID}
					switch {
					case x == 4 && y == 9:
						tile.BuildingID, tile.BuildingHP = d.Buildings.Key("hut").ID, 20
					case x == 4 && y == 10:
						tile.BuildingID, tile.BuildingHP = d.Buildings.Key("totem").ID, 30
					case x == 6 && y == 9:
						tile.Terrain = d.Terrains.Key("forest").ID
					}
					if err := tx.SetTile(tile); err != nil {
						return err
					}
				}
			}
			home, err := tx.CreateSettlement("Dunmoor", 4, 10, s.now)
			if err != nil {
				return err
			}
			ug, _ := tx.UserByName("Ug")
			og, _ := tx.UserByName("Og")
			for _, u := range []*store.User{ug, og} {
				if err := tx.SetPosition(u.ID, 5, 9, 0); err != nil {
					return err
				}
				if _, err := tx.ChangeInventory(u.ID, d.Items.Key("stick").ID, 5); err != nil {
					return err
				}
			}
			if err := tx.SetSettlement(og.ID, home); err != nil {
				return err
			}
			return tx.SetAdmin(ug.ID, true)
		})
		if err != nil {
			t.Fatal(err)
		}
		ug, og := s.logIn("Ug", "secret"), s.logIn("Og", "secret")

		text := a + fuzzMarker + b
		n := strconv.Itoa(fuzzNumber(b))
		for step := 0; step+3 <= len(prog); step += 3 {
			page, choice, num := prog[step], prog[step+1], prog[step+2]
			cookie := []*http.Cookie{ug, og, nil}[int(page>>4)%3]
			req := request{method: http.MethodPost, cookie: cookie}
			switch page % 9 {
			case 0:
				req.path = "/game.cgi"
				req.form = url.Values{"action": {actionNames[int(choice)%len(actionNames)]},
					"item": {strconv.Itoa(int(num))}, "number": {n}, "building": {strconv.Itoa(int(num % 20))},
					"x": {strconv.Itoa(int(choice%3) - 1)}, "y": {strconv.Itoa(int(num%3) - 1)}, "z": {strconv.Itoa(int(num % 2))},
					"text": {text}, "option": {b}, "target": {[]string{a, "2:user", "1:user", "1:animal", "4,9:building"}[int(num)%5]}}
			case 1:
				req.path, req.form = "/chat.cgi", url.Values{"action": {"chat"}, "text": {text}}
			case 2:
				req.path, req.form = "/skills.cgi", url.Values{"action": {[]string{"buy", "sell", a}[int(choice)%3]}, "skill": {strconv.Itoa(int(num))}}
			case 3:
				req.path = "/profile.cgi"
				req.form = url.Values{"id": {strconv.Itoa(int(num%3) + 1)}, "action": {[]string{game.EditDescription, game.EditImage, a}[int(choice)%3]}, "text": {text}}
			case 4:
				edits := []string{game.EditDescription, game.EditImage, game.EditMotto, game.EditTitle, game.EditWebsite, game.EditAllowNewUsers, "vote", a}
				req.path = "/settlement.cgi"
				req.form = url.Values{"id": {strconv.Itoa(int(num%2) + 1)}, "action": {edits[int(choice)%len(edits)]}, "text": {text}, "option": {b}}
			case 5:
				req.path = "/edit-map.cgi"
				req.form = url.Values{"action": {[]string{"north", "south", "west", "east", "edit", a}[int(choice)%6]},
					"x": {a}, "y": {b}, "size": {strconv.Itoa(int(num % 32))}, "option": {strconv.Itoa(int(num))},
					fmt.Sprintf("%d,%d", int(int8(choice)), int(int8(num))): {b}}
			case 6:
				req.method, req.form = http.MethodGet, nil
				q := url.Values{"id": {a}, "x": {a}, "y": {b}, "size": {strconv.Itoa(int(num % 32))},
					"metric": {b}, "msg": {a}, "username": {text}, "settlement": {b}}
				paths := []string{"/", "/index.cgi", "/game.cgi", "/chat.cgi", "/skills.cgi", "/map.cgi", "/settle.cgi",
					"/profile.cgi", "/settlement.cgi", "/rankings.cgi", "/world.cgi", "/edit-map.cgi", "/terrain.cgi", "/markov.cgi"}
				req.path = paths[int(choice)%len(paths)] + "?" + q.Encode()
			case 7:
				req.path, req.cookie = "/signup.cgi", nil
				req.form = url.Values{"username": {a}, "email": {b}, "password_1": {b}, "password_2": {[]string{b, a}[int(num)%2]}, "settlement": {n}}
			case 8:
				req.path, req.cookie = "/game.cgi", nil
				req.form = url.Values{"username": {a}, "password": {b}}
			}
			fuzzCheck(t, s, req)
		}
		// Every page that shows player text, as each of them sees it.
		for _, cookie := range []*http.Cookie{ug, og, nil} {
			for _, path := range []string{"/game.cgi", "/chat.cgi", "/profile.cgi?id=1", "/profile.cgi?id=2",
				"/settlement.cgi?id=1", "/rankings.cgi", "/markov.cgi?id=1", "/index.cgi"} {
				fuzzCheck(t, s, request{method: http.MethodGet, path: path, cookie: cookie})
			}
		}
	})
}

// fuzzCheck sends one request and checks the answer.
func fuzzCheck(t *testing.T, s *site, req request) {
	t.Helper()
	// A hang never returns to be checked, so it crashes the target.
	timer := time.AfterFunc(fuzzTimeout, func() {
		panic(fmt.Sprintf("%s %s took longer than %v; form %v", req.method, req.path, fuzzTimeout, req.form))
	})
	rec := s.do(req)
	timer.Stop()
	if rec.Code >= 500 {
		t.Fatalf("%s %s %v: status %d: %s", req.method, req.path, req.form, rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); strings.Contains(body, fuzzMarker) {
		i := strings.Index(body, fuzzMarker)
		t.Fatalf("%s %s %v: player text unescaped in the page: ...%s...", req.method, req.path, req.form,
			body[max(0, i-200):min(len(body), i+100)])
	}
}

// fuzzNumber reads a number from fuzz text, as a page would.
func fuzzNumber(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// FuzzClientIP reads any headers and peer address: it must not fail, and
// what it trusts from X-Forwarded-For must be an address.
func FuzzClientIP(f *testing.F) {
	f.Add("192.0.2.1:1234", "203.0.113.9, 198.51.100.7", true)
	f.Add("[::1]:80", "", false)
	f.Add("nonsense", ",,,", true)
	f.Fuzz(func(t *testing.T, remote, forwarded string, trust bool) {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", forwarded)
		got := clientIP(r, trust)
		if trust && forwarded != "" && got != "" && !strings.Contains(remote, got) {
			if _, err := netip.ParseAddr(got); err != nil {
				t.Fatalf("clientIP = %q, from X-Forwarded-For %q, is not an address", got, forwarded)
			}
		}
	})
}
