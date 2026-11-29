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

	"github.com/playbymail/shintolin/internal/store"
)

// Tests for the pages of phase 7: everything but the game screen, the chat
// page and the skills page.

// fetch returns the body of a page, which must answer 200.
func (sc *scene) fetch(path string, cookie *http.Cookie) string {
	sc.t.Helper()
	rec := sc.get(path, cookie)
	if rec.Code != http.StatusOK {
		sc.t.Fatalf("GET %s: status %d: %s", path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// send posts a form to a page with Ug's session and its CSRF value, and
// returns the body of the answer, which must be 200.
func (sc *scene) send(path string, fields ...string) string {
	sc.t.Helper()
	form := url.Values{"csrf": {csrfOf(sc.t, sc.page())}}
	for i := 0; i+1 < len(fields); i += 2 {
		form.Set(fields[i], fields[i+1])
	}
	rec := sc.post(path, form, sc.cookie)
	if rec.Code != http.StatusOK {
		sc.t.Fatalf("POST %s %v: status %d: %s", path, fields, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// found makes a settlement at (x, y) with the given residents, the first
// of them its leader.
func (sc *scene) found(tx *store.Tx, name string, x, y int, residents ...int) int {
	sc.t.Helper()
	sc.setTile(tx, x, y, "grassland", "totem", 30)
	id, err := tx.CreateSettlement(name, x, y, sc.now)
	if err != nil {
		sc.t.Fatal(err)
	}
	for _, r := range residents {
		if err := tx.SetSettlement(r, id); err != nil {
			sc.t.Fatal(err)
		}
	}
	if len(residents) > 0 {
		st, _ := tx.SettlementByID(id)
		st.LeaderID = residents[0]
		if err := tx.UpdateSettlement(st); err != nil {
			sc.t.Fatal(err)
		}
	}
	return id
}

func TestPlayerPagesNeedASession(t *testing.T) {
	sc := newScene(t)
	for _, path := range []string{"/map.cgi", "/settle.cgi", "/markov.cgi?id=1", "/edit-map.cgi", "/terrain.cgi"} {
		wantRedirect(t, sc.get(path, nil), "/index.cgi?msg="+msgBadPassword)
		stale := &http.Cookie{Name: sessionCookie, Value: "no-such-session"}
		wantRedirect(t, sc.get(path, stale), "/index.cgi?msg="+msgBadPassword)
	}
	// And the pages that anyone may see do not.
	for _, path := range []string{"/profile.cgi?id=1", "/rankings.cgi", "/world.cgi"} {
		stale := &http.Cookie{Name: sessionCookie, Value: "no-such-session"}
		if rec := sc.get(path, stale); rec.Code != http.StatusOK {
			t.Errorf("GET %s with a stale cookie: status %d", path, rec.Code)
		}
	}
}

func TestMapPage(t *testing.T) {
	sc := newScene(t)
	wolf := sc.d.Animals.Key("wolf")
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "hut", 30)
		sc.setTile(tx, 5, 8, "grassland", "", 0)
		sc.setTile(tx, 9, 13, "forest", "", 0) // the far corner
		_, err := tx.InsertAnimal(store.Animal{TypeID: wolf.ID, X: 5, Y: 8, HP: 40})
		return err
	})
	last := sc.user("Ug").LastAction
	sc.now = sc.now.Add(time.Minute)

	body := sc.fetch("/map.cgi", sc.cookie)
	if n := strings.Count(body, `<td class="map"`); n != 81 {
		t.Errorf("the map has %d tiles, want 81", n)
	}
	wantAll(t, body,
		`<title>Shintolin - Map</title>`,
		`<a class="buttonlink" href="game.cgi">Return</a>`,
		`<div class="gamebox-light">`,
		`<td class="map" style="background-image:url('images/p_grass.jpg')">`,
		`<span class="mapdata" style="color:#990000">Hut</span><br>`,
		// The buttons move the player, through game.cgi.
		`<form method="POST" action="game.cgi">`,
		`<input class="movebutton" type="submit" value="N"/>`,
		`<input class="movebutton" type="submit" value="Enter"/>`,
		`<input type="hidden" name="csrf" value="`+csrfOf(t, sc.page())+`" />`,
	)
	// Without tracking, nobody and nothing is seen.
	wantNone(t, body, `wolf`, `person`)
	if n := strings.Count(body, `class="movebutton"`); n != 9 {
		t.Errorf("the map has %d move buttons, want 9", n)
	}
	// Looking at the map is not an action.
	if got := sc.user("Ug").LastAction; !got.Equal(last) {
		t.Errorf("the map moved lastaction from %v to %v", last, got)
	}

	sc.update(func(tx *store.Tx) error { return tx.AddSkill(sc.ug, sc.d.Skills.Key("tracking").ID) })
	wantAll(t, sc.fetch("/map.cgi", sc.cookie),
		`<span class="mapdata" style="color:#0000BB">Wolf</span><br>`,
		`<span class="mapdata">1 person</span>`,
	)
}

func TestSettlePage(t *testing.T) {
	sc := newScene(t)
	body := sc.fetch("/settle.cgi", sc.cookie)
	wantAll(t, body,
		`<title>Shintolin - Settle</title>`,
		`<h1 class='header'>Create New Settlement</h1>`,
		`<p>There are only 0 huts near here; there must be at least three huts within your field of view (excluding corners) to build a new totem pole.</p>`,
		// The Ruby sent the player back to game.php.
		`<a class='buttonlink' href='game.cgi'>Return</a>`,
	)
	wantNone(t, body, `<form`, `game.php`)

	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 8, "grassland", "hut", 30)
		sc.setTile(tx, 4, 9, "grassland", "hut", 30)
		sc.setTile(tx, 6, 9, "grassland", "hut", 30)
		if _, err := tx.ChangeInventory(sc.ug, sc.d.Items.Key("log").ID, 1); err != nil {
			return err
		}
		return tx.AddSkill(sc.ug, sc.d.Skills.Key("settling").ID)
	})
	body = sc.fetch("/settle.cgi", sc.cookie)
	csrf := csrfOf(t, sc.page())
	wantAll(t, body,
		`<p>This looks like a fine spot to build a settlement. Please choose a name for your new community.</p>`,
		`<form method='post' action='game.cgi'>`,
		`class='text' maxLength='32' name='text' />`,
		`<input type='hidden' name='action' value='settle' />`,
		`<input type='submit' style='font-size:110%' value='Settle!' />`,
	)

	// The form does what it says: build sends the player here, and the
	// form founds the settlement.
	totem := strconv.Itoa(sc.d.Buildings.Key("totem").ID)
	rec := sc.post("/game.cgi", url.Values{"action": {"build"}, "building": {totem}, "csrf": {csrf}}, sc.cookie)
	wantRedirect(t, rec, "/settle.cgi")
	rec = sc.post("/game.cgi", url.Values{"action": {"settle"}, "text": {"Dunmoor"}, "csrf": {csrf}}, sc.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("settle: status %d", rec.Code)
	}
	wantAll(t, rec.Body.String(), `<b>You have established the settlement of Dunmoor. May it grow and prosper.</b>`)
	wantAll(t, sc.fetch("/settle.cgi", sc.cookie), `<p>There is already 1 settlements near here; `)
}

