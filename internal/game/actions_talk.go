// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"html"
	"strings"

	"github.com/playbymail/shintolin/internal/store"
)

// The actions made of words: say, chat and write.
//
// The body of a stored message is HTML, shown as it is, so each of these
// escapes what the player typed before storing it. PORTING.md section 5.4.

// MaxTextLength is the most characters a player may say, chat or write at
// once. The forms ask the browser to enforce it; clipText does so for a
// browser that will not.
//
// Ruby: the 200 of html_text_box. Nothing on the server checked it.
const MaxTextLength = 200

// clipText cuts what a player typed to MaxTextLength characters.
func clipText(s string) string {
	if r := []rune(s); len(r) > MaxTextLength {
		return string(r[:MaxTextLength])
	}
	return s
}

// volumes maps the option of the Say form, in lower case, to the type of
// message it makes and the verb that reports it.
var volumes = map[string]struct{ msgType, verb string }{
	"talk":    {store.MsgTalk, "say"},
	"whisper": {store.MsgWhisper, "whisper"},
	"shout":   {store.MsgShout, "shout"},
}

// neighbours are the offsets of the eight tiles around one.
var neighbours = [...][2]int{{-1, -1}, {0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}}

// Say has a player speak to everyone on their tile and floor, or to one of
// them, for a fifth of an AP. A shout costs 2 AP more and is heard, without
// its speaker's name, on the eight tiles around. Text that starts with
// "/me" is an emote: every "/me" in it is the speaker and every "/you" the
// target. Saying nothing does nothing.
//
// Ruby: say. Differences:
//
//   - The volume became the type of the stored message whatever it was, so
//     a forged form could post a "game" or a "persistent" message, which
//     are shown without a speaker. A volume that is not Talk, Whisper or
//     Shout is Talk.
//   - Only a player can be spoken to. An animal or a building as the target
//     stored its id as though it were a player's.
//   - The Ruby stored and showed an empty message.
func (t *Turn) Say(u *store.User, text, volume string, target Target) (string, error) {
	text = html.EscapeString(clipText(text))
	if strings.TrimSpace(text) == "" {
		return "", nil
	}
	vol, ok := volumes[strings.ToLower(volume)]
	if !ok {
		vol = volumes["talk"]
	}
	emote := strings.HasPrefix(text, "/me")
	if emote {
		text = strings.ReplaceAll(text, "/me", "$ACTOR")
		text = strings.ReplaceAll(text, "/you", "$TARGET")
		vol.msgType = store.MsgSlashMe
	}

	targetID, targetName := 0, ""
	if target.Kind == TargetUser && target.ID != 0 {
		other, err := t.Tx.UserByID(target.ID)
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			return "", err
		default:
			targetID, targetName = other.ID, html.EscapeString(other.Name)
			if other.X != u.X || other.Y != u.Y || other.Z != u.Z {
				return targetName + " is not in the vicinity.", nil
			}
		}
	}

	if err := t.spendAP(u.ID, 0.2); err != nil {
		return "", err
	}
	if _, err := t.Tx.PutMessage(vol.msgType, text, u.ID, targetID, t.Now); err != nil {
		return "", err
	}
	if vol.msgType == store.MsgShout {
		if err := t.spendAP(u.ID, 2); err != nil {
			return "", err
		}
		for _, d := range neighbours {
			_, err := t.Tx.InsertMessage(store.Message{
				Type: store.MsgDistant, Text: text, SpeakerID: u.ID,
				X: u.X + d[0], Y: u.Y + d[1], Z: u.Z, Time: t.Now,
			})
			if err != nil {
				return "", err
			}
		}
	}

	if emote {
		return t.InsertNames(text, u.ID, targetID, "0", true)
	}
	outcome := "You " + vol.verb + ` <i>"` + text + `"</i>`
	if targetID != 0 {
		return outcome + " to " + targetName + ".", nil
	}
	return outcome + ".", nil
}

// Chat has a player speak on the chat page, which everyone in the game can
// read. It costs nothing, and a player with no AP may do it. Saying nothing
// does nothing.
//
// Ruby: chat. That stored and showed an empty message.
func (t *Turn) Chat(u *store.User, text string) (string, error) {
	text = html.EscapeString(clipText(text))
	if strings.TrimSpace(text) == "" {
		return "", nil
	}
	if _, err := t.Tx.PutMessage(store.MsgChat, text, u.ID, 0, t.Now); err != nil {
		return "", err
	}
	return `You shout <i>"` + text + `"</i> really loudly.`, nil
}

// Write has a player carve words on the building of their tile, on the
// floor where they stand, for 3 AP. It takes a hand axe or a set of stone
// carpentry tools. What was written there before is replaced.
//
// Ruby: write. Quirks kept: writing nothing costs its AP and wipes the
// words that were there, and a totem pole takes the writing and the AP
// though it only ever shows its settlement. The writing is stored as typed
// and escaped when it is shown; the message about it is escaped here.
func (t *Turn) Write(u *store.User, text string) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	b := t.Building(tile)
	if b == nil {
		return "There is no building to write on in the vicinity.", nil
	}
	if b.Unwritable {
		return "You cannot write on " + AAn(b.Name) + ".", nil
	}
	hasTool := false
	for _, key := range [...]string{"hand_axe", "stone_carpentry"} {
		n, err := t.Tx.InventoryAmount(u.ID, t.Data.Items.Key(key).ID)
		if err != nil {
			return "", err
		}
		hasTool = hasTool || n > 0
	}
	if !hasTool {
		return " You need a hand axe or a set of stone carpentry tools to write on the building.", nil
	}

	text = clipText(text)
	if err := t.spendAP(u.ID, 3); err != nil {
		return "", err
	}
	if err := t.Tx.SetWriting(u.X, u.Y, u.Z, text); err != nil {
		return "", err
	}
	quoted := `"` + html.EscapeString(text) + `"`
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR wrote "+quoted+" on "+AAn(b.Name), u.ID, 0, t.Now); err != nil {
		return "", err
	}
	return "You write " + quoted + " on the " + b.Name + ".", nil
}
