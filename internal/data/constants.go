// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package data

// The game-wide limits, from the constants at the end of data.rb.
const (
	ImageFolder = "images/" // Image_Folder
	MaxHunger   = 12        // Max_Hunger
	APRecovery  = 3.0       // AP_Recovery: AP restored by the hourly tick
	MaxAP       = 100       // Max_AP
	MaxWeight   = 70        // Max_Weight: the most a player can carry
	MaxItems    = 1000      // Max_Items: the most of one item in one inventory
	MaxHP       = 50        // Max_HP
	MaxLevel    = 17        // Max_Level

	// SearchDmgChance is the chance that finding an item costs the tile one
	// hp (Search_Dmg_Chance).
	SearchDmgChance = 0.15
	// FoodRotChance is the chance that one food item rots in the daily tick
	// (Food_Rot_Chance).
	FoodRotChance = 0.04
)