func TestProfilePage(t *testing.T) {
	sc := newScene(t)
	var town int
	sc.update(func(tx *store.Tx) error {
		town = sc.found(tx, "Dunmoor", 20, 20, sc.og)
		if _, err := tx.ChangeAccountStat(sc.og, store.AccountKills, 3); err != nil {
			return err
		}
		if err := tx.SetDonated(sc.og, true); err != nil {
			return err
		}
		return tx.AddSkill(sc.og, sc.d.Skills.Key("foraging").ID)
	})
	sc.now = sc.now.Add(49 * time.Hour)
	sc.cookie = sc.logIn("Ug", "secret")
	ug, og := strconv.Itoa(sc.ug), strconv.Itoa(sc.og)

	// Anyone may look, logged in or not.
	body := sc.fetch("/profile.cgi?id="+og, nil)
	wantAll(t, body,
		`<title>Shintolin - Og</title>`,
		`<h1 class='header'>Og</h1>`,
		`A rather non-descript individual.`,
		`<tr><td><b><i>Donated!</i></b></td></tr>`,
		`<td><a href="settlement.cgi?id=`+strconv.Itoa(town)+`" class="neutral" title="A village located in The Midlands." >Dunmoor</a>`,
		`<td><b>Level: </b></td><td>1</td>`,
		`<td><b>Played since: </b></td><td>2 days ago</td>`,
		`<tr><td><b>Alive since: </b></td><td>2 days ago</td></tr>`,
		`<td><b>Frags: </b></td><td>1</td>`,
		`<td><b>Kills: </b></td><td>3</td>`,
		`<td><b>Deaths: </b></td><td>0</td>`,
		`<td><b>Revives: </b></td><td>0</td>`,
		`<img style='width:300px' src='images/cave_art.jpg' alt='Portrait of Og'/>`,
		`<a class='buttonlink' href='game.cgi'>Return</a>`,
	)
	wantNone(t, body, `<form`, `csrf`, `Leave Settlement`)

	// Another player's profile has no forms either.
	wantNone(t, sc.fetch("/profile.cgi?id="+og, sc.cookie), `<form`, `Leave Settlement`)

	// One's own has the forms, and no settlement to leave.
	body = sc.fetch("/profile.cgi?id="+ug, sc.cookie)
	wantAll(t, body,
		`<form method='post' action='profile.cgi'>`,
		`<textarea rows='5' cols='40' name='text' maxlength='5000'></textarea>`,
		`<input type='hidden' name='action' value='description' />`,
		`<input type='hidden' name='id' value='`+ug+`' />`,
		`<input type='text' class='text' name='text' maxlength='100' style='width:300px' value=''/>`,
		`<input type='hidden' name='action' value='image' />`,
		`<td><i>None</i>`,
	)
	wantNone(t, body, `Donated!`, `Leave Settlement`)

	body = sc.send("/profile.cgi", "id", ug, "action", "description", "text", "Tall & <dark>.\r\nHandsome.")
	wantAll(t, body,
		"Tall &amp; &lt;dark&gt;.<br>Handsome.",
		"<textarea rows='5' cols='40' name='text' maxlength='5000'>Tall &amp; &lt;dark&gt;.\nHandsome.</textarea>",
	)
	body = sc.send("/profile.cgi", "id", ug, "action", "image", "text", "https://example.com/ug.png")
	wantAll(t, body,
		`<img style='width:300px' src='https://example.com/ug.png' alt='Portrait of Ug'/>`,
		`style='width:300px' value='https://example.com/ug.png'/>`,
		"Tall &amp; &lt;dark&gt;.<br>Handsome.",
	)
	// The description is the tooltip of the player's link, where one is
	// asked for.
	wantAll(t, sc.fetch("/profile.cgi?id="+ug, nil), "Tall &amp; &lt;dark&gt;.<br>Handsome.")

	// An address that is no picture's shows the cave painting, and the
	// box still holds what was typed.
	body = sc.send("/profile.cgi", "id", ug, "action", "image", "text", "javascript:alert(1)")
	wantAll(t, body, `src='images/cave_art.jpg'`, `value='javascript:alert(1)'/>`)
	wantNone(t, body, `src='javascript`)

	// Nobody edits another's profile.
	body = sc.send("/profile.cgi", "id", og, "action", "description", "text", "Smells.")
	wantAll(t, body, `<h1 class='header'>Og</h1>`, `A rather non-descript individual.`)
	wantNone(t, body, `Smells.`)
	// Nor without a session, nor without the CSRF value.
	form := url.Values{"id": {ug}, "action": {"description"}, "text": {"Hacked."}}
	wantRedirect(t, sc.post("/profile.cgi", form, nil), "/index.cgi?msg="+msgBadPassword)
	if rec := sc.post("/profile.cgi", form, sc.cookie); rec.Code != http.StatusForbidden {
		t.Errorf("no csrf: status %d", rec.Code)
	}
	wantNone(t, sc.fetch("/profile.cgi?id="+ug, nil), `Hacked.`)

	// A resident may leave from their profile; a dazed one is dazed.
	sc.update(func(tx *store.Tx) error {
		if err := tx.SetSettlement(sc.ug, town); err != nil {
			return err
		}
		return tx.SetHP(sc.ug, 0)
	})
	body = sc.fetch("/profile.cgi?id="+ug, sc.cookie)
	wantAll(t, body,
		`class="ally" title="A village located in The Midlands." >Dunmoor</a>`,
		`<form action="game.cgi" method="post" style="display:inline" >`,
		`<input type="submit" value="Leave Settlement" />`,
		`<input type="hidden" name="action" value="leave settlement" />`,
		`<tr><td><b>Alive since: </b></td><td><i>Dazed</i></td></tr>`,
	)
	sc.update(func(tx *store.Tx) error { return tx.SetHP(sc.ug, 50) })
	wantAll(t, sc.act("leave settlement"), `You are no longer a resident of Dunmoor.`)
	wantNone(t, sc.fetch("/profile.cgi?id="+ug, sc.cookie), `Leave Settlement`)

	// A settlement that is gone is none.
	sc.update(func(tx *store.Tx) error { return tx.SetSettlement(sc.ug, 999) })
	wantAll(t, sc.fetch("/profile.cgi?id="+ug, nil), `<td><i>None</i>`)

	for _, path := range []string{"/profile.cgi", "/profile.cgi?id=99", "/profile.cgi?id=ug"} {
		rec := sc.get(path, sc.cookie)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "No user found!") {
			t.Errorf("GET %s: status %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestSettlementPage(t *testing.T) {
	sc := newScene(t)
	sc.signUp("Zed", "secret")
	zed := sc.user("Zed").ID
	var town int
	sc.update(func(tx *store.Tx) error {
		town = sc.found(tx, "Dunmoor", 20, 20, sc.ug, sc.og)
		sc.found(tx, "Farholm", 60, 60)
		return tx.SetVote(sc.og, sc.ug)
	})
	id := strconv.Itoa(town)
	path := "/settlement.cgi?id=" + id

	// A visitor sees the page and none of its forms.
	body := sc.fetch(path, nil)
	wantAll(t, body,
		`<title>Shintolin - Dunmoor</title>`,
		`<h1 class='header'>Dunmoor</h1>`,
		`<h3 class='header'><i></i></h3>`,
		`<b>Signup link:</b>`,
		`example.com/index.cgi?settlement=`+id,
		`A village located in The Midlands.`,
		`<td><b>Region: </b></td><td>The Midlands</td>`,
		`<td><b>Leader: </b></td><td><a href="profile.cgi?id=`+strconv.Itoa(sc.ug)+`" class="neutral" title="">Ug</a></td>`,
		`<td><b>Population: </b></td><td>2</td>`,
		`<td><b>Founded: </b></td><td>2026-11-28</td>`,
		`<hr><b>Inhabitants: <a href="profile.cgi?id=1" class="neutral" title="">Ug</a> and <a href="profile.cgi?id=2" class="neutral" title="">Og</a></b>`,
		`<img style='width:300px' src='images/p_huts.jpg' alt="Artist's impression of Dunmoor"/>`,
		`<a class='buttonlink' href='game.cgi'>Return</a>`,
	)
	wantNone(t, body, `<form`, `csrf`, `Welcome, Great`, `you may support`, `<a href=""`)

	// The leader sees the forms that change the page, and a resident's.
	body = sc.fetch(path, sc.cookie)
	wantAll(t, body,
		`<b>Welcome, Great Leader.</b>`,
		`<textarea rows='5' cols='40' name='text' maxlength='5000'></textarea>`,
		`Edit name:`,
		`<input type='text' class='text' name='text' maxlength='32' style='width:300px' value='Dunmoor'/>`,
		`<input type='hidden' name='action' value='name' />`,
		`Update image <i>(Enter image URL):</i>`,
		`<i>Images must be hosted on external sites. Offensive content will be removed.</i>`,
		`<input type='hidden' name='action' value='motto' />`,
		`Edit Leader Title:`,
		`<input type='text' class='text' name='text' maxlength='32' style='width:300px' value='Leader'/>`,
		`<input type='hidden' name='action' value='website' />`,
		`New characters are unable to join Dunmoor. Open Dunmoor to new players?`,
		`Yes: <input type='radio' name='option' value='1'><br>`,
		`<input type='hidden' name='action' value='allow_new_users' />`,
		`As a resident of Dunmoor, you may support someone for leader.`,
		`<option value="`+strconv.Itoa(sc.ug)+`">Ug (1 supporters)</option>`,
		`<option value="`+strconv.Itoa(sc.og)+`">Og (0 supporters)</option>`,
		`<input type='hidden' name='action' value='vote' />`,
		`<input type='Submit' value='Pledge Support' />`,
		`class="ally" title="">Og</a>`,
	)
	if n, want := strings.Count(body, `name='csrf' value='`+csrfOf(t, sc.page())+`'`), 8; n != want {
		t.Errorf("%d forms carry the csrf value, want %d", n, want)
	}

	// The leader's edits.
	body = sc.send("/settlement.cgi", "id", id, "action", "motto", "text", `Onward & "up"`)
	wantAll(t, body, `<h3 class='header'><i>Onward &amp; &#34;up&#34;</i></h3>`, `value='Onward &amp; &#34;up&#34;'/>`)
	body = sc.send("/settlement.cgi", "id", id, "action", "title", "text", "Chief")
	wantAll(t, body, `<b>Welcome, Great Chief.</b>`, `<td><b>Chief: </b></td>`)
	body = sc.send("/settlement.cgi", "id", id, "action", "description", "text", "By the <river>.\r\nMind the wolves.")
	wantAll(t, body, "By the &lt;river&gt;.<br>Mind the wolves.", "maxlength='5000'>By the &lt;river&gt;.\nMind the wolves.</textarea>")
	body = sc.send("/settlement.cgi", "id", id, "action", "website", "text", "example.com/dunmoor")
	wantAll(t, body, `<a href="http://example.com/dunmoor">http://example.com/dunmoor</a>`, `value='example.com/dunmoor'/>`)
	body = sc.send("/settlement.cgi", "id", id, "action", "website", "text", "javascript:alert(1)")
	wantNone(t, body, `<a href="javascript`, `<a href="#`)
	body = sc.send("/settlement.cgi", "id", id, "action", "image", "text", "http://example.com/huts.png")
	wantAll(t, body, `<img style='width:300px' src='http://example.com/huts.png' alt="Artist's impression of Dunmoor"/>`)
	body = sc.send("/settlement.cgi", "id", id, "action", "allow_new_users", "option", "1")
	wantAll(t, body, `Dunmoor is open to new characters. Keep Dunmoor open?`)
	wantAll(t, sc.fetch("/index.cgi", nil), `Dunmoor`)
	body = sc.send("/settlement.cgi", "id", id, "action", "allow_new_users", "option", "0")
	wantAll(t, body, `New characters are unable to join Dunmoor.`)

	// A name another settlement has is refused, and the leader told.
	body = sc.send("/settlement.cgi", "id", id, "action", "name", "text", "farholm")
	wantAll(t, body, `There is already a settlement of that name.`, `<h1 class='header'>Dunmoor</h1>`)
	body = sc.send("/settlement.cgi", "id", id, "action", "name", "text", "Dun <Moor>")
	wantAll(t, body, `<title>Shintolin - Dun &lt;Moor&gt;</title>`, `<h1 class='header'>Dun &lt;Moor&gt;</h1>`)
	sc.send("/settlement.cgi", "id", id, "action", "name", "text", "Dunmoor")

	// A vote. Ug may support Og or themselves, and nobody from outside.
	body = sc.send("/settlement.cgi", "id", id, "action", "vote", "option", strconv.Itoa(sc.og))
	wantAll(t, body,
		`You pledge your support for Og as Chief of Dunmoor.`,
		`<option value="`+strconv.Itoa(sc.og)+`">Og (1 supporters)</option>`,
	)
	body = sc.send("/settlement.cgi", "id", id, "action", "vote", "option", strconv.Itoa(zed))
	wantAll(t, body, `You cannot support that person.`)

	// Og is a resident and not the leader: a vote, and no edits.
	og := sc.logIn("Og", "secret")
	body = sc.fetch(path, og)
	wantAll(t, body, `As a resident of Dunmoor, you may support someone for leader.`)
	wantNone(t, body, `Welcome, Great`, `name='action' value='motto'`)
	csrf := csrfOf(t, sc.fetch("/game.cgi", og))
	rec := sc.post("/settlement.cgi", url.Values{"id": {id}, "action": {"motto"}, "text": {"Og rules"}, "csrf": {csrf}}, og)
	if rec.Code != http.StatusOK {
		t.Fatalf("a resident's edit: status %d", rec.Code)
	}
	wantNone(t, rec.Body.String(), `Og rules`)

	// Zed is neither: no forms, and no vote.
	zc := sc.logIn("Zed", "secret")
	body = sc.fetch(path, zc)
	wantNone(t, body, `<form`, `Welcome, Great`, `you may support`)
	csrf = csrfOf(t, sc.fetch("/game.cgi", zc))
	rec = sc.post("/settlement.cgi", url.Values{"id": {id}, "action": {"vote"}, "option": {strconv.Itoa(zed)}, "csrf": {csrf}}, zc)
	if rec.Code != http.StatusOK {
		t.Fatalf("an outsider's vote: status %d", rec.Code)
	}
	wantNone(t, rec.Body.String(), `You pledge`)
	sc.update(func(tx *store.Tx) error {
		if acct, err := tx.AccountByID(zed); err != nil || acct.Vote != 0 {
			t.Errorf("an outsider's vote was stored: %+v, %v", acct, err)
		}
		return nil
	})

	// No session, and no CSRF value.
	form := url.Values{"id": {id}, "action": {"motto"}, "text": {"Hacked"}}
	wantRedirect(t, sc.post("/settlement.cgi", form, nil), "/index.cgi?msg="+msgBadPassword)
	if rec := sc.post("/settlement.cgi", form, sc.cookie); rec.Code != http.StatusForbidden {
		t.Errorf("no csrf: status %d", rec.Code)
	}

	// A settlement with no leader has none.
	sc.update(func(tx *store.Tx) error {
		st, err := tx.SettlementByID(town)
		if err != nil {
			return err
		}
		st.LeaderID = 0
		return tx.UpdateSettlement(st)
	})
	body = sc.fetch(path, sc.cookie)
	wantAll(t, body, `<td><b>Chief: </b></td><td>None</td>`)
	wantNone(t, body, `Welcome, Great`)

	for _, missing := range []string{"/settlement.cgi", "/settlement.cgi?id=99"} {
		rec := sc.get(missing, sc.cookie)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "No settlement found!") ||
			!strings.Contains(rec.Body.String(), "<title>Shintolin - None</title>") {
			t.Errorf("GET %s: status %d: %s", missing, rec.Code, rec.Body.String())
		}
	}
}

func TestRankingsPage(t *testing.T) {
	sc := newScene(t)
	sc.now = sc.now.Add(24 * time.Hour)
	sc.signUp("Zed", "secret")
	zed := sc.user("Zed").ID
	sc.update(func(tx *store.Tx) error {
		sc.found(tx, "Dunmoor", 20, 20, sc.ug, sc.og)
		if _, err := tx.ChangeAccountStat(sc.og, store.AccountFrags, 4); err != nil {
			return err
		}
		if _, err := tx.ChangeAccountStat(zed, store.AccountKills, 2); err != nil {
			return err
		}
		return tx.SetHP(sc.og, 0)
	})
	sc.now = sc.now.Add(24 * time.Hour)
	sc.update(func(tx *store.Tx) error {
		sc.found(tx, "Farholm", 60, 60, zed)
		return nil
	})
	sc.now = sc.now.Add(3 * time.Hour)
	sc.cookie = sc.logIn("Ug", "secret")

	link := func(id int, class, name string) string {
		return `<a href="profile.cgi?id=` + strconv.Itoa(id) + `" class="` + class + `" title="">` + name + `</a>`
	}
	row := func(rank int, cells ...string) string {
		return "<tr>\n<td>" + strconv.Itoa(rank) + "</td><td>" + strings.Join(cells, "</td><td>") + "</td>\n</tr>"
	}
	dazed := `<span class="small"> [dazed]</span>`

	// With no metric the page ranks by frags, which the Ruby meant it to.
	for _, path := range []string{"/rankings.cgi", "/rankings.cgi?metric=frags"} {
		body := sc.fetch(path, nil)
		wantAll(t, body,
			`<title>Shintolin - Rankings</title>`,
			`<form method='get' action='rankings.cgi'>`,
			`<option value='bigtowns'>Most Populous Settlements</option>`,
			`<i>Frags measure not just the number of foes killed, but the quality of one&#39;s opponents.`,
			`<tr><td><b>Rank</b></td><td><b>Name</b></td><td><b>Frags</b></td></tr>`,
			row(1, link(sc.og, "neutral", "Og")+dazed, "5"),
			row(2, link(sc.ug, "neutral", "Ug"), "1"),
			row(3, link(zed, "neutral", "Zed"), "1"),
		)
	}

	// The viewer's allies are marked.
	wantAll(t, sc.fetch("/rankings.cgi?metric=kills", sc.cookie),
		`<td><b>Kills</b></td></tr>`,
		row(1, link(zed, "neutral", "Zed"), "2"),
		row(2, link(sc.ug, "ally", "Ug"), "0"),
		row(3, link(sc.og, "ally", "Og")+dazed, "0"),
	)
	wantAll(t, sc.fetch("/rankings.cgi?metric=deaths", nil), `<td><b>Deaths</b></td></tr>`)
	wantAll(t, sc.fetch("/rankings.cgi?metric=revives", nil), `<td><b>Revives</b></td></tr>`)
	wantAll(t, sc.fetch("/rankings.cgi?metric=points", nil), `<td><b>Points</b></td></tr>`)

	body := sc.fetch("/rankings.cgi?metric=younguns", nil)
	wantAll(t, body,
		`<td><b>Joined</b></td></tr>`,
		row(1, link(zed, "neutral", "Zed"), "1 days ago"),
		row(2, link(sc.ug, "neutral", "Ug"), "2 days ago"),
	)
	wantNone(t, body, `Frags measure`)
	wantAll(t, sc.fetch("/rankings.cgi?metric=oldies", nil),
		row(1, link(sc.ug, "neutral", "Ug"), "2 days ago"),
		row(3, link(zed, "neutral", "Zed"), "1 days ago"),
	)
	// Those who are knocked out have not survived.
	body = sc.fetch("/rankings.cgi?metric=survival", nil)
	wantAll(t, body,
		`<td><b>Last Revived</b></td></tr>`,
		row(1, link(sc.ug, "neutral", "Ug"), "2 days ago"),
		row(2, link(zed, "neutral", "Zed"), "1 days ago"),
	)
	wantNone(t, body, `>Og<`)

	town := func(name, class string) string {
		return `class="` + class + `" title="A village located in The Midlands." >` + name + `</a></td><td><i>The Midlands</i>`
	}
	body = sc.fetch("/rankings.cgi?metric=bigtowns", sc.cookie)
	wantAll(t, body,
		`<tr><td><b>Rank</b></td><td><b>Name</b></td><td><b>Region</b></td><td><b>Population</b></td></tr>`,
		town("Dunmoor", "ally")+"</td><td>2</td>",
		town("Farholm", "neutral")+"</td><td>1</td>",
	)
	if strings.Index(body, "Dunmoor") > strings.Index(body, "Farholm") {
		t.Error("the smaller settlement is ranked first")
	}
	body = sc.fetch("/rankings.cgi?metric=newtowns", nil)
	wantAll(t, body,
		`<td><b>Founded</b></td></tr>`,
		town("Farholm", "neutral")+"</td><td>3 hours ago</td>",
		town("Dunmoor", "neutral")+"</td><td>1 days ago</td>",
	)
	if strings.Index(body, "Farholm") > strings.Index(body, "Dunmoor") {
		t.Error("the older settlement is ranked first among the new")
	}
	body = sc.fetch("/rankings.cgi?metric=oldtowns", nil)
	if strings.Index(body, "Dunmoor") > strings.Index(body, "Farholm") {
		t.Error("the newer settlement is ranked first among the old")
	}

	// The line of dashes, and anything else unknown, shows an empty table.
	for _, path := range []string{"/rankings.cgi?metric=", "/rankings.cgi?metric=password"} {
		body := sc.fetch(path, nil)
		wantAll(t, body, "<table>\n</table>")
		wantNone(t, body, `<td>`, `Frags measure`)
	}
}

func TestWorldPage(t *testing.T) {
	sc := newScene(t)
	sc.update(func(tx *store.Tx) error {
		// The middle block is the tiles from -5 to 4: two of forest and
		// one of grass make it forest.
		sc.setTile(tx, -5, -5, "forest", "", 0)
		sc.setTile(tx, 4, 4, "forest", "", 0)
		sc.setTile(tx, 0, 0, "grassland", "", 0)
		// The next block east starts at 5, and has a settlement.
		sc.found(tx, "Dunmoor", 5, 0, sc.ug)
		// The block south of the middle has two, and names neither.
		sc.found(tx, "Farholm", 0, 5)
		sc.found(tx, "Nearholm", 0, 14)
		// Beyond the edge of the world.
		sc.setTile(tx, 55, 0, "forest", "", 0)
		sc.setTile(tx, -56, 0, "forest", "", 0)
		return nil
	})
	// Nobody is logged in on this page, cookie or no.
	body := sc.fetch("/world.cgi", sc.cookie)
	if n := strings.Count(body, `<td class="map"`); n != 121 {
		t.Errorf("the world has %d squares, want 121", n)
	}
	if n := strings.Count(body, "<tr>"); n != 11 {
		t.Errorf("the world has %d rows, want 11", n)
	}
	forest := sc.d.Terrains.Key("forest").Image.Default
	wantAll(t, body,
		`<title>Shintolin - World</title>`,
		`<a class="buttonlink" href="game.cgi">Return</a>`,
		`<td class="map" style="background-image:url('images/`+forest+`')"><div class="small">The Midlands</div></td>`,
		`<td class="map" style="background-image:url('images/p_grass.jpg')"><div class="small"><a href="settlement.cgi?id=1" class="neutral" title="A village located in The Midlands." >Dunmoor</a></div></td>`,
		`<td class="map" style="background-image:url('images/p_wilderness.jpg')"><div class="small">The Wilderness</div></td>`,
	)
	wantNone(t, body, `Farholm`, `Nearholm`, `class="ally"`)
	if n := strings.Count(body, `images/`+forest); n != 1 {
		t.Errorf("%d squares are forest, want 1", n)
	}
	// The middle square is the 61st, with the settlement after it.
	squares := strings.Split(body, `<td class="map"`)
	if !strings.Contains(squares[61], forest) || !strings.Contains(squares[62], "Dunmoor") {
		t.Errorf("the middle of the world is\n%s\n%s", squares[61], squares[62])
	}
}

func TestEditMapPage(t *testing.T) {
	sc := newScene(t)
	// Only an administrator gets in.
	for _, path := range []string{"/edit-map.cgi", "/terrain.cgi"} {
		if rec := sc.get(path, sc.cookie); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s as a player: status %d", path, rec.Code)
		}
	}
	forest, grass := strconv.Itoa(sc.d.Terrains.Key("forest").ID), strconv.Itoa(sc.d.Terrains.Key("grassland").ID)
	midlands := strconv.Itoa(sc.d.Regions.Key("Midlands").ID)
	rec := sc.post("/edit-map.cgi", url.Values{"action": {"edit"}, "option": {midlands}, "0,0": {forest},
		"csrf": {csrfOf(t, sc.page())}}, sc.cookie)
	if rec.Code != http.StatusForbidden {
		t.Errorf("an edit by a player: status %d", rec.Code)
	}
	tile := func(x, y int) store.Tile {
		t.Helper()
		var got store.Tile
		sc.update(func(tx *store.Tx) (err error) {
			got, err = tx.Tile(x, y)
			return err
		})
		return got
	}
	if tile(0, 0).Exists {
		t.Fatal("a player edited the map")
	}

	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 1, 0, "grassland", "hut", 30)
		return tx.SetAdmin(sc.ug, true)
	})
	body := sc.fetch("/edit-map.cgi", sc.cookie)
	if n := strings.Count(body, `<td class="map"`); n != 19*19 {
		t.Errorf("the map has %d tiles, want %d", n, 19*19)
	}
	wantAll(t, body,
		`<title>Shintolin - Edit Map</title>`,
		`<input type="submit" value="West" />`,
		`<input type="hidden" name="action" value="west" />`,
		`<input type="submit" value="East" />`,
		`<input type="hidden" name="size" value="19" />`,
		`<option value="`+midlands+`">The Midlands</option>`,
		`<i>(Edited tiles will join this region)</i>`,
		`<td class="map" style="background-image:url('images/p_wilderness.jpg')"><div class="small">The Wilderness</div><input type="text" class="text" name="-9,-9" maxlength="3" style="width:3em" value="3" /><br>`,
		`<td class="map" style="background-image:url('images/p_grass.jpg')"><div class="small">The Midlands</div><input type="text" class="text" name="1,0" maxlength="3" style="width:3em" value="`+grass+`" /><br><span class="mapdata" style="color:#990000">Hut</span><br>`,
		`name="9,9"`,
	)
	wantNone(t, body, `class="movebutton"`, `person`, `name="10,`)

	// The buttons shift the map by all but one row of it.
	body = sc.send("/edit-map.cgi", "action", "east", "x", "0", "y", "0", "size", "19")
	wantAll(t, body, `<input type="hidden" name="x" value="18" />`, `<input type="hidden" name="y" value="0" />`, `name="9,-9"`, `name="27,9"`)
	body = sc.send("/edit-map.cgi", "action", "north", "x", "18", "y", "0", "size", "5")
	wantAll(t, body, `<input type="hidden" name="y" value="-4" />`, `<input type="hidden" name="size" value="5" />`, `name="16,-6"`, `name="20,-2"`)
	if n := strings.Count(body, `<td class="map"`); n != 25 {
		t.Errorf("a map of size 5 has %d tiles, want 25", n)
	}
	wantAll(t, sc.send("/edit-map.cgi", "action", "west", "x", "18", "y", "0"), `name="x" value="0" />`)
	wantAll(t, sc.send("/edit-map.cgi", "action", "south", "x", "0", "y", "0"), `name="y" value="18" />`)
	// A size too big is cut down, and the place may come from a link.
	body = sc.fetch("/edit-map.cgi?x=100&y=-100&size=999", sc.cookie)
	wantAll(t, body, `name="size" value="41" />`, `name="80,-120"`, `name="120,-80"`)

	// An edit: a new tile, a changed one, one left alone, and some junk.
	body = sc.send("/edit-map.cgi", "action", "edit", "option", midlands, "x", "0", "y", "0", "size", "3",
		"0,0", forest, "1,0", forest, "-1,-1", "3", "0,1", "9999", "1,1", "tree", "x,y", forest, "1,1,1", forest)
	wantAll(t, body,
		`<option value="`+midlands+`" selected="yes">The Midlands</option>`,
		`name="0,0" maxlength="3" style="width:3em" value="`+forest+`" />`,
		`name="1,0" maxlength="3" style="width:3em" value="`+forest+`" /><br><span class="mapdata" style="color:#990000">Hut</span>`,
	)
	want := store.Tile{X: 0, Y: 0, RegionID: sc.d.Regions.Key("Midlands").ID, HP: 3, Terrain: sc.d.Terrains.Key("forest").ID, Exists: true}
	if got := tile(0, 0); got != want {
		t.Errorf("new tile = %+v\nwant       %+v", got, want)
	}
	if got := tile(1, 0); got.Terrain != want.Terrain || got.BuildingID == 0 || got.BuildingHP != 30 {
		t.Errorf("changed tile = %+v", got)
	}
	for _, at := range [][2]int{{-1, -1}, {0, 1}, {1, 1}} {
		if got := tile(at[0], at[1]); got.Exists {
			t.Errorf("tile %v was made: %+v", at, got)
		}
	}
	// With no region the data knows, nothing is stored.
	sc.send("/edit-map.cgi", "action", "edit", "option", "9999", "0,0", grass, "2,2", grass)
	if tile(0, 0).Terrain != want.Terrain || tile(2, 2).Exists {
		t.Error("an edit with an unknown region was stored")
	}
	// Nor without the CSRF value.
	rec = sc.post("/edit-map.cgi", url.Values{"action": {"edit"}, "option": {midlands}, "2,2": {grass}}, sc.cookie)
	if rec.Code != http.StatusForbidden || tile(2, 2).Exists {
		t.Errorf("no csrf: status %d", rec.Code)
	}

	body = sc.fetch("/terrain.cgi", sc.cookie)
	wantAll(t, body, "grassland: 1<br>\nforest: 2<br>\nwilderness: 3<br>\n")
	if n := strings.Count(body, "<br>"); n != sc.d.Terrains.Len() {
		t.Errorf("%d terrains listed, want %d", n, sc.d.Terrains.Len())
	}
}

