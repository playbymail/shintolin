// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/store"
)

func TestChatPage(t *testing.T) {
	sc := newScene(t)

	// Nobody gets in without a session.
	wantRedirect(t, sc.get("/chat.cgi", nil), "/index.cgi?msg="+msgBadPassword)
	wantRedirect(t, sc.post("/chat.cgi", url.Values{"action": {"chat"}, "text": {"hi"}}, nil), "/index.cgi?msg="+msgBadPassword)

	rec := sc.get("/chat.cgi", sc.cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /chat.cgi: status %d", rec.Code)
	}
	body := rec.Body.String()
	csrf := csrfOf(t, body)
	wantAll(t, body,
		`<title>Chat</title>`,
		`<a class="buttonlink" href="game.cgi">Return</a>`,
		`<form action="chat.cgi" method="post" >`,
		`<input type="hidden" name="action" value="chat" />`,
		`maxlength="200"`,
	)

	// A message needs the CSRF value.
	if rec := sc.post("/chat.cgi", url.Values{"action": {"chat"}, "text": {"hi"}}, sc.cookie); rec.Code != http.StatusForbidden {
		t.Errorf("no csrf: status %d", rec.Code)
	}
	say := func(text string) {
		t.Helper()
		form := url.Values{"action": {"chat"}, "text": {text}, "csrf": {csrf}}
		wantRedirect(t, sc.post("/chat.cgi", form, sc.cookie), "/chat.cgi")
	}
	last := sc.user("Ug").LastAction
	say("first <b>post</b>")
	sc.now = sc.now.Add(5 * time.Minute)
	say("second")
	say("  ")

	body = sc.get("/chat.cgi", sc.cookie).Body.String()
	wantAll(t, body,
		`<div><a href="profile.cgi?id=1" class="ally" title="">Ug</a>: second<span class="time"> 0 seconds ago.</span></div>`,
		`: first &lt;b&gt;post&lt;/b&gt;<span class="time"> 5 minutes ago.</span></div>`,
	)
	if strings.Count(body, `<span class="time">`) != 2 {
		t.Errorf("the page does not show two messages:\n%s", body)
	}
	if strings.Index(body, "second") > strings.Index(body, "first") {
		t.Error("the newest message is not first")
	}
	// Chatting here is free and is not an action.
	if u := sc.user("Ug"); u.APTenths != 1000 || !u.LastAction.Equal(last) {
		t.Errorf("after chatting: ap %d, last action %v", u.APTenths, u.LastAction)
	}

	// Chat does not show on the game screen, whose own messages it never
	// was part of.
	wantNone(t, sc.page(), "second")
}

// Chat from the game screen, which the action map still allows, is an
// action like any other, and one a player with no AP may take.
func TestChatFromTheGameScreen(t *testing.T) {
	sc := newScene(t)
	sc.update(func(tx *store.Tx) error {
		_, err := tx.ChangeAP(sc.ug, -1000)
		return err
	})
	wantAll(t, sc.act("chat", "text", "so tired"), `<b>You shout <i>"so tired"</i> really loudly.</b>`)
	wantAll(t, sc.get("/chat.cgi", sc.cookie).Body.String(), `: so tired<span class="time">`)
}

func TestSayAndWriteForms(t *testing.T) {
	sc := newScene(t)
	sc.update(func(tx *store.Tx) error {
		sc.setTile(tx, 5, 9, "grassland", "hut", 30)
		_, err := tx.ChangeInventory(sc.ug, sc.d.Items.Key("hand_axe").ID, 1)
		return err
	})
	body := sc.act("say", "text", "hello <Og>", "option", "Whisper", "target", "2:user")
	wantAll(t, body,
		`<b>You whisper <i>"hello &lt;Og&gt;"</i> to Og.</b>`,
		`<div class='whisper'><b>You</b> whispered <i>"hello &lt;Og&gt;"</i> to <a href="profile.cgi?id=2"`,
	)
	if u := sc.user("Ug"); u.APTenths != 998 {
		t.Errorf("ap = %d after a whisper", u.APTenths)
	}

	body = sc.act("say", "text", "/me <waves>", "option", "Talk", "target", "0:user")
	wantAll(t, body, `<b><b>You</b> &lt;waves&gt;</b>`, `<div class='slash_me'><b>You</b> &lt;waves&gt;<span`)

	body = sc.act("write", "text", "Ug's <hut>")
	wantAll(t, body,
		`<b>You write "Ug&#39;s &lt;hut&gt;" on the hut.</b>`,
		`Written on the hut are the words <i>"Ug&#39;s &lt;hut&gt;"</i>`,
		`<div class='persistent'><b>You</b> wrote "Ug&#39;s &lt;hut&gt;" on a hut<span`,
	)
	wantNone(t, body, "<hut>", "<waves>", "<Og>")
}
