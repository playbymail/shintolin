// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"errors"
	"html"
	"slices"
	"strconv"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/store"
)

// victim is the target of an attack, whatever kind of thing it is.
//
// Ruby: the User, Animal and Building objects that attack, deal_damage and
// attack_response told apart by class.
type victim struct {
	kind string

	user     *store.User
	animal   store.Animal
	species  *data.Animal
	tile     store.Tile
	building *data.Building

	// name is what to call the victim, as HTML: a player's name, "the
	// wolf", "the hut". title is the same with a capital, as Ruby's
	// capitalize made it: the rest of a player's name goes to lower case.
	name, title string
	hp          int
	// near says whether the attacker can reach the victim.
	near bool
}

// findVictim looks up the target of an attack. ok is false when there is
// nothing there to attack.
//
// Ruby: the lookups of attack, with Animal#name and Building#name for the
// "the" before a name, and same_location?, which is the three
// comparisons that set near. The other actions that called it (give, say,
// revive) compare the coordinates where they stand.
func (t *Turn) findVictim(u *store.User, target Target) (v victim, ok bool, err error) {
	v.kind = target.Kind
	switch target.Kind {
	case TargetUser:
		v.user, err = t.Tx.UserByID(target.ID)
		if errors.Is(err, store.ErrNotFound) {
			return v, false, nil
		} else if err != nil {
			return v, false, err
		}
		v.name = html.EscapeString(v.user.Name)
		v.title = html.EscapeString(Capitalize(v.user.Name))
		v.hp = v.user.HP
		v.near = v.user.X == u.X && v.user.Y == u.Y && v.user.Z == u.Z
	case TargetAnimal:
		v.animal, err = t.Tx.AnimalByID(target.ID)
		if errors.Is(err, store.ErrNotFound) {
			return v, false, nil
		} else if err != nil {
			return v, false, err
		}
		if v.species = t.Data.Animals.ID(v.animal.TypeID); v.species == nil {
			return v, false, nil
		}
		v.name = "the " + v.species.Name
		v.title = Capitalize(v.name)
		v.hp = v.animal.HP
		// Animals are always outside.
		v.near = v.animal.X == u.X && v.animal.Y == u.Y && u.Z == 0
	case TargetBuilding:
		if v.tile, err = t.Tx.Tile(target.X, target.Y); err != nil {
			return v, false, err
		}
		if v.building = t.Building(v.tile); v.building == nil {
			return v, false, nil
		}
		v.name = "the " + v.building.Name
		v.title = Capitalize(v.name)
		v.hp = v.tile.BuildingHP
		// A building is in reach from inside it as well as outside.
		v.near = v.tile.X == u.X && v.tile.Y == u.Y
	default:
		return v, false, nil
	}
	return v, true, nil
}

