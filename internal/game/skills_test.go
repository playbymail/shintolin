// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"testing"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// xp gives a player XP of one kind.
func (w *world) xp(u *store.User, kind string, n int) {
	w.t.Helper()
	_, err := w.Tx.GiveXP(u.ID, kind, n)
	w.must(err)
}

func TestSkillCostAndKinds(t *testing.T) {
	for level, want := range map[int]int{0: 60, 1: 90, 5: 210} {
		if got := SkillCost(level); got != want {
			t.Errorf("SkillCost(%d) = %d, want %d", level, got, want)
		}
	}
	u := &store.User{WanderXP: 1, HerbalXP: 2, CraftXP: 3, WarriorXP: 4}
	for skillType, want := range map[string]struct {
		kind string
		xp   int
	}{
		data.SkillWanderer:  {data.XPWander, 1},
		data.SkillHerbalist: {data.XPHerbal, 2},
		data.SkillCrafter:   {data.XPCraft, 3},
		data.SkillWarrior:   {data.XPWarrior, 4},
		"bard":              {"", 0},
	} {
		if kind, xp := SkillXPKind(skillType), SkillXP(u, skillType); kind != want.kind || xp != want.xp {
			t.Errorf("%s: kind %q, xp %d; want %q and %d", skillType, kind, xp, want.kind, want.xp)
		}
	}
}

func TestSkillTree(t *testing.T) {
	inWorld(t, func(w *world) {
		keys := func(skills []*data.Skill) (out []string) {
			for _, s := range skills {
				out = append(out, s.Key)
			}
			return out
		}
		// Every skill is under exactly one root of its own type.
		seen := map[string]bool{}
		var walk func(s *data.Skill, skillType string)
		walk = func(s *data.Skill, skillType string) {
			if seen[s.Key] || s.Type != skillType {
				t.Errorf("%s (%s) under a %s root, seen before: %v", s.Key, s.Type, skillType, seen[s.Key])
			}
			seen[s.Key] = true
			for _, sub := range w.Subskills(s) {
				walk(sub, skillType)
			}
		}
		for _, skillType := range SkillTypes {
			roots := w.RootSkills(skillType)
			if len(roots) == 0 {
				t.Errorf("no %s skills", skillType)
			}
			for _, root := range roots {
				walk(root, skillType)
			}
		}
		if len(seen) != w.Data.Skills.Len() {
			t.Errorf("the tree holds %d skills of %d", len(seen), w.Data.Skills.Len())
		}
		foraging := w.Data.Skills.Key("foraging")
		if got := keys(w.Subskills(foraging)); len(got) != 2 || got[0] != "butchering" || got[1] != "tracking" {
			t.Errorf("under foraging: %v", got)
		}
	})
}

