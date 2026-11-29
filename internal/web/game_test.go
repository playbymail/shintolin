// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// scene is a site with two players, Ug and Og, standing at (5, 9) on
// grassland, and Ug logged in.
type scene struct {
	*site
	d      *data.Data
	ug, og int
	cookie *http.Cookie
}

func newScene(t *testing.T) *scene {
	t.Helper()
	d, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	sc := &scene{site: newSite(t, Config{}), d: d}
	sc.signUp("Ug", "secret")
	sc.signUp("Og", "secret")
	sc.ug, sc.og = sc.user("Ug").ID, sc.user("Og").ID
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "", 0)
		if err := tx.SetPosition(sc.ug, 5, 9, 0); err != nil {
			return err
		}
		return tx.SetPosition(sc.og, 5, 9, 0)
	})
	sc.cookie = sc.logIn("Ug", "secret")
	return sc
}

func (sc *scene) setTile(tx *store.Tx, x, y int, terrain, building string, buildingHP int) {
	sc.t.Helper()
	tile := store.Tile{X: x, Y: y, RegionID: sc.d.Regions.Key("Midlands").ID, HP: 3, Terrain: sc.d.Terrains.Key(terrain).ID}
	if building != "" {
		tile.BuildingID, tile.BuildingHP = sc.d.Buildings.Key(building).ID, buildingHP
	}
	if err := tx.SetTile(tile); err != nil {
		sc.t.Fatal(err)
	}
}

