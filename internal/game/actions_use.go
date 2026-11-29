// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"html"
	"math"
	"strconv"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// Use has a player use an item they carry, on themselves or on another
// player on the same tile and floor: food feeds, a healing item heals, a
// reviving item brings round someone who is knocked out.
//
// Ruby: use. Differences:
//
//   - Only a player can have an item used on them. The Ruby took the id of
//     an animal or the place of a building for a player's; anything that is
//     not a player who exists is the user themselves, as "nobody" is.
//   - An item the data does not know does nothing. It crashed.
func (t *Turn) Use(u *store.User, target Target, item *data.Item) (string, error) {
	on := u
	if target.Kind == TargetUser && target.ID != 0 && target.ID != u.ID {
		other, err := t.Tx.UserByID(target.ID)
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			return "", err
		default:
			on = other
		}
	}
	if on.X != u.X || on.Y != u.Y || on.Z != u.Z {
		return "That person isn't in the vicinity.", nil
	}
	if item == nil {
		return "", nil
	}
	n, err := t.Tx.InventoryAmount(u.ID, item.ID)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "You don't have any " + item.Plural + ".", nil
	}

	switch item.Use {
	case "":
		if item.UseMsg != "" {
			return item.UseMsg, nil
		}
		return "You try using " + AAn(item.Name) + ", but it doesn't seem to achieve much.", nil
	case data.UseWeapon:
		return "Use the 'Attack' button to attack.", nil
	case data.UseFood:
		return t.feed(u, on, item)
	case data.UseHeal:
		return t.heal(u, on, item)
	case data.UseRevive:
		return t.revive(u, on, item)
	case data.UseNoobcake:
		level, err := t.Level(on.ID, "")
		if err != nil {
			return "", err
		}
		if level > 1 {
			if on.ID == u.ID {
				return "Suddenly the sickly sweet noobcakes done seem quite so tempting anymore. " +
					"Try finding a different source of food.", nil
			}
			return "You offer a noobcake to " + html.EscapeString(on.Name) + ". They wrinkle their nose in disgust.", nil
		}
		outcome, err := t.feed(u, on, item)
		if err != nil || on.ID != u.ID {
			return outcome, err
		}
		return outcome + " You particularly enjoy the sugary frosting - it's decorated " +
			"with a picture of a cuddly bear surrounded by hearts.", nil
	}
	return "", nil
}

// feed has one player feed an item to another, or eat it. It takes one
// point off the eater's hunger and restores 3 of their maximum hp. It
// costs no AP.
//
// Ruby: feed.
func (t *Turn) feed(feeder, eater *store.User, item *data.Item) (string, error) {
	desc, self := AAn(item.Name), feeder.ID == eater.ID
	if eater.Hunger >= data.MaxHunger {
		if self {
			return "You're not feeling hungry at the moment.", nil
		}
		return "You try offering " + desc + " to " + html.EscapeString(eater.Name) + ", but they're not hungry.", nil
	}
	if _, err := t.Tx.ChangeInventory(feeder.ID, item.ID, -1); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeUserStat(eater.ID, store.UserHunger, 1, data.MaxHunger); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeUserStat(eater.ID, store.UserMaxHP, 3, data.MaxHP); err != nil {
		return "", err
	}
	if self {
		return "You eat " + desc + ".", nil
	}
	if _, err := t.Tx.PutMessage(store.MsgAction, "$ACTOR fed $TARGET "+desc, feeder.ID, eater.ID, t.Now); err != nil {
		return "", err
	}
	return "You feed " + desc + " to " + html.EscapeString(eater.Name) + ".", nil
}

// heal has one player use a healing item on another, or on themselves, for
// 1 AP. The item's effect in the healer's hands is the hp restored, up to
// the patient's maximum. The healer earns herbal XP of half the hp healed
// plus one, a half going one way or the other at random.
//
// Ruby: heal. The healer must be the viewer.
func (t *Turn) heal(healer, patient *store.User, item *data.Item) (string, error) {
	desc, self := AAn(item.Name), healer.ID == patient.ID
	if patient.HP >= patient.MaxHP {
		if self {
			return "You're already at full health.", nil
		}
		return html.EscapeString(patient.Name) + " is already at full health.", nil
	}
	if patient.HP == 0 {
		who, err := t.YouOrHim(patient.ID, "You", true)
		return who + " are currently dazed and must be revived before healing items have any effect.", err
	}

	if _, err := t.Tx.ChangeInventory(healer.ID, item.ID, -1); err != nil {
		return "", err
	}
	effect, err := t.ItemStat(item, StatEffect, healer)
	if err != nil {
		return "", err
	}
	healed, err := t.Tx.ChangeUserStat(patient.ID, store.UserHP, effect, patient.MaxHP)
	if err != nil {
		return "", err
	}
	if err := t.spendAP(healer.ID, 1); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(healer.ID, data.XPHerbal, t.Rand.ToInt(float64(healed)/2+1)); err != nil {
		return "", err
	}

	hp := strconv.Itoa(healed)
	if self {
		return "You use " + desc + " on yourself, healing " + hp + " hp", nil
	}
	if _, err := t.Tx.PutMessage(store.MsgAction, "$ACTOR used "+desc+" on $TARGET, healing "+hp+" hp", healer.ID, patient.ID, t.Now); err != nil {
		return "", err
	}
	return "You use " + desc + " on " + html.EscapeString(patient.Name) + ", healing " + hp + " hp of damage. " +
		"They now have " + strconv.Itoa(patient.HP+healed) + " hp.", nil
}

// revive has one player bring round another who is knocked out, for 10 AP.
// The patient wakes with the item's effect as their hp; the skills of the
// healer and the building they are in make no difference.
//
// Ruby: revive. The healer must be the viewer.
func (t *Turn) revive(healer, patient *store.User, item *data.Item) (string, error) {
	desc := AAn(item.Name)
	if patient.HP != 0 {
		who, err := t.YouOrHim(patient.ID, "yourself", false)
		return "You try using " + desc + " on " + who + ", however it doesn't have any effect. " +
			"Try using it on someone who has been knocked out.", err
	}
	if healer.ID == patient.ID {
		return "You cannot revive yourself.", nil
	}

	hp := 0
	if item.Effect != nil {
		hp = int(item.Effect.Default)
	}
	if err := t.Tx.SetHP(patient.ID, hp); err != nil {
		return "", err
	}
	if err := t.spendAP(healer.ID, 10); err != nil {
		return "", err
	}
	if _, err := t.Tx.GiveXP(healer.ID, data.XPHerbal, int(math.Ceil(float64(hp)/2))+10); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeInventory(healer.ID, item.ID, -1); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeAccountStat(healer.ID, store.AccountRevives, 1); err != nil {
		return "", err
	}
	if err := t.Tx.SetLastRevive(patient.ID, t.Now); err != nil {
		return "", err
	}
	_, err := t.Tx.PutMessage(store.MsgAction,
		"$ACTOR used "+desc+" on $TARGET, reviving them from their daze.", healer.ID, patient.ID, t.Now)
	if err != nil {
		return "", err
	}
	return "You use " + desc + " on " + html.EscapeString(patient.Name) + ", reviving them from their daze. " +
		"They now have " + strconv.Itoa(hp) + " hp.", nil
}
