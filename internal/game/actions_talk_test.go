// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"strings"
	"testing"

	"github.com/playbymail/shintolin/internal/store"
)

// heardAt returns the messages someone standing at (x, y, z) would see.
func (w *world) heardAt(x, y, z, userID int) []store.Message {
	w.t.Helper()
	ms, err := w.Tx.MessagesFor(x, y, z, userID, now)
	w.must(err)
	return ms
}

func TestSay(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("O<g", 5, 9, 0)
		w.Viewer = ug
		toOg := Target{Kind: TargetUser, ID: og.ID}

		if got := s(w.Say(ug, "hello <b>there</b>", "Talk", Target{})); got != `You say <i>"hello &lt;b&gt;there&lt;/b&gt;"</i>.` {
			t.Errorf("talk: %q", got)
		}
		if got := s(w.Say(ug, "psst", "Whisper", toOg)); got != `You whisper <i>"psst"</i> to O&lt;g.` {
			t.Errorf("whisper: %q", got)
		}
		ug = w.reload(ug.ID)
		if ug.APTenths != 996 {
			t.Errorf("ap = %d after two remarks", ug.APTenths)
		}
		ms := w.heardAt(5, 9, 0, og.ID)
		if len(ms) != 2 ||
			ms[0].Type != store.MsgTalk || ms[0].Text != "hello &lt;b&gt;there&lt;/b&gt;" || ms[0].SpeakerID != ug.ID || ms[0].TargetID != 0 ||
			ms[1].Type != store.MsgWhisper || ms[1].Text != "psst" || ms[1].TargetID != og.ID {
			t.Errorf("messages: %+v", ms)
		}

		// Nothing said, nothing done.
		for _, text := range []string{"", "   "} {
			if got := s(w.Say(ug, text, "Talk", Target{})); got != "" {
				t.Errorf("saying %q: %q", text, got)
			}
		}
		// A volume the form does not offer is Talk: nobody gets to post a
		// message of another type.
		for _, volume := range []string{"game", "persistent", "chat", "distant", "slash_me", ""} {
			if got := s(w.Say(ug, "x", volume, Target{})); got != `You say <i>"x"</i>.` {
				t.Errorf("volume %q: %q", volume, got)
			}
		}
		for _, m := range w.heardAt(5, 9, 0, og.ID)[2:] {
			if m.Type != store.MsgTalk {
				t.Errorf("a forged volume stored a %q message", m.Type)
			}
		}

		// Only a player who is there can be spoken to.
		for _, target := range []Target{{Kind: TargetUser, ID: 99}, {Kind: TargetAnimal, ID: og.ID}, {Kind: TargetBuilding, X: 5, Y: 9}} {
			if got := s(w.Say(ug, "x", "talk", target)); got != `You say <i>"x"</i>.` {
				t.Errorf("to %+v: %q", target, got)
			}
		}
		w.must(w.Tx.SetPosition(og.ID, 5, 9, 1))
		before := w.reload(ug.ID).APTenths
		if got := s(w.Say(ug, "x", "talk", toOg)); got != "O&lt;g is not in the vicinity." {
			t.Errorf("to someone indoors: %q", got)
		}
		if after := w.reload(ug.ID).APTenths; after != before {
			t.Errorf("speaking to nobody cost %d", before-after)
		}

		// Too long a speech is cut.
		long := strings.Repeat("é", MaxTextLength+50)
		if got := s(w.Say(ug, long, "talk", Target{})); got != `You say <i>"`+strings.Repeat("é", MaxTextLength)+`"</i>.` {
			t.Errorf("a long speech: %d bytes", len(got))
		}
	})
}

func TestShout(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 1))
		ug = w.reload(ug.ID)
		if got := s(w.Say(ug, "oi", "Shout", Target{})); got != `You shout <i>"oi"</i>.` {
			t.Errorf("shout: %q", got)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 978 {
			t.Errorf("ap = %d after a shout", ug.APTenths)
		}
		// Heard on the tile on every floor, and on the eight around on
		// the same floor.
		if ms := w.heardAt(5, 9, 0, 0); len(ms) != 1 || ms[0].Type != store.MsgShout {
			t.Errorf("downstairs: %+v", ms)
		}
		distant := 0
		for x := 3; x <= 7; x++ {
			for y := 7; y <= 11; y++ {
				if x == 5 && y == 9 {
					continue
				}
				ms := w.heardAt(x, y, 1, 0)
				near := x >= 4 && x <= 6 && y >= 8 && y <= 10
				switch {
				case near && (len(ms) != 1 || ms[0].Type != store.MsgDistant || ms[0].Text != "oi"):
					t.Errorf("at (%d, %d): %+v", x, y, ms)
				case !near && len(ms) != 0:
					t.Errorf("heard as far as (%d, %d): %+v", x, y, ms)
				}
				distant += len(ms)
			}
		}
		if distant != 8 {
			t.Errorf("%d distant shouts, want 8", distant)
		}
	})
}

