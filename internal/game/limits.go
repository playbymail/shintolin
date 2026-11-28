// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import "github.com/playbymail/shintolin/internal/store"

// MaxIPHits is the number of game requests one address may make in a day.
// Past it, players at that address cannot act until the daily tick.
//
// Ruby: the literal 330 in can_act? and msg_tired.
const MaxIPHits = 330

// IPHit counts one game request by user from the address ip and returns the
// address's total for the day. A player who has donated is exempt: nothing
// is counted and the total is 0.
//
// Ruby: ip_hit.
func IPHit(tx *store.Tx, user *store.User, ip string) (int, error) {
	if user.Donated {
		return 0, nil
	}
	return tx.IPHit(ip, user.ID)
}

// OverIPLimit reports whether a day's total of hits is past the limit.
//
// Ruby: the $ip_hits half of can_act?, and the test in msg_tired.
func OverIPLimit(hits int) bool {
	return hits > MaxIPHits
}
