// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"html"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/playbymail/shintolin/internal/store"
)

// The actions of a settlement: settle, join, leave and vote.

// MaxSettlementName is the most characters the name of a new settlement
// may have: the length of the text box on the settle page.
const MaxSettlementName = 32

// settlementName tidies the name a player typed for a settlement. It
// returns "" for one that cannot be used: an empty name, or one with
// characters that cannot be shown.
func settlementName(s string) string {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return ""
	}
	for _, c := range s {
		if !unicode.IsPrint(c) {
			return ""
		}
	}
	if r := []rune(s); len(r) > MaxSettlementName {
		s = strings.TrimSpace(string(r[:MaxSettlementName]))
	}
	return s
}

// settlementOf returns the settlement a player belongs to, or nil for a
// player who belongs to none, or to one that is gone.
//
// Ruby: User#settlement.
func (t *Turn) settlementOf(userID int) (*store.Settlement, error) {
	id, err := t.homeOf(userID)
	if err != nil || id == 0 {
		return nil, err
	}
	s, err := t.Tx.SettlementByID(id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	return s, err
}

// Settle has a player found a settlement on their tile: a totem pole goes
// up, for one log, and the settlement is named. The outcome is HTML.
//
// Ruby: settle. Differences: the name is trimmed and cut to the length of
// the text box, and a name that is empty or cannot be shown is refused,
// where the Ruby took anything. The totem pole costs what a build of it
// would, and starts with the hp a build gives it; the Ruby took the log
// but no AP and paid no XP, whatever the data said, and set no hp, so the
// totem pole had what the tile had, which was none, and could not be
// attacked until it was repaired. As for any build, a player with less AP
// than the cost is left below zero. And the founder becomes a resident and
// the leader, and supports themselves, leaving any settlement they
// belonged to; in the Ruby they were none of these until they joined and
// the day's tick ran.
func (t *Turn) Settle(u *store.User, name string) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	if ok, msg, err := t.CanSettle(tile.X, tile.Y); err != nil || !ok {
		return msg, err
	}
	totem := t.Data.Buildings.Key("totem")
	if msg, err := t.canBuild(u, tile, totem); err != nil || msg != "" {
		return msg, err
	}
	if name = settlementName(name); name == "" {
		return "You must choose a name for your new community.", nil
	}
	if _, err := t.Tx.SettlementByName(name); err == nil {
		return "There is already a settlement of that name.", nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return "", err
	}

	if _, err := t.Tx.ChangeInventory(u.ID, t.Data.Items.Key("log").ID, -1); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(u.ID, xpKind(totem.BuildXPType), totem.BuildXP); err != nil {
		return "", err
	}
	if err := t.spendAP(u.ID, float64(totem.BuildAP)); err != nil {
		return "", err
	}
	tile.BuildingID, tile.BuildingHP = totem.ID, totem.MaxHP
	if totem.BuildHP != nil {
		tile.BuildingHP = *totem.BuildHP
	}
	if err := t.Tx.UpdateTile(tile); err != nil {
		return "", err
	}
	id, err := t.Tx.CreateSettlement(name, tile.X, tile.Y, t.Now)
	if err != nil {
		return "", err
	}
	// The founder lives there, leads it, and supports themselves, so the
	// day's tick keeps them as leader until someone has more support.
	homeID, err := t.homeOf(u.ID)
	if err != nil {
		return "", err
	}
	old, err := t.settlementOf(u.ID)
	if err != nil {
		return "", err
	}
	if err := t.Tx.SetSettlement(u.ID, id); err != nil {
		return "", err
	}
	if err := t.Tx.SetVote(u.ID, u.ID); err != nil {
		return "", err
	}
	made, err := t.Tx.SettlementByID(id)
	if err != nil {
		return "", err
	}
	made.LeaderID = u.ID
	if err := t.Tx.UpdateSettlement(made); err != nil {
		return "", err
	}
	shown := html.EscapeString(name)
	if _, err := t.Tx.PutMessage(store.MsgPersistent, "$ACTOR established the settlement of "+shown, u.ID, 0, t.Now); err != nil {
		return "", err
	}
	msg := "You have established the settlement of " + shown + ". May it grow and prosper."
	if homeID != 0 {
		msg += " You are no longer a resident of " + html.EscapeString(nameOf(old)) + "."
	}
	return msg, nil
}

