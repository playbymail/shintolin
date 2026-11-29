// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import (
	"math"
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

// Float64 returns a random number from 0 up to but not including 1.
//
// Ruby: rand with no argument.
func (r *Rand) Float64() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rng.Float64()
}

// ToInt rounds x to a whole number at random, so that the average is x:
// 1.4 becomes 1 six times in ten and 2 the other four.
//
// Ruby: rand_to_i.
func (r *Rand) ToInt(x float64) int {
	floor := math.Floor(x)
	if r.Float64() < x-floor {
		return int(floor) + 1
	}
	return int(floor)
}

// Select picks one of the options at random and returns its index. Each
// chance is out of denom, so the chances may add up to less than denom and
// then the result may be no option at all: ok is false. With a denom of 0
// the chances are out of their own total.
//
// Ruby: random_select, with sum_coll for the total. That walked a hash, whose order in Ruby 1.8 was
// arbitrary; here the options are tried in the order given.
func (r *Rand) Select(chances []float64, denom float64) (index int, ok bool) {
	if denom == 0 {
		for _, c := range chances {
			denom += c
		}
	}
	rnd := r.Float64() * denom
	for i, c := range chances {
		if c > rnd {
			return i, true
		}
		rnd -= c
	}
	return 0, false
}

// Binomial returns how many of a number of trials succeed, when each
// succeeds with the given probability.
//
// Ruby: Math.binomial, which also rolled once for each trial.
func (r *Rand) Binomial(trials int, probability float64) int {
	successes := 0
	for range trials {
		if r.Float64() < probability {
			successes++
		}
	}
	return successes
}
