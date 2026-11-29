// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"fmt"
	"time"

	"zombiezen.com/go/sqlite"
)

// Session is a row of sessions: one logged-in browser.
//
// The original had no such table. Its cookie held the user id and the MD5
// of the password, which get_validated_id checked on every request.
type Session struct {
	// TokenHash identifies the session. It is a hash of the token in the
	// browser's cookie, never the token itself.
	TokenHash string
	UserID    int
	Created   time.Time
	Expires   time.Time
}

// CreateSession stores a new session.
func (tx *Tx) CreateSession(s Session) error {
	return tx.exec(`INSERT INTO sessions (token_hash, user_id, created, expires)
		VALUES (?, ?, ?, ?)`,
		s.TokenHash, s.UserID, unix(s.Created), unix(s.Expires))
}

// SessionByTokenHash returns the session with the given token hash. A
// session that has expired by now is not found.
func (tx *Tx) SessionByTokenHash(tokenHash string, now time.Time) (*Session, error) {
	var s *Session
	err := tx.query(`SELECT token_hash, user_id, created, expires FROM sessions
		WHERE token_hash = ? AND expires > ?`,
		func(stmt *sqlite.Stmt) error {
			s = &Session{
				TokenHash: stmt.ColumnText(0),
				UserID:    stmt.ColumnInt(1),
				Created:   fromUnix(stmt.ColumnInt64(2)),
				Expires:   fromUnix(stmt.ColumnInt64(3)),
			}
			return nil
		}, tokenHash, unix(now))
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, fmt.Errorf("session: %w", ErrNotFound)
	}
	return s, nil
}

// ExtendSession moves a session's expiry.
func (tx *Tx) ExtendSession(tokenHash string, expires time.Time) error {
	return tx.exec("UPDATE sessions SET expires = ? WHERE token_hash = ?", unix(expires), tokenHash)
}

// DeleteSession removes a session; it is how a player logs out. Deleting a
// session that does not exist is not an error.
func (tx *Tx) DeleteSession(tokenHash string) error {
	return tx.exec("DELETE FROM sessions WHERE token_hash = ?", tokenHash)
}

// CountOnlineUsers returns the number of players who are online: those
// with a session that has not expired by now. A player logged in from two
// browsers counts once.
func (tx *Tx) CountOnlineUsers(now time.Time) (int, error) {
	n, _, err := tx.queryInt("SELECT COUNT(DISTINCT user_id) FROM sessions WHERE expires > ?", unix(now))
	return n, err
}

// UserIsOnline reports whether a player has a session that has not expired
// by now.
func (tx *Tx) UserIsOnline(userID int, now time.Time) (bool, error) {
	_, found, err := tx.queryInt("SELECT 1 FROM sessions WHERE user_id = ? AND expires > ? LIMIT 1",
		userID, unix(now))
	return found, err
}

// DeleteExpiredSessions removes every session that has expired by now.
func (tx *Tx) DeleteExpiredSessions(now time.Time) error {
	return tx.exec("DELETE FROM sessions WHERE expires <= ?", unix(now))
}