func TestEmote(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		og := w.user("Og", 5, 9, 0)
		w.Viewer = ug
		ogLink := s(w.UserLink(og, false, false))

		got := s(w.Say(ug, "/me waves at /you. /me <grins>", "Shout", Target{Kind: TargetUser, ID: og.ID}))
		if want := "<b>You</b> waves at " + ogLink + ". <b>You</b> &lt;grins&gt;"; got != want {
			t.Errorf("emote:\n got %q\nwant %q", got, want)
		}
		ms := w.heardAt(5, 9, 0, og.ID)
		if len(ms) != 1 || ms[0].Type != store.MsgSlashMe || ms[0].Text != "$ACTOR waves at $TARGET. $ACTOR &lt;grins&gt;" || ms[0].TargetID != og.ID {
			t.Errorf("messages: %+v", ms)
		}
		// An emote is never a shout.
		if ug = w.reload(ug.ID); ug.APTenths != 998 {
			t.Errorf("ap = %d after an emote", ug.APTenths)
		}
		// With nobody to aim at, "/you" is nobody, as it always was.
		if got := s(w.Say(ug, "/me pokes /you", "Talk", Target{})); got != "<b>You</b> pokes 0" {
			t.Errorf("emote at nobody: %q", got)
		}
		// Only at the start.
		if got := s(w.Say(ug, "so /me says", "Talk", Target{})); got != `You say <i>"so /me says"</i>.` {
			t.Errorf("/me in the middle: %q", got)
		}
	})
}

func TestChat(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		if got := s(w.Chat(ug, "hi <all>")); got != `You shout <i>"hi &lt;all&gt;"</i> really loudly.` {
			t.Errorf("chat: %q", got)
		}
		if got := s(w.Chat(ug, " ")); got != "" {
			t.Errorf("chatting nothing: %q", got)
		}
		s(w.Chat(ug, strings.Repeat("x", 500)))
		chats, err := w.Tx.ChatMessages(10)
		w.must(err)
		if len(chats) != 2 || chats[1].Text != "hi &lt;all&gt;" || chats[1].SpeakerID != ug.ID || len(chats[0].Text) != MaxTextLength {
			t.Errorf("chats: %+v", chats)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 {
			t.Errorf("chat cost ap: %d", ug.APTenths)
		}

		// The one thing a player with no AP can do.
		_, err = w.Tx.ChangeAP(ug.ID, -1000)
		w.must(err)
		ug = w.reload(ug.ID)
		w.Viewer = ug
		if got := s(w.Act(ug, "chat", Input{Text: "tired"})); got != `You shout <i>"tired"</i> really loudly.` {
			t.Errorf("chat with no ap: %q", got)
		}
		if got := s(w.Act(ug, "say", Input{Text: "tired"})); got != "" {
			t.Errorf("say with no ap: %q", got)
		}
	})
}

func TestWrite(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		w.tile(5, 9, "grassland", "", 0)
		ug := w.user("Ug", 5, 9, 0)
		w.Viewer = ug

		if got := s(w.Write(ug, "x")); got != "There is no building to write on in the vicinity." {
			t.Errorf("no building: %q", got)
		}
		unwritable := ""
		for b := range w.Data.Buildings.All() {
			if b.Unwritable {
				unwritable = b.Key
				w.tile(5, 9, "grassland", b.Key, 1)
				if got := s(w.Write(ug, "x")); got != "You cannot write on "+AAn(b.Name)+"." {
					t.Errorf("on %s: %q", b.Key, got)
				}
				break
			}
		}
		if unwritable == "" {
			t.Error("the data has no unwritable building")
		}

		tile := w.tile(5, 9, "grassland", "hut", 30)
		if got := s(w.Write(ug, "x")); got != " You need a hand axe or a set of stone carpentry tools to write on the building." {
			t.Errorf("no tool: %q", got)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 1000 {
			t.Errorf("failing to write cost ap: %d", ug.APTenths)
		}

		w.carry(ug, "hand_axe", 1)
		if got := s(w.Write(ug, `Ug's <hut> "keep out"`)); got != `You write "Ug&#39;s &lt;hut&gt; &#34;keep out&#34;" on the hut.` {
			t.Errorf("write: %q", got)
		}
		if ug = w.reload(ug.ID); ug.APTenths != 970 {
			t.Errorf("ap = %d after writing", ug.APTenths)
		}
		// Stored as typed, shown escaped.
		if got := s(w.Tx.Writing(5, 9, 0)); got != `Ug's <hut> "keep out"` {
			t.Errorf("stored: %q", got)
		}
		if got := s(w.DescribeBuilding(tile, 0)); !strings.Contains(got, `Written on the hut are the words <i>"Ug&#39;s &lt;hut&gt; &#34;keep out&#34;"</i>`) {
			t.Errorf("described: %q", got)
		}
		ms := w.heardAt(5, 9, 0, 0)
		if len(ms) != 1 || ms[0].Type != store.MsgPersistent || ms[0].Text != `$ACTOR wrote "Ug&#39;s &lt;hut&gt; &#34;keep out&#34;" on a hut` {
			t.Errorf("messages: %+v", ms)
		}

		// Inside is another wall, and stone carpentry tools do as well.
		w.carry(ug, "hand_axe", -1)
		w.carry(ug, "stone_carpentry", 1)
		w.must(w.Tx.SetPosition(ug.ID, 5, 9, 1))
		ug = w.reload(ug.ID)
		if got := s(w.Write(ug, "home")); got != `You write "home" on the hut.` {
			t.Errorf("write inside: %q", got)
		}
		if got := s(w.Tx.Writing(5, 9, 1)); got != "home" {
			t.Errorf("inside: %q", got)
		}
		// Writing again replaces; writing nothing wipes.
		if got := s(w.Write(ug, "")); got != `You write "" on the hut.` {
			t.Errorf("write nothing: %q", got)
		}
		if got := s(w.Tx.Writing(5, 9, 1)); got != "" {
			t.Errorf("after wiping: %q", got)
		}
		if got := s(w.Tx.Writing(5, 9, 0)); got == "" {
			t.Error("wiping the inside wiped the outside")
		}
	})
}
