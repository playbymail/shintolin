// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

// IPHit counts one request from an address and returns the address's
// total since the last reset. userID is recorded the first time an address
// is seen; it is 0 for a request from nobody in particular.
//
// Ruby: the database half of ip_hit. Exempting donors, and the limit
// itself, are rules.
func (tx *Tx) IPHit(ip string, userID int) (int, error) {
	err := tx.exec(`INSERT INTO ips (ip, hits, user_id) VALUES (?, 1, ?)
		ON CONFLICT (ip) DO UPDATE SET hits = hits + 1`, ip, userID)
	if err != nil {
		return 0, err
	}
	hits, _, err := tx.queryInt("SELECT hits FROM ips WHERE ip = ?", ip)
	return hits, err
}

// ResetIPHits sets every address's count back to zero.
//
// Ruby: tick_restore_ip.
func (tx *Tx) ResetIPHits() error {
	return tx.exec("UPDATE ips SET hits = 0")
}
