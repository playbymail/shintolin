// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// Buying and selling skills: the rules behind the skills page.

// SkillTypes lists the kinds of skill in the order the skills page shows
// them.
//
// Ruby: the four html_skills_list calls in skills.cgi.
var SkillTypes = []string{data.SkillWanderer, data.SkillHerbalist, data.SkillCrafter, data.SkillWarrior}

// SkillCost returns the XP the next skill of a type costs a player who has
// level skills of that type already.
//
// Ruby: skill_cost.
func SkillCost(level int) int {
	return (level + 2) * 30
}

// SkillXPKind returns the kind of XP that buys skills of a type, or "" for
// a type there is none of.
//
// Ruby: xp_field.
func SkillXPKind(skillType string) string {
	switch skillType {
	case data.SkillHerbalist:
		return data.XPHerbal
	case data.SkillCrafter:
		return data.XPCraft
	case data.SkillWanderer:
		return data.XPWander
	case data.SkillWarrior:
		return data.XPWarrior
	}
	return ""
}

// SkillXP returns how much of the XP that buys skills of a type a player
// has.
//
// Ruby: user.mysql[xp_field(type)].
func SkillXP(u *store.User, skillType string) int {
	switch skillType {
	case data.SkillHerbalist:
		return u.HerbalXP
	case data.SkillCrafter:
		return u.CraftXP
	case data.SkillWanderer:
		return u.WanderXP
	case data.SkillWarrior:
		return u.WarriorXP
	}
	return 0
}

// Subskills returns the skills that have the given one as their
// prerequisite, in id order.
//
// Ruby: all_where(:skill, :prereq, key).
func (t *Turn) Subskills(skill *data.Skill) []*data.Skill {
	var subs []*data.Skill
	for s := range t.Data.Skills.All() {
		if s.Prereq == skill.Key {
			subs = append(subs, s)
		}
	}
	return subs
}

// RootSkills returns the skills of a type that have no prerequisite, in id
// order.
//
// Ruby: the list html_skills_list starts from.
func (t *Turn) RootSkills(skillType string) []*data.Skill {
	var roots []*data.Skill
	for s := range t.Data.Skills.All() {
		if s.Type == skillType && s.Prereq == "" {
			roots = append(roots, s)
		}
	}
	return roots
}

// CanBuySkill reports whether a player may learn a skill: they do not have
// it, and they have the one it builds on.
//
// Ruby: can_buy_skill?.
func (t *Turn) CanBuySkill(userID int, skill *data.Skill) (bool, error) {
	if has, err := t.Tx.HasSkill(userID, skill.ID); err != nil || has {
		return false, err
	}
	return t.HasSkill(userID, skill.Prereq)
}

// CanSellSkill reports whether a player may forget a skill: they have it,
// and none of the skills that build on it.
//
// Ruby: can_sell_skill?.
func (t *Turn) CanSellSkill(userID int, skill *data.Skill) (bool, error) {
	if has, err := t.Tx.HasSkill(userID, skill.ID); err != nil || !has {
		return false, err
	}
	for _, sub := range t.Subskills(skill) {
		if has, err := t.Tx.HasSkill(userID, sub.ID); err != nil || has {
			return false, err
		}
	}
	return true, nil
}

// BuySkill has a player learn a skill for XP of its type. Each skill of a
// type costs 30 XP more than the one before. The outcome is HTML.
//
// Ruby: buy_skill. A skill the data does not know crashed; here it does
// nothing.
func (t *Turn) BuySkill(userID int, skill *data.Skill) (string, error) {
	if skill == nil {
		return "", nil
	}
	if level, err := t.Level(userID, ""); err != nil {
		return "", err
	} else if level >= data.MaxLevel {
		return "You have reached the current maximum level; you must unlearn " +
			"some skills before you can learn any more.", nil
	}
	if can, err := t.CanBuySkill(userID, skill); err != nil {
		return "", err
	} else if !can {
		return "You are not able to buy that skill; " +
			"either you already have it, or lack the required prerequisites.", nil
	}
	level, err := t.Level(userID, skill.Type)
	if err != nil {
		return "", err
	}
	cost := SkillCost(level)
	u, err := t.Tx.UserByID(userID)
	if err != nil {
		return "", err
	}
	if SkillXP(u, skill.Type) < cost {
		return "You do not have sufficient " + skill.Type + " xp to buy that skill.", nil
	}
	if _, err := t.Tx.SpendXP(userID, SkillXPKind(skill.Type), cost); err != nil {
		return "", err
	}
	if err := t.Tx.AddSkill(userID, skill.ID); err != nil {
		return "", err
	}
	return "You have learned the arts of " + skill.Name + ".", nil
}

// SellSkill has a player forget a skill, to make room for another. The
// outcome is HTML.
//
// Ruby: sell_skill. Quirks kept: no XP comes back, and a player who does
// not have the skill is told to sell what comes after it first. A skill
// the data does not know does nothing; in the Ruby it had no name.
func (t *Turn) SellSkill(userID int, skill *data.Skill) (string, error) {
	if skill == nil {
		return "", nil
	}
	if can, err := t.CanSellSkill(userID, skill); err != nil {
		return "", err
	} else if !can {
		return "You cannot sell " + skill.Name + " until you have sold all the skills that come after it.", nil
	}
	if err := t.Tx.RemoveSkill(userID, skill.ID); err != nil {
		return "", err
	}
	return `A wise man once said <i>"Everything new I learn pushes some old stuff out ` +
		`of my brain".</i>  You have forgetten the arts of ` + skill.Name + ".", nil
}