// Attack has a player attack another player, an animal or a building with
// a weapon they carry, or with their fists, for 1 AP.
//
// The weapon's accuracy is the chance in a hundred of a hit, and its effect
// the damage; a building takes one point one time in three, whatever the
// weapon. A victim whose hp would reach zero is knocked out (a player),
// killed and looted (an animal) or destroyed (a building). An animal that
// survives may flee or bite back, and a weapon that hits may break.
//
// Ruby: attack. Differences:
//
//   - A player cannot attack themselves. The Ruby allowed it from a forged
//     form, and knocking yourself out paid 20 warrior XP and a kill.
//   - A target that is not there, a building target on a tile with no
//     building, and an item the data does not know do nothing; the last
//     two crashed.
//   - The Ruby stored an action message with no target for an attack on an
//     animal, which nobody could ever be shown. It is not stored.
//
// The outcome is worded for the attacker, who must be the viewer.
func (t *Turn) Attack(u *store.User, target Target, weapon *data.Item) (string, error) {
	if weapon == nil {
		return "", nil
	}
	if weapon.Key != "fist" {
		n, err := t.Tx.InventoryAmount(u.ID, weapon.ID)
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "You don't have " + AAn(weapon.Name), nil
		}
	}
	v, ok, err := t.findVictim(u, target)
	if err != nil || !ok {
		return "", err
	}
	if v.kind == TargetUser && v.user.ID == u.ID {
		return "", nil
	}
	if v.hp == 0 {
		return "You attack " + v.name + ", but they're already knocked out.", nil
	}
	if !v.near {
		return v.title + " isn't in the vicinity.", nil
	}
	if v.kind == TargetBuilding && v.building.Special == data.SpecialSettlement {
		guards, err := t.largeBuildingsNear(v.tile.X, v.tile.Y)
		if err != nil {
			return "", err
		}
		if guards > 0 {
			return "There are still " + strconv.Itoa(guards) + " large buildings in the vicinity. " +
				"You must destroy all the buildings in the area before you can attack " + v.name + ".", nil
		}
	}
	if weapon.Use != data.UseWeapon {
		return "You can't attack with that.", nil
	}
	class := t.Data.WeaponClasses[weapon.WeaponClass]
	if class == nil {
		class = &data.WeaponClass{}
	}

	if err := t.spendAP(u.ID, 1); err != nil {
		return "", err
	}
	accuracy, err := t.ItemStat(weapon, StatAccuracy, u)
	if err != nil {
		return "", err
	}
	var dmg int
	if v.kind == TargetBuilding {
		dmg = t.Rand.ToInt(0.333)
	} else if dmg, err = t.ItemStat(weapon, StatEffect, u); err != nil {
		return "", err
	}

	if t.Rand.IntN(100) > accuracy {
		response, err := t.attackResponse(v, u)
		if err != nil {
			return "", err
		}
		msg := class.MissMsg + weapon.Name + ", but missed! " + response
		return t.InsertNames(msg, u.ID, 0, v.name, false)
	}

	killed, err := t.dealDamage(v, dmg)
	if err != nil {
		return "", err
	}
	msg := class.HitMsg + weapon.Name
	if killed {
		if _, err := t.Tx.GiveXP(u.ID, data.XPWarrior, 20+dmg); err != nil {
			return "", err
		}
		switch v.kind {
		case TargetUser:
			if _, err := t.Tx.ChangeAccountStat(u.ID, store.AccountKills, 1); err != nil {
				return "", err
			}
			if _, err := t.Tx.ChangeAccountStat(v.user.ID, store.AccountDeaths, 1); err != nil {
				return "", err
			}
			frags, err := t.transferFrags(u.ID, v.user.ID)
			if err != nil {
				return "", err
			}
			msg += ", knocking them out! " + frags
		case TargetAnimal:
			loot, err := t.takeLoot(u.ID, v.species)
			if err != nil {
				return "", err
			}
			msg += ", killing it! From the carcass you collect " + loot + "."
		case TargetBuilding:
			msg += ", destroying it!"
		}
	} else {
		if _, err := t.Tx.GiveXP(u.ID, data.XPWarrior, (dmg+1)/2); err != nil {
			return "", err
		}
		response, err := t.attackResponse(v, u)
		if err != nil {
			return "", err
		}
		msg += " for " + strconv.Itoa(dmg) + " hp damage. " + response
	}

	switch v.kind {
	case TargetUser:
		_, err = t.Tx.PutMessage(store.MsgAction, msg, u.ID, v.user.ID, t.Now)
	case TargetBuilding:
		_, err = t.Tx.PutMessage(store.MsgPersistent, "$ACTOR attacked "+AAn(v.building.Name), u.ID, 0, t.Now)
	}
	if err != nil {
		return "", err
	}

	broke, err := t.breakAttempt(u.ID, weapon)
	if err != nil {
		return "", err
	}
	return t.InsertNames(msg+" "+broke, u.ID, 0, v.name, false)
}

