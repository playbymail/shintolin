// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"time"

	"zombiezen.com/go/sqlite"
)

// The message types. The first group is what players say; the second is
// what the game reports.
const (
	MsgWhisper = "whisper"
	MsgTalk    = "talk"
	MsgShout   = "shout"
	MsgDistant = "distant" // a shout as heard on a neighbouring tile
	MsgReply   = "reply"
	MsgSlashMe = "slash_me"
	MsgChat    = "chat"

	MsgAction     = "action"     // something done to, or by, one player
	MsgGame       = "game"       // an event everyone on the tile sees
	MsgPersistent = "persistent" // an event that stays visible for a day
)

// Message is a row of messages. Text is HTML, with $ACTOR and $TARGET
// standing for the speaker and the target; they are filled in when the
// message is shown.
type Message struct {
	ID        int
	Type      string
	Text      string
	SpeakerID int // 0 for none
	TargetID  int // 0 for none
	X, Y, Z   int
	Time      time.Time
}

const messageColumns = "id, type, message, speaker_id, target_id, x, y, z, time"

func (tx *Tx) messages(query string, args ...any) ([]Message, error) {
	var messages []Message
	err := tx.query(query, func(stmt *sqlite.Stmt) error {
		messages = append(messages, Message{
			ID:        stmt.ColumnInt(0),
			Type:      stmt.ColumnText(1),
			Text:      stmt.ColumnText(2),
			SpeakerID: stmt.ColumnInt(3),
			TargetID:  stmt.ColumnInt(4),
			X:         stmt.ColumnInt(5),
			Y:         stmt.ColumnInt(6),
			Z:         stmt.ColumnInt(7),
			Time:      fromUnix(stmt.ColumnInt64(8)),
		})
		return nil
	}, args...)
	return messages, err
}

// InsertMessage adds a message exactly as given and returns its id. The id
// in m is ignored.
//
// Ruby: the direct mysql_insert('messages', ...) calls, which place a
// message on a tile instead of on its speaker: a distant shout, a building
// collapsing, a campfire burning low.
func (tx *Tx) InsertMessage(m Message) (int, error) {
	err := tx.exec(`INSERT INTO messages (type, message, speaker_id, target_id, x, y, z, time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Type, m.Text, m.SpeakerID, m.TargetID, m.X, m.Y, m.Z, unix(m.Time))
	if err != nil {
		return 0, err
	}
	return int(tx.conn.LastInsertRowID()), nil
}

// PutMessage adds a message at the place where its speaker is standing,
// and returns its id. If speakerID is 0, or names no user, the message is
// placed at the origin with no speaker. targetID is 0 for none.
//
// Ruby: mysql_put_message.
func (tx *Tx) PutMessage(typ, text string, speakerID, targetID int, now time.Time) (int, error) {
	m := Message{Type: typ, Text: text, TargetID: targetID, Time: now}
	err := tx.query("SELECT x, y, z FROM users WHERE id = ?", func(stmt *sqlite.Stmt) error {
		m.SpeakerID = speakerID
		m.X, m.Y, m.Z = stmt.ColumnInt(0), stmt.ColumnInt(1), stmt.ColumnInt(2)
		return nil
	}, speakerID)
	if err != nil {
		return 0, err
	}
	return tx.InsertMessage(m)
}

// How far back from a player's previous action messages are still shown.
const (
	messageWindow    = time.Minute
	persistentWindow = 24 * time.Hour
)

// MessagesFor returns the messages a user sees on arriving at (x, y, z),
// oldest first. lastAction is the time of the user's previous action; a
// message is shown if it was posted later than one minute before that, or
// 24 hours for a persistent one. The messages are:
//
//   - talk, whisper, /me and game messages on the same tile and floor
//   - shouts, and distant shouts, on the same tile on any floor
//   - actions aimed at the user, wherever they happened
//   - persistent messages on the same tile and floor
//
// Ruby: mysql_get_messages. The window is PORTING.md section 7's "visible
// if posted within a minute before the player's previous action".
func (tx *Tx) MessagesFor(x, y, z, userID int, lastAction time.Time) ([]Message, error) {
	recent := unix(lastAction.Add(-messageWindow))
	persistent := unix(lastAction.Add(-persistentWindow))
	return tx.messages("SELECT "+messageColumns+` FROM messages WHERE
		(type IN ('talk', 'whisper', 'slash_me', 'game')
			AND x = ?1 AND y = ?2 AND z = ?3 AND time > ?5)
		OR (type IN ('shout', 'distant') AND x = ?1 AND y = ?2 AND time > ?5)
		OR (type = 'action' AND target_id = ?4 AND time > ?5)
		OR (type = 'persistent' AND x = ?1 AND y = ?2 AND z = ?3 AND time > ?6)
		ORDER BY time, id`,
		x, y, z, userID, recent, persistent)
}

// ChatMessages returns the newest limit chat messages, newest first.
//
// Ruby: the query in html_chat_box. That skipped messages with no speaker
// while printing; here they are left out of the query, so limit counts
// only messages that will be shown.
func (tx *Tx) ChatMessages(limit int) ([]Message, error) {
	return tx.messages("SELECT "+messageColumns+` FROM messages
		WHERE type = 'chat' AND speaker_id <> 0
		ORDER BY time DESC, id DESC LIMIT ?`, limit)
}

// ChatTextBy returns what one player has said on the chat page, newest
// first, at most limit messages. Each is HTML, as stored.
//
// Ruby: mysql_select('messages', {'speaker_id'=>id, 'type'=>'chat'}) in
// markov.cgi, which had no limit.
func (tx *Tx) ChatTextBy(speakerID, limit int) ([]string, error) {
	var texts []string
	err := tx.query(`SELECT message FROM messages WHERE type = 'chat' AND speaker_id = ?
		ORDER BY time DESC, id DESC LIMIT ?`,
		func(stmt *sqlite.Stmt) error {
			texts = append(texts, stmt.ColumnText(0))
			return nil
		}, speakerID, limit)
	return texts, err
}