func TestMarkovPage(t *testing.T) {
	sc := newScene(t)
	og := strconv.Itoa(sc.og)
	// A player who has said nothing gives an empty page.
	body := sc.fetch("/markov.cgi?id="+og, sc.cookie)
	wantAll(t, body, `<title>Shintolin - Markov</title>`)
	wantNone(t, body, `<p>`)

	sc.update(func(tx *store.Tx) error {
		for _, m := range []struct {
			typ, text string
			speaker   int
		}{
			{store.MsgChat, "fire &amp; &lt;meat&gt;", sc.og},
			{store.MsgChat, "meat good", sc.og},
			{store.MsgTalk, "secret", sc.og},
			{store.MsgChat, "wolves", sc.ug},
		} {
			if _, err := tx.InsertMessage(store.Message{Type: m.typ, Text: m.text, SpeakerID: m.speaker, Time: sc.now}); err != nil {
				return err
			}
		}
		return nil
	})
	body = sc.fetch("/markov.cgi?id="+og, sc.cookie)
	if n := strings.Count(body, "<p>"); n != 5 {
		t.Fatalf("%d paragraphs, want 5:\n%s", n, body)
	}
	// Only what Og said in chat, escaped once.
	wantNone(t, body, `secret`, `wolves`, `&amp;amp;`, `<meat>`)
	for _, paragraph := range strings.Split(body, "<p>")[1:] {
		text, _, _ := strings.Cut(paragraph, "</p>")
		words := strings.Fields(text)
		if len(words) != 50 {
			t.Errorf("a paragraph of %d words, want 50: %q", len(words), text)
		}
		for _, word := range words {
			switch word {
			case "fire", "&amp;", "&lt;meat&gt;", "meat", "good":
			default:
				t.Errorf("%q is not a word Og said", word)
			}
		}
	}
}