// largeBuildingsNear counts the buildings that shield a totem pole at
// (x, y) from attack: those within the settlement's reach that can be
// entered or that only a settlement can build.
//
// Ruby: can_attack_totem? and buildings_in_radius, with a radius squared
// of 5.
func (t *Turn) largeBuildingsNear(x, y int) (int, error) {
	tiles, err := t.Tx.TilesInRect(x-2, y-2, x+2, y+2)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, tile := range tiles {
		dx, dy := tile.X-x, tile.Y-y
		if b := t.Building(tile); b != nil && dx*dx+dy*dy <= 5 && (b.SettlementLevel != "" || b.Floors != 0) {
			n++
		}
	}
	return n, nil
}

// dealDamage takes dmg from a victim's hp and reports whether that was the
// end of it: a player knocked out, an animal removed, a building destroyed.
//
// Ruby: deal_damage.
func (t *Turn) dealDamage(v victim, dmg int) (killed bool, err error) {
	killed = v.hp <= dmg
	switch v.kind {
	case TargetUser:
		return killed, t.Tx.SetHP(v.user.ID, max(v.hp-dmg, 0))
	case TargetAnimal:
		if killed {
			return true, t.Tx.DeleteAnimal(v.animal.ID)
		}
		v.animal.HP -= dmg
		return false, t.Tx.UpdateAnimal(v.animal)
	case TargetBuilding:
		if killed {
			return true, t.destroyBuilding(v.tile, v.building)
		}
		v.tile.BuildingHP -= dmg
		return false, t.Tx.UpdateTile(v.tile)
	}
	return false, nil
}

// destroyBuilding removes the building on a tile, with what was written on
// it, and leaves everyone who was inside standing where it was. Destroying
// a totem pole destroys its settlement.
//
// Ruby: destroy_building. That found the settlement with Tile#settlement,
// which gives nothing for a totem pole in reach of another; the settlement
// was then left behind without its totem pole. Here the settlement founded
// on the tile is the one destroyed.
func (t *Turn) destroyBuilding(tile store.Tile, b *data.Building) error {
	_, err := t.Tx.InsertMessage(store.Message{
		Type: store.MsgPersistent, Text: Capitalize(AAn(b.Name)) + " was destroyed!",
		X: tile.X, Y: tile.Y, Time: t.Now,
	})
	if err != nil {
		return err
	}
	if err := t.Tx.DeleteWritings(tile.X, tile.Y); err != nil {
		return err
	}
	if err := t.Tx.MoveUsersOutside(tile.X, tile.Y); err != nil {
		return err
	}
	tile.BuildingID, tile.BuildingHP = 0, 0
	if err := t.Tx.UpdateTile(tile); err != nil {
		return err
	}
	if b.Special != data.SpecialSettlement {
		return nil
	}
	settlements, err := t.Tx.SettlementsInRect(tile.X, tile.Y, tile.X, tile.Y)
	if err != nil {
		return err
	}
	for _, s := range settlements {
		if err := t.destroySettlement(s); err != nil {
			return err
		}
	}
	return nil
}

// destroySettlement removes a settlement and makes its people homeless.
//
// Ruby: destroy_settlement.
func (t *Turn) destroySettlement(s *store.Settlement) error {
	_, err := t.Tx.InsertMessage(store.Message{
		Type: store.MsgPersistent,
		Text: "The settlement of " + html.EscapeString(s.Name) + " was destroyed!",
		X:    s.X, Y: s.Y, Time: t.Now,
	})
	if err != nil {
		return err
	}
	return t.Tx.DeleteSettlement(s.ID)
}

