// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package game

import "strings"

// Markov makes nonsense out of a text: paragraphs of the given number of
// words, each word one that somewhere in the text follows the word before
// it. A text with no words gives no paragraphs.
//
// Ruby: the Markov class of markov.cgi (Markov#initialize, which reads
// the text, and Markov#chain) with Array#rand_select. The word that ends the text is
// followed by nothing, and after it, as there, the chain starts again from
// any word. The Ruby picked its words from the keys of a hash, in whatever
// order that kept them; here they are in the order they first appear. An
// empty text crashed.
func Markov(rng *Rand, source string, paragraphs, words int) []string {
	text := strings.Fields(source)
	if len(text) == 0 {
		return nil
	}
	var keys []string
	next := make(map[string][]string)
	for i, word := range text {
		if _, seen := next[word]; !seen {
			keys = append(keys, word)
		}
		follower := "" // nothing follows the last word
		if i+1 < len(text) {
			follower = text[i+1]
		}
		next[word] = append(next[word], follower)
	}
	pick := func(from []string) string { return from[rng.IntN(len(from))] }

	out := make([]string, 0, paragraphs)
	for range paragraphs {
		last := pick(keys)
		chain := []string{last}
		for len(chain) < words {
			word := pick(next[last])
			if word == "" {
				word = pick(keys)
			}
			chain = append(chain, word)
			last = word
		}
		out = append(out, strings.Join(chain, " "))
	}
	return out
}