// page returns Ug's game screen.
func (sc *scene) page() string {
	sc.t.Helper()
	rec := sc.get("/game.cgi", sc.cookie)
	if rec.Code != http.StatusOK {
		sc.t.Fatalf("GET /game.cgi: status %d: %s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// wantAll and wantNone check a page for pieces of markup.
func wantAll(t *testing.T, body string, pieces ...string) {
	t.Helper()
	for _, p := range pieces {
		if !strings.Contains(body, p) {
			t.Errorf("page lacks %q", p)
		}
	}
	if t.Failed() {
		t.Logf("page:\n%s", body)
	}
}

func wantNone(t *testing.T, body string, pieces ...string) {
	t.Helper()
	for _, p := range pieces {
		if strings.Contains(body, p) {
			t.Errorf("page has %q", p)
		}
	}
}

func TestGameScreen(t *testing.T) {
	sc := newScene(t)
	wolf := sc.d.Animals.Key("wolf")
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "hut", 30)
		sc.setTile(tx, 5, 8, "grassland", "", 0)
		sc.setTile(tx, 6, 9, "deep_lake", "", 0)
		sc.setTile(tx, 4, 9, "dirt_track", "", 0)
		for range 2 {
			if _, err := tx.InsertAnimal(store.Animal{TypeID: wolf.ID, X: 5, Y: 9, HP: 40}); err != nil {
				return err
			}
		}
		_, err := tx.PutMessage(store.MsgTalk, "nice &amp; warm", sc.og, 0, sc.now)
		return err
	})
	body := sc.page()

	if n := strings.Count(body, `<td class="map"`); n != 25 {
		t.Errorf("the map has %d tiles, want 25", n)
	}
	wantAll(t, body,
		// The location bar and the map.
		`<div class="locationbox">The Midlands - Mid Winter</div>`,
		`<td class="map" style="background-image:url('images/p_grass.jpg')">`,
		`<td class="map" style="background-image:url('images/p_wilderness.jpg')">`,
		`<span class="mapdata" style="color:#990000">Hut</span><br>`,
		`<span class="mapdata" style="color:#0000BB">2 wolves</span><br>`,
		`<span class="mapdata">1 person</span>`,
		// Grassland costs 1, which is not shown; wilderness 2; a track half.
		`<input class="movebutton" type="submit" value="N"/>`,
		`<input class="movebutton" type="submit" value="S: 2ap"/>`,
		`<input class="movebutton" type="submit" value="W: 0.5ap"/>`,
		`<input class="movebutton" type="submit" value="Enter"/>`,
		`<input type="hidden" name="x" value="-1" />`,
		`<input type="hidden" name="z" value="1" />`,
		// The statistics. The hut adds half an AP an hour.
		`You are <a href="profile.cgi?id=1" class="ally" title="">Ug</a>.`,
		`HP: <b>50/50</b> AP: <b>100/100</b> <span style="font-size:80%">(3.5 AP/hour)</span> Hunger: <b>9/12</b>`,
		`Level: <b>0</b>&nbsp;&nbsp;<b>XP:</b> Wanderer: <b>0</b> Herbalist: <b>0</b> Crafter: <b>0</b> Warrior: <b>0</b>`,
		// The forms.
		`<input type="submit" value="Attack" />`,
		`<option value="0:user">No-one</option>`,
		`<option value="1:animal">the wolf (40hp)</option>`,
		`<option value="2:user">Og</option>`,
		`<option value="5,9:building">the hut</option>`,
		`<option value="24">Fist (10%, 1 dmg)</option>`,
		`<input type="submit" value="Use" />`,
		`<option value="23">Noobcake</option>`,
		`<option value="0:user">Self</option>`,
		`<input type="submit" value="Craft" />`,
		`<option value="7">Hand axe (`,
		`<input type="submit" value="Give" />`,
		`<option value="10">10</option>`,
		`<option value="23">Noobcakes</option>`,
		`<input type="submit" value="Drop" />`,
		`<input type="submit" value="Say" />`,
		`<input type="text" class="text" name="text" maxlength="200" style="width:300px" />`,
		`<br>Volume: `,
		`<option value="Whisper">Whisper</option>`,
		`<input type="submit" value="Write" />`,
		`<input type="submit" value="Search" />`,
		`<input type="hidden" name="action" value="search" />`,
		`<input type="submit" value="Refresh" />`,
		`<input type="submit" value="Log out" />`,
		// The description, the inventory and the messages.
		`There is a hut here. Two wolves are here. Standing here is <a href="profile.cgi?id=2" class="neutral" title="">Og</a>.`,
		`<b>Weight: Light</b>`,
		`<div title="a cake decorated with a picture of a cuddly bear surrounded by pink hearts">9 x noobcakes</div>`,
		`<div class='talk'><a href="profile.cgi?id=2" class="neutral" title="">Og</a> said <i>"nice &amp; warm"</i><span class="time"> 0 seconds ago.</span></div>`,
	)
	wantNone(t, body,
		`value="E"`, `value="E:`, // deep water, and Ug cannot swim
		`value="Take"`, `value="Sow"`, // no stockpile, no field
		`value="Chop Tree`, `value="Join Settlement"`,
		`value="Build"`, // a sound hut, and no skill to improve it
		"Totally exhausted", "You are dazed", "ipwarning", "You must wait",
		`selected="yes"`,
	)

	// Every form carries the session's CSRF value.
	csrf := csrfOf(t, body)
	if forms, fields := strings.Count(body, "<form"), strings.Count(body, `name="csrf" value="`+csrf+`"`); forms != fields || forms < 15 {
		t.Errorf("%d forms, %d with the csrf value", forms, fields)
	}
}