// attackResponse is what the victim of an attack that did not finish it
// does next, as a message with $ACTOR for the attacker and $TARGET for the
// victim. An animal may flee to a neighbouring tile or hurt the attacker;
// a player flinches; a building does nothing.
//
// Ruby: attack_response.
func (t *Turn) attackResponse(v victim, attacker *store.User) (string, error) {
	switch v.kind {
	case TargetUser:
		return "$TARGET flinched.", nil
	case TargetAnimal:
	default:
		return "", nil
	}
	responses := sortedKeys(v.species.WhenAttacked)
	chances := make([]float64, len(responses))
	for i, r := range responses {
		chances[i] = float64(v.species.WhenAttacked[r])
	}
	i, ok := t.Rand.Select(chances, 100)
	if !ok {
		return "", nil
	}
	switch responses[i] {
	case data.ResponseAttack:
		// The attacker as they are now, not as they were on arriving.
		hurt, err := t.Tx.UserByID(attacker.ID)
		if err != nil {
			return "", err
		}
		dmg := v.species.AttackDmg
		if hurt.HP > dmg {
			if err := t.Tx.SetHP(hurt.ID, hurt.HP-dmg); err != nil {
				return "", err
			}
			return v.title + " " + v.species.HitMsg + ", for " + strconv.Itoa(dmg) + " hp damage.", nil
		}
		if err := t.Tx.SetHP(hurt.ID, 0); err != nil {
			return "", err
		}
		if _, err := t.Tx.ChangeAccountStat(hurt.ID, store.AccountDeaths, 1); err != nil {
			return "", err
		}
		return v.title + " " + v.species.HitMsg + ", knocking $ACTOR out!", nil
	case data.ResponseFlee:
		moved, err := t.moveAnimal(v.animal, v.species)
		if err != nil || !moved {
			return "", err
		}
		return v.title + " flees the area.", nil
	}
	return "", nil
}

// directions are the eight compass points, in the order random_dir drew
// from.
//
// Ruby: directions and random_dir.
var directions = [...]string{"N", "NW", "W", "SW", "S", "SE", "E", "NE"}

// moveAnimal moves an animal one tile in a random direction, if within
// eight tries it finds one whose terrain the animal can live on. It
// reports whether the animal moved.
//
// Ruby: move_animal and habitats.
func (t *Turn) moveAnimal(a store.Animal, species *data.Animal) (bool, error) {
	if species.Immobile {
		return false, nil
	}
	for range 8 {
		dx, dy, _, _ := DirToOffset(directions[t.Rand.IntN(len(directions))])
		dest, err := t.Tx.Tile(a.X+dx, a.Y+dy)
		if err != nil {
			return false, err
		}
		if class := t.Terrain(dest).Class; class != "" && slices.Contains(species.Habitats, class) {
			a.X, a.Y = dest.X, dest.Y
			return true, t.Tx.UpdateAnimal(a)
		}
	}
	return false, nil
}

// takeLoot gives a player what the carcass of an animal yields, and
// returns its description.
//
// Ruby: the Animal branch of a kill in attack.
func (t *Turn) takeLoot(userID int, species *data.Animal) (string, error) {
	var parts []string
	for _, item := range t.itemsByID(species.Loot) {
		amount := species.Loot[item.Key]
		if _, err := t.Tx.ChangeInventory(userID, item.ID, amount); err != nil {
			return "", err
		}
		parts = append(parts, DescribeItems(amount, item, true, " "))
	}
	return DescribeList(parts), nil
}

// transferFrags moves half the loser's frags, rounded up, to the winner of
// a fight, and returns the sentence that tells the winner so, or "".
//
// Ruby: transfer_frags.
func (t *Turn) transferFrags(winnerID, loserID int) (string, error) {
	loser, err := t.Tx.AccountByID(loserID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	frags := (loser.Frags + 1) / 2
	if frags == 0 {
		return "", nil
	}
	if _, err := t.Tx.ChangeAccountStat(winnerID, store.AccountFrags, frags); err != nil {
		return "", err
	}
	if _, err := t.Tx.ChangeAccountStat(loserID, store.AccountFrags, -frags); err != nil {
		return "", err
	}
	return Capitalize(DescribeNumber(frags)) + " of their frags were transferred to you.", nil
}

// breakAttempt may break an item a player has just used: the chance in a
// hundred is the item's break_odds. It returns what to tell the player,
// or "".
//
// Ruby: break_attempt, for one item.
func (t *Turn) breakAttempt(userID int, item *data.Item) (string, error) {
	if t.Rand.IntN(100) >= item.BreakOdds {
		return "", nil
	}
	if _, err := t.Tx.ChangeInventory(userID, item.ID, -1); err != nil {
		return "", err
	}
	return "Your cherished " + item.Name + " breaks! You throw away the useless pieces in disgust.", nil
}