func TestBuySkill(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		skill := func(key string) *data.Skill { return w.Data.Skills.Key(key) }
		has := func(key string) bool {
			ok, err := w.Tx.HasSkill(ug.ID, skill(key).ID)
			w.must(err)
			return ok
		}
		const unable = "You are not able to buy that skill; either you already have it, or lack the required prerequisites."

		if got := s(w.BuySkill(ug.ID, nil)); got != "" {
			t.Errorf("no skill: %q", got)
		}
		if got := s(w.BuySkill(ug.ID, skill("butchering"))); got != unable {
			t.Errorf("without what it builds on: %q", got)
		}
		w.xp(ug, data.XPWander, 59)
		w.xp(ug, data.XPCraft, 500)
		if got, want := s(w.BuySkill(ug.ID, skill("foraging"))), "You do not have sufficient wanderer xp to buy that skill."; got != want {
			t.Errorf("59 xp: %q, want %q", got, want)
		}
		if has("foraging") || w.reload(ug.ID).WanderXP != 59 {
			t.Errorf("after buying nothing: has %v, xp %d", has("foraging"), w.reload(ug.ID).WanderXP)
		}

		w.xp(ug, data.XPWander, 100)
		if got, want := s(w.BuySkill(ug.ID, skill("foraging"))), "You have learned the arts of foraging."; got != want {
			t.Errorf("buy: %q, want %q", got, want)
		}
		if u := w.reload(ug.ID); !has("foraging") || u.WanderXP != 99 || u.CraftXP != 500 {
			t.Errorf("after foraging: has %v, wander xp %d, craft xp %d", has("foraging"), u.WanderXP, u.CraftXP)
		}
		if got := s(w.BuySkill(ug.ID, skill("foraging"))); got != unable {
			t.Errorf("buying it twice: %q", got)
		}

		// The second skill of a type costs 90, and the first of another 60.
		if got, want := s(w.BuySkill(ug.ID, skill("butchering"))), "You have learned the arts of butchering."; got != want {
			t.Errorf("the second skill: %q, want %q", got, want)
		}
		if got, want := s(w.BuySkill(ug.ID, skill("hafting"))), "You have learned the arts of hafting."; got != want {
			t.Errorf("a crafter skill: %q, want %q", got, want)
		}
		if u := w.reload(ug.ID); u.WanderXP != 9 || u.CraftXP != 440 {
			t.Errorf("after three skills: wander xp %d, craft xp %d", u.WanderXP, u.CraftXP)
		}
		if got, want := s(w.BuySkill(ug.ID, skill("tracking"))), "You do not have sufficient wanderer xp to buy that skill."; got != want {
			t.Errorf("9 xp: %q, want %q", got, want)
		}

		// At the maximum level nothing more is learned.
		n := 3
		for sk := range w.Data.Skills.All() {
			if n < data.MaxLevel && !has(sk.Key) && sk.Key != "tracking" {
				w.skill(ug, sk.Key)
				n++
			}
		}
		w.xp(ug, data.XPWander, 900)
		want := "You have reached the current maximum level; you must unlearn some skills before you can learn any more."
		if got := s(w.BuySkill(ug.ID, skill("tracking"))); got != want {
			t.Errorf("at the maximum level: %q", got)
		}
		if has("tracking") {
			t.Error("learned a skill past the maximum level")
		}
	})
}

func TestSellSkill(t *testing.T) {
	inWorld(t, func(w *world) {
		s := str(t)
		ug := w.user("Ug", 5, 9, 0)
		skill := func(key string) *data.Skill { return w.Data.Skills.Key(key) }
		has := func(key string) bool {
			ok, err := w.Tx.HasSkill(ug.ID, skill(key).ID)
			w.must(err)
			return ok
		}
		w.skill(ug, "foraging")
		w.skill(ug, "butchering")

		if got := s(w.SellSkill(ug.ID, nil)); got != "" {
			t.Errorf("no skill: %q", got)
		}
		if got, want := s(w.SellSkill(ug.ID, skill("foraging"))), "You cannot sell foraging until you have sold all the skills that come after it."; got != want {
			t.Errorf("with a skill built on it: %q, want %q", got, want)
		}
		// A skill the player does not have gets the same answer.
		if got, want := s(w.SellSkill(ug.ID, skill("tracking"))), "You cannot sell tracking until you have sold all the skills that come after it."; got != want {
			t.Errorf("a skill not held: %q, want %q", got, want)
		}
		if !has("foraging") || !has("butchering") {
			t.Error("a skill was lost")
		}

		want := `A wise man once said <i>"Everything new I learn pushes some old stuff out of my brain".</i>  You have forgetten the arts of butchering.`
		if got := s(w.SellSkill(ug.ID, skill("butchering"))); got != want {
			t.Errorf("sell: %q, want %q", got, want)
		}
		// Nothing comes back for it.
		if u := w.reload(ug.ID); has("butchering") || u.WanderXP != 0 {
			t.Errorf("after selling: has %v, xp %d", has("butchering"), u.WanderXP)
		}
		if got := s(w.SellSkill(ug.ID, skill("foraging"))); got == "" || has("foraging") {
			t.Errorf("selling the root: %q, has %v", got, has("foraging"))
		}
	})
}