// What the player chose stays chosen on the page that answers the request.
func TestGameScreenKeepsSelection(t *testing.T) {
	sc := newScene(t)
	csrf := csrfOf(t, sc.page())
	rec := sc.post("/game.cgi", url.Values{
		"action": {"refresh"}, "csrf": {csrf}, "item": {"23"}, "target": {"2:user"},
	}, sc.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	wantAll(t, body,
		`<option selected="yes" value="23">Noobcake</option>`,
		`<option selected="yes" value="2:user">Og</option>`,
	)
	wantNone(t, body, `<option selected="yes" value="0:user">`)

	// An action that is not ported yet shows the screen, as refresh does.
	rec = sc.post("/game.cgi", url.Values{"action": {"chop tree"}, "csrf": {csrf}}, sc.cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `value="Search"`) {
		t.Errorf("an unported action: status %d", rec.Code)
	}
}

// act posts an action as Ug and returns the page that answers it.
func (sc *scene) act(action string, fields ...string) string {
	sc.t.Helper()
	form := url.Values{"action": {action}, "csrf": {csrfOf(sc.t, sc.page())}}
	for i := 0; i+1 < len(fields); i += 2 {
		form.Set(fields[i], fields[i+1])
	}
	rec := sc.post("/game.cgi", form, sc.cookie)
	if rec.Code != http.StatusOK {
		sc.t.Fatalf("%s: status %d: %s", action, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestGameActions(t *testing.T) {
	sc := newScene(t)
	stick := sc.d.Items.Key("stick")
	id := strconv.Itoa(stick.ID)
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 8, "grassland", "stockpile", 10)
		_, err := tx.ChangeInventory(sc.ug, stick.ID, 6)
		return err
	})

	// Give: the outcome is shown, and the page shows the player as they
	// now are.
	sc.now = sc.now.Add(time.Minute)
	body := sc.act("give", "item", id, "number", "2", "target", strconv.Itoa(sc.og)+":user")
	wantAll(t, body,
		`<b>You give two sticks to Og.</b>`,
		`AP: <b>99/100</b>`,
		`4 x sticks`,
	)
	// The gift is news to the one who received it.
	sc.update(func(tx *store.Tx) error {
		ms, err := tx.MessagesFor(5, 9, 0, sc.og, sc.now)
		if err != nil {
			return err
		}
		if len(ms) != 1 || ms[0].Text != "$ACTOR gave two sticks to $TARGET" || ms[0].SpeakerID != sc.ug {
			t.Errorf("Og's messages: %+v", ms)
		}
		return nil
	})
	if got := sc.user("Ug").LastAction; !got.Equal(sc.now) {
		t.Errorf("last action = %v, want %v", got, sc.now)
	}

	// Drop costs nothing.
	wantAll(t, sc.act("drop", "item", id, "number", "1"), `<b>You drop a stick.</b>`, `AP: <b>99/100</b>`, `3 x sticks`)

	// Move: north to the stockpile, where there is something to take.
	body = sc.act("move", "x", "0", "y", "-1", "z", "0")
	wantAll(t, body, `<b>You head North.</b>`, `AP: <b>98/100</b>`, `value="Take"`)
	if u := sc.user("Ug"); u.X != 5 || u.Y != 8 {
		t.Errorf("Ug is at (%d, %d)", u.X, u.Y)
	}
	wantAll(t, sc.act("give", "item", id, "number", "3", "target", "5,8:building"),
		`<b>You give three sticks to the stockpile.</b>`)
	wantAll(t, sc.act("take", "item", id, "number", "2"),
		`<b>You take two sticks from the stockpile.</b>`, `AP: <b>96/100</b>`, `2 x sticks`)

	// Search always costs its AP and always says something.
	wantAll(t, sc.act("search"), `AP: <b>95/100</b>`, `<b>Searching the area, you find `)

	// Refresh does nothing and does not count as an action.
	last := sc.user("Ug").LastAction
	sc.now = sc.now.Add(time.Minute)
	wantNone(t, sc.act("refresh"), `<b>You `)
	if got := sc.user("Ug").LastAction; !got.Equal(last) {
		t.Errorf("refresh moved the last action to %v", got)
	}
}

func TestGameActionsRefused(t *testing.T) {
	sc := newScene(t)
	csrf := csrfOf(t, sc.page())
	north := url.Values{"action": {"move"}, "x": {"0"}, "y": {"-1"}, "z": {"0"}}

	// Without the CSRF value nothing is done.
	if rec := sc.post("/game.cgi", north, sc.cookie); rec.Code != http.StatusForbidden {
		t.Errorf("no csrf: status %d", rec.Code)
	}
	// Nor from a link.
	rec := sc.get("/game.cgi?action=move&x=0&y=-1&z=0&csrf="+csrf, sc.cookie)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "You head") {
		t.Errorf("a GET: status %d", rec.Code)
	}
	// A move of more than a step is a bad request, and changes nothing.
	far := url.Values{"action": {"move"}, "x": {"3"}, "csrf": {csrf}}
	if rec := sc.post("/game.cgi", far, sc.cookie); rec.Code != http.StatusBadRequest {
		t.Errorf("a long move: status %d", rec.Code)
	}
	if u := sc.user("Ug"); u.X != 5 || u.Y != 9 || u.APTenths != 1000 {
		t.Errorf("Ug is at (%d, %d) with %d ap", u.X, u.Y, u.APTenths)
	}

	// A player with no AP can do nothing.
	sc.update(func(tx *store.Tx) error {
		_, err := tx.ChangeAP(sc.ug, -1000)
		return err
	})
	north.Set("csrf", csrf)
	rec = sc.post("/game.cgi", north, sc.cookie)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "You head") {
		t.Errorf("no ap: status %d", rec.Code)
	}
	if u := sc.user("Ug"); u.Y != 9 {
		t.Errorf("Ug moved to y %d with no ap", u.Y)
	}
}

