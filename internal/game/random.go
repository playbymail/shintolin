// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"math/rand/v2"
	"sync"
)

// Rand is the game's source of random numbers. It is injected wherever the
// rules roll dice, so a test can fix the seed and get the same game every
// time. It is safe for use by several goroutines.
//
// Ruby: the calls to Kernel#rand throughout functions.rb.
type Rand struct {
	mu  sync.Mutex
	rng *rand.Rand
}

// NewRand returns a source seeded with the two values. The same seeds give
// the same sequence.
func NewRand(seed1, seed2 uint64) *Rand {
	return &Rand{rng: rand.New(rand.NewPCG(seed1, seed2))}
}

// NewRandomRand returns a source with an unpredictable seed.
func NewRandomRand() *Rand {
	return NewRand(rand.Uint64(), rand.Uint64())
}

// IntN returns a random integer from 0 up to but not including n.
//
// Ruby: rand(n) with an integer argument.
func (r *Rand) IntN(n int) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rng.IntN(n)
}
