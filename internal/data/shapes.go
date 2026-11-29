// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package data

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
)

// Season is one of the four seasons, spelt as the Ruby symbols were.
type Season string

const (
	Spring Season = "Spring"
	Summer Season = "Summer"
	Autumn Season = "Autumn"
	Winter Season = "Winter"
)

// Seasons lists the seasons in calendar order.
var Seasons = [...]Season{Spring, Summer, Autumn, Winter}

// Valid reports whether s is one of the four seasons.
func (s Season) Valid() bool {
	return slices.Contains(Seasons[:], s)
}

// defaultKey is the member that holds the fallback value in the object form
// of BySkill and BySeason.
const defaultKey = "default"

// BySkill is a number that may depend on the skills a player has. In the
// JSON it is either a plain number or an object such as
//
//	{"default": 2, "spear1": 3, "spear3": 4}
//
// A plain number is stored as the default with no skills. An object without
// a "default" member has HasDefault false: deep water costs {"swimming": 4},
// so a player without swimming cannot enter it.
//
// It holds item accuracy and effect, and terrain AP cost. Which of the
// applicable values wins (the highest for a weapon, the lowest for an AP
// cost) is a rule, so it is decided in the game package.
type BySkill struct {
	Default    float64
	HasDefault bool
	// Skills maps a skill key to the value for a player with that skill.
	Skills map[string]float64
}

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (b *BySkill) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	*b = BySkill{}
	if dec.PeekKind() != '{' {
		if err := json.UnmarshalDecode(dec, &b.Default); err != nil {
			return err
		}
		b.HasDefault = true
		return nil
	}
	if err := json.UnmarshalDecode(dec, &b.Skills); err != nil {
		return err
	}
	if v, ok := b.Skills[defaultKey]; ok {
		b.Default, b.HasDefault = v, true
		delete(b.Skills, defaultKey)
	}
	return nil
}

// BySeason is a value that may depend on the season. In the JSON it is
// either a plain value or an object such as
//
//	{"default": 0, "Spring": 15, "Summer": 30}
//
// A plain value is stored as the default with no seasons.
type BySeason[T any] struct {
	Default    T
	HasDefault bool
	Seasons    map[Season]T
}

// For returns the value for season s, or the default when the season has no
// value of its own.
//
// Ruby: the choice by season in Tile#image and its like.
func (b BySeason[T]) For(s Season) T {
	if v, ok := b.Seasons[s]; ok {
		return v
	}
	return b.Default
}

// UnmarshalJSONFrom implements json.UnmarshalerFrom.
func (b *BySeason[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	*b = BySeason[T]{}
	if dec.PeekKind() != '{' {
		if err := json.UnmarshalDecode(dec, &b.Default); err != nil {
			return err
		}
		b.HasDefault = true
		return nil
	}
	var members map[string]T
	if err := json.UnmarshalDecode(dec, &members); err != nil {
		return err
	}
	for name, v := range members {
		if name == defaultKey {
			b.Default, b.HasDefault = v, true
			continue
		}
		if !Season(name).Valid() {
			return fmt.Errorf("%q is neither a season nor %q", name, defaultKey)
		}
		if b.Seasons == nil {
			b.Seasons = make(map[Season]T)
		}
		b.Seasons[Season(name)] = v
	}
	return nil
}