func TestGameScreenActionsOfThePlace(t *testing.T) {
	sc := newScene(t)
	sc.update(func(tx *store.Tx) (err error) {
		sc.setTile(tx, 5, 9, "forest", "stockpile", 3)
		if _, err = tx.ChangeStockpile(5, 9, sc.d.Items.Key("log").ID, 4); err != nil {
			return err
		}
		_, err = tx.CreateSettlement("Dun <Moor>", 6, 9, sc.now)
		return err
	})
	body := sc.page()
	wantAll(t, body,
		`<div class="locationbox"><a href="settlement.cgi?id=1" class="neutral" title="A village located in The Wilderness." >Dun &lt;Moor&gt;</a>, The Midlands - Mid Winter</div>`,
		`<input type="submit" value="Take" />`,
		`<option value="15">Logs</option>`,
		` from the stockpile.`,
		`<input type="submit" value="Chop Tree: 8ap" />`,
		`<input type="hidden" name="action" value="chop tree" />`,
		// A damaged stockpile can only be repaired.
		`<input type="submit" value="Build" />`,
		`<select name="building" style="width:10em">`,
		`<option value="3">Repair Stockpile (9ap, 5 x stones)</option>`,
		`There is a ruined stockpile here, containing <span class="small">`,
		`<div title="a heavy wooden log" style="display:inline">4 logs</div></span>.`,
		`<span class="mapdata" style="color:#990000">Stockpile</span>`,
	)
	wantNone(t, body, `value="Join Settlement"`, `value="Enter"`)

	// On the totem pole's own tile there is a settlement to join or leave.
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 6, 9, "grassland", "totem", 30)
		if err := tx.SetPosition(sc.ug, 6, 9, 0); err != nil {
			return err
		}
		return tx.SetWriting(6, 9, 0, "ignored: a totem pole speaks for its settlement")
	})
	body = sc.page()
	wantAll(t, body,
		`<input type="submit" value="Join Settlement" />`,
		`There is a totem pole here. Written on the totem pole are the words <i>"Dun &lt;Moor&gt;, population 0. "</i>`,
	)
	wantNone(t, body, `value="Leave Settlement"`, "ignored")
}