func TestPHPRedirect(t *testing.T) {
	s := newSite(t, Config{})
	for _, path := range []string{"/game.php", "/index.php", "/old/map.php?x=1"} {
		rec := s.get(path, nil)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/" {
			t.Errorf("GET %s: status %d to %q, want 301 to /", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	if rec := s.post("/game.php", url.Values{}, nil); rec.Code == http.StatusMovedPermanently {
		t.Error("a POST to a .php page was redirected")
	}
	if rec := s.get("/healthz", nil); rec.Code != http.StatusOK {
		t.Errorf("GET /healthz: status %d", rec.Code)
	}
}

func TestCrossOriginProtection(t *testing.T) {
	sc := newScene(t)
	csrf := csrfOf(t, sc.page())
	say := func(header http.Header) int {
		t.Helper()
		form := url.Values{"action": {"say"}, "text": {"ug"}, "csrf": {csrf}}
		return sc.do(request{method: http.MethodPost, path: "/game.cgi", form: form, cookie: sc.cookie, header: header}).Code
	}
	for name, tc := range map[string]struct {
		header http.Header
		want   int
	}{
		"no headers":         {nil, http.StatusOK},
		"same origin":        {http.Header{"Sec-Fetch-Site": {"same-origin"}}, http.StatusOK},
		"typed or bookmark":  {http.Header{"Sec-Fetch-Site": {"none"}}, http.StatusOK},
		"cross site":         {http.Header{"Sec-Fetch-Site": {"cross-site"}}, http.StatusForbidden},
		"same site":          {http.Header{"Sec-Fetch-Site": {"same-site"}}, http.StatusForbidden},
		"origin matches":     {http.Header{"Origin": {"http://example.com"}}, http.StatusOK},
		"origin differs":     {http.Header{"Origin": {"https://evil.example"}}, http.StatusForbidden},
		"fetch site decides": {http.Header{"Sec-Fetch-Site": {"cross-site"}, "Origin": {"http://example.com"}}, http.StatusForbidden},
	} {
		if got := say(tc.header); got != tc.want {
			t.Errorf("%s: status %d, want %d", name, got, tc.want)
		}
	}
	// A valid session and token do not get a cross-site POST through, on
	// any page, logged in or not.
	cross := http.Header{"Sec-Fetch-Site": {"cross-site"}}
	for _, path := range []string{"/signup.cgi", "/chat.cgi", "/skills.cgi", "/profile.cgi", "/settlement.cgi", "/edit-map.cgi"} {
		rec := sc.do(request{method: http.MethodPost, path: path, form: url.Values{"csrf": {csrf}}, cookie: sc.cookie, header: cross})
		if rec.Code != http.StatusForbidden {
			t.Errorf("cross-site POST %s: status %d, want 403", path, rec.Code)
		}
	}
	// Reading is never refused.
	if rec := sc.do(request{method: http.MethodGet, path: "/rankings.cgi", header: cross}); rec.Code != http.StatusOK {
		t.Errorf("cross-site GET /rankings.cgi: status %d", rec.Code)
	}
}
