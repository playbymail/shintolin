// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// ErrBadMove is returned for a move of more than one step. No button sends
// one, so it is a forged or broken request.
const ErrBadMove = cerrs.Error("move: offset out of range")

// The kinds of thing an action can be aimed at.
const (
	TargetUser     = "user"
	TargetAnimal   = "animal"
	TargetBuilding = "building"
)

// Target is what an action is aimed at: a player or an animal by id, or
// the building on a tile. The zero Target is no target.
type Target struct {
	Kind string
	ID   int // of a user or an animal
	X, Y int // of a building
}

// ParseTarget reads the value of a target field: "7:user", "12:animal" or
// "5,9:building". Anything else is no target. Numbers are read as Ruby's
// to_i read them: what is not a number is 0.
//
// Ruby: the parsing of $params['target'] in game.cgi.
func ParseTarget(s string) Target {
	id, kind, _ := strings.Cut(s, ":")
	switch kind {
	case TargetUser, TargetAnimal:
		n, _ := strconv.Atoi(id)
		return Target{Kind: kind, ID: n}
	case TargetBuilding:
		xs, ys, _ := strings.Cut(id, ",")
		x, _ := strconv.Atoi(xs)
		y, _ := strconv.Atoi(ys)
		return Target{Kind: kind, X: x, Y: y}
	}
	return Target{}
}

// Input is what a form sent with an action. Each action reads the fields
// it needs.
//
// Ruby: $params and $target.
type Input struct {
	Item     int // an item id
	Number   int
	Building int // a building id
	X, Y, Z  int // the offset of a move
	Text     string
	Option   string
	Target   Target
}

// actionFunc performs one action for a player and returns the outcome to
// show them, as HTML. The empty outcome means nothing happened.
type actionFunc func(t *Turn, u *store.User, in Input) (string, error)

// actions maps the action a form sends, which is the label of its button
// in lower case, to the function that performs it.
//
// Ruby: input_action in game.cgi. "log out" is handled by the web package,
// which owns the session.
var actions = map[string]actionFunc{
	"add fuel": func(t *Turn, u *store.User, _ Input) (string, error) { return t.AddFuel(u) },
	"attack": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Attack(u, in.Target, t.Data.Items.ID(in.Item))
	},
	"build":     func(t *Turn, u *store.User, in Input) (string, error) { return t.Build(u, in.Building) },
	"chat":      func(t *Turn, u *store.User, in Input) (string, error) { return t.Chat(u, in.Text) },
	"chop tree": func(t *Turn, u *store.User, _ Input) (string, error) { return t.ChopTree(u) },
	"craft": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Craft(u, t.Data.Items.ID(in.Item))
	},
	"dig": func(t *Turn, u *store.User, _ Input) (string, error) { return t.Dig(u) },
	"drop": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Drop(u, t.Data.Items.ID(in.Item), in.Number)
	},
	"fill": func(t *Turn, u *store.User, _ Input) (string, error) { return t.Fill(u) },
	"give": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Give(u, in.Target, in.Number, t.Data.Items.ID(in.Item))
	},
	"harvest":          func(t *Turn, u *store.User, _ Input) (string, error) { return t.Harvest(u) },
	"join settlement":  func(t *Turn, u *store.User, _ Input) (string, error) { return t.Join(u) },
	"leave settlement": func(t *Turn, u *store.User, _ Input) (string, error) { return t.Leave(u) },
	"move": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Move(u, in.X, in.Y, in.Z)
	},
	"quarry":  func(t *Turn, u *store.User, _ Input) (string, error) { return t.Quarry(u) },
	"refresh": func(*Turn, *store.User, Input) (string, error) { return "", nil },
	"say": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Say(u, in.Text, in.Option, in.Target)
	},
	"search": func(t *Turn, u *store.User, _ Input) (string, error) { return t.Search(u) },
	"settle": func(t *Turn, u *store.User, in Input) (string, error) { return t.Settle(u, in.Text) },
	"sow": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Sow(u, t.Data.Items.ID(in.Item))
	},
	"take": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Take(u, in.Number, t.Data.Items.ID(in.Item))
	},
	"use": func(t *Turn, u *store.User, in Input) (string, error) {
		return t.Use(u, in.Target, t.Data.Items.ID(in.Item))
	},
	"water": func(t *Turn, u *store.User, _ Input) (string, error) { return t.Water(u) },
	"write": func(t *Turn, u *store.User, in Input) (string, error) { return t.Write(u, in.Text) },
}

// Actions returns the name of every action Act knows, in order.
func Actions() []string {
	return slices.Sorted(maps.Keys(actions))
}

// offered maps an action to the entry of UserActions that must be there for
// a player who is knocked out to take it. An action that is not here is
// open to them: moving, refreshing and chat.
var offered = map[string]string{
	"add fuel":         ActAddFuel,
	"attack":           ActAttack,
	"build":            ActBuild,
	"chop tree":        ActChopTree,
	"craft":            ActCraft,
	"dig":              ActDig,
	"drop":             ActDrop,
	"fill":             ActFill,
	"give":             ActGive,
	"harvest":          ActHarvest,
	"join settlement":  ActJoin,
	"leave settlement": ActJoin,
	"quarry":           ActQuarry,
	"say":              ActSpeak,
	"search":           ActSearch,
	"settle":           ActBuild,
	"sow":              ActSow,
	"take":             ActTake,
	"use":              ActUse,
	"water":            ActWater,
	"write":            ActWrite,
}

// Act performs the action a player asked for and returns the outcome to
// show them, as HTML. A player who cannot act, and an action that does not
// exist, get the empty outcome; chat is the one thing a player who cannot
// act may still do. When there is an outcome, the time of the player's last
// action moves to now.
//
// Ruby: the can_act? test, the call to input_action and the update of
// lastaction in game.cgi. One difference: a player who is knocked out can
// do only what user_actions offers them. The Ruby left that to the page,
// which showed no form for the rest, so a forged form let them attack.
func (t *Turn) Act(u *store.User, action string, in Input) (string, error) {
	do, ok := actions[action]
	if !ok || (action != "chat" && !t.CanAct(u)) {
		return "", nil
	}
	if need, ok := offered[action]; ok && u.HP == 0 {
		tile, err := t.Tx.Tile(u.X, u.Y)
		if err != nil {
			return "", err
		}
		if !slices.Contains(t.UserActions(u, tile), need) {
			return "", nil
		}
	}
	outcome, err := do(t, u, in)
	if err != nil || outcome == "" {
		return "", err
	}
	return outcome, t.Tx.SetLastAction(u.ID, t.Now)
}

// spendAP takes AP from a player. A cost may be a fraction: a dirt track
// costs half an AP.
//
// Ruby: mysql_change_ap with a negative change.
func (t *Turn) spendAP(userID int, ap float64) error {
	_, err := t.Tx.ChangeAP(userID, -int(ap*10+0.5))
	return err
}

// Weight returns the weight of everything a player carries.
//
// Ruby: weight.
func (t *Turn) Weight(userID int) (int, error) {
	inv, err := t.Tx.Inventory(userID)
	if err != nil {
		return 0, err
	}
	weight := 0
	for _, held := range inv {
		if item := t.Data.Items.ID(held.ItemID); item != nil {
			weight += held.Amount * item.Weight
		}
	}
	return weight, nil
}

// storesItems reports whether a building holds a stockpile.
//
// Ruby: Building#item_storage?.
func storesItems(b *data.Building) bool {
	if b == nil {
		return false
	}
	for _, act := range b.Actions {
		if act == ActTake {
			return true
		}
	}
	return false
}