func TestGameScreenInside(t *testing.T) {
	sc := newScene(t)
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "hut", 30)
		if _, err := tx.InsertAnimal(store.Animal{TypeID: sc.d.Animals.Key("wolf").ID, X: 5, Y: 9, HP: 40}); err != nil {
			return err
		}
		return tx.SetPosition(sc.ug, 5, 9, 1)
	})
	body := sc.page()
	wantAll(t, body,
		`<input class="movebutton" type="submit" value="Exit"/>`,
		`<input type="hidden" name="z" value="-1" />`,
		`You are inside a crude hut. Shafts of sunlight break through the wooden staves.`,
		`<option value="5,9:building">the hut</option>`,
	)
	// Og and the wolf are outside: out of sight and out of reach.
	// The pieces are whole tags: the random csrf value can hold any letters.
	wantNone(t, body, "wolf", ">Og<", "person", `value="N"`, `value="NW"`, `value="Say"`, "Standing here")
	if n := strings.Count(body, `class="movebutton"`); n != 1 {
		t.Errorf("%d move buttons inside, want 1", n)
	}
}

func TestGameScreenExhaustedAndDazed(t *testing.T) {
	sc := newScene(t)
	sc.update(func(tx *store.Tx) error {
		if _, err := tx.ChangeUserStat(sc.ug, store.UserHP, -50, 0); err != nil {
			return err
		}
		_, err := tx.ChangeAP(sc.ug, -1025)
		return err
	})
	body := sc.page()
	wantAll(t, body,
		`<b><i>You are dazed. Until you are revived, your actions are limited and you will regain AP more slowly.</i></b>`,
		` <b>Totally exhausted, you collapse where you stand.</b>`,
		// 2.5 AP down at 1 AP an hour, on the hour.
		`You must wait for your AP to recover (about 2 hours, 61 minutes) before you can act.`,
		`AP: <b>-2/100</b> <span style="font-size:80%">(1 AP/hour)</span>`,
		`<input type="submit" value="Refresh" />`,
		`<span class="small"> [dazed]</span>.`,
	)
	wantNone(t, body, "movebutton", `value="Search"`, `value="Attack"`, `value="Drop"`)
	if n := strings.Count(body, "<form"); n != 2 {
		t.Errorf("%d forms for a player who cannot act, want Refresh and Log out", n)
	}

	// Dazed but rested: no fighting or making, and no writing.
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "hut", 30)
		_, err := tx.ChangeAP(sc.ug, 500)
		return err
	})
	body = sc.page()
	wantAll(t, body, `value="Search"`, `value="Use"`, `value="Give"`, `value="Drop"`, `value="Say"`, "movebutton")
	wantNone(t, body, `value="Attack"`, `value="Craft"`, `value="Build"`, `value="Write"`, "Totally exhausted")
}

// Text that players supplied is escaped wherever the screen shows it.
func TestGameScreenEscapes(t *testing.T) {
	sc := newScene(t)
	sc.signUp(`<b>"Ed"</b>`, "secret")
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "signpost", 5)
		if err := tx.SetPosition(sc.user(`<b>"Ed"</b>`).ID, 5, 9, 0); err != nil {
			return err
		}
		return tx.SetWriting(5, 9, 0, `<script>alert(1)</script>`)
	})
	body := sc.page()
	wantAll(t, body,
		`title="">&lt;b&gt;&#34;Ed&#34;&lt;/b&gt;</a>`,
		`<option value="3:user">&lt;b&gt;&#34;Ed&#34;&lt;/b&gt;</option>`,
		`<i>"&lt;script&gt;alert(1)&lt;/script&gt;"</i>`,
	)
	wantNone(t, body, "<script>", `<b>"Ed"</b>`)
}

func TestEncumbrance(t *testing.T) {
	for weight, want := range map[int]string{
		0: "None", 1: "Light", 29: "Light", 30: "Medium", 49: "Medium", 50: "Heavy",
		59: "Heavy", 60: "Very Heavy", 69: "Very Heavy",
		70: "You are over encumbered and cannot move", 500: "You are over encumbered and cannot move",
	} {
		if got := encumbrance(weight); got != want {
			t.Errorf("encumbrance(%d) = %q, want %q", weight, got, want)
		}
	}
}