// Join has a player at a totem pole become a resident of its settlement,
// leaving the one they belonged to. The outcome is HTML.
//
// Ruby: join. Quirks kept: it costs nothing, and the player's vote is left
// as it was. A totem pole with no settlement, which is one in reach of a
// second, made the player a resident of nothing; here it is no totem pole.
func (t *Turn) Join(u *store.User) (string, error) {
	tile, err := t.Tx.Tile(u.X, u.Y)
	if err != nil {
		return "", err
	}
	b := t.Building(tile)
	if b == nil || !slices.Contains(b.Actions, ActJoin) {
		return "You must be at a totem pole to join a settlement.", nil
	}
	here, err := t.SettlementAt(tile.X, tile.Y)
	if err != nil {
		return "", err
	}
	if here == nil {
		return "You must be at a totem pole to join a settlement.", nil
	}
	homeID, err := t.homeOf(u.ID)
	if err != nil {
		return "", err
	}
	if homeID == here.ID {
		return "You are already a resident of " + html.EscapeString(here.Name) + ".", nil
	}
	old, err := t.settlementOf(u.ID)
	if err != nil {
		return "", err
	}
	if err := t.Tx.SetSettlement(u.ID, here.ID); err != nil {
		return "", err
	}
	msg := "You pledge allegiance to " + html.EscapeString(here.Name) + "."
	if homeID != 0 {
		msg += " You are no longer a resident of " + html.EscapeString(nameOf(old)) + "."
	}
	return msg, nil
}

// Leave has a player stop being a resident of their settlement, wherever
// they are. The outcome is HTML.
//
// Ruby: leave. Quirks kept: it costs nothing, the player's vote is left as
// it was, and a leader who leaves is leader until the day's tick.
func (t *Turn) Leave(u *store.User) (string, error) {
	homeID, err := t.homeOf(u.ID)
	if err != nil {
		return "", err
	}
	if homeID == 0 {
		return "You are not currently a member of any settlement.", nil
	}
	old, err := t.settlementOf(u.ID)
	if err != nil {
		return "", err
	}
	if err := t.Tx.SetSettlement(u.ID, 0); err != nil {
		return "", err
	}
	return "You are no longer a resident of " + html.EscapeString(nameOf(old)) + ".", nil
}

// Vote has a player support a resident of their own settlement, who may be
// themselves, as its leader. The outcome is HTML.
//
// Ruby: vote. It is not an action of game.cgi: settlement.cgi calls it.
func (t *Turn) Vote(voter *store.User, candidateID int) (string, error) {
	home, err := t.settlementOf(voter.ID)
	if err != nil {
		return "", err
	}
	if home == nil {
		return "You are not currently a member of any settlement.", nil
	}
	candidate, err := t.Tx.UserByID(candidateID)
	if errors.Is(err, store.ErrNotFound) {
		return "You cannot support that person.", nil
	} else if err != nil {
		return "", err
	}
	if theirs, err := t.homeOf(candidate.ID); err != nil {
		return "", err
	} else if theirs != home.ID {
		return "You cannot support that person.", nil
	}
	if err := t.Tx.SetVote(voter.ID, candidate.ID); err != nil {
		return "", err
	}
	return "You pledge your support for " + html.EscapeString(candidate.Name) + " as " +
		html.EscapeString(home.Title) + " of " + html.EscapeString(home.Name) + ".", nil
}

// nameOf returns the name of a settlement, or "" for one that is gone.
func nameOf(s *store.Settlement) string {
	if s == nil {
		return ""
	}
	return s.Name
}
