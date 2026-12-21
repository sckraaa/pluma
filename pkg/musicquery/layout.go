// Copyright 2026 The Pluma Authors
//  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package musicquery

import (
	"strings"
	"unicode"
)

// bigram_tables.go is generated from Russian prose (the project's ADRs and
// task briefs) and the public-domain word list of Webster's Second
// International Dictionary ("web2", /usr/share/dict/web2 on macOS), see
// gen_bigrams.go.
//go:generate go run gen_bigrams.go -ru ../../docs/adr -ru ../../docs/tasks -en $WORDLIST -o bigram_tables.go

// The keys of the standard Russian layout (ЙЦУКЕН) and of US QWERTY, key by
// key: "rbyj" typed with the wrong layout on is "кино", "кфвшщруфв" is
// "radiohead". The shifted punctuation keys give the capital letters on the
// Russian layout and are read as the lower-case ones.
const (
	qwertyKeys  = "qwertyuiop[]asdfghjkl;'zxcvbnm,.`{}:\"<>~"
	jcukenKeys  = "йцукенгшщзхъфывапролджэячсмитьбюёхъжэбюё"
	layoutPunct = "[];',.`{}:\"<>~"
)

var (
	qwertyToJcuken = map[rune]rune{}
	jcukenToQwerty = map[rune]rune{}
)

func init() {
	q, j := []rune(qwertyKeys), []rune(jcukenKeys)
	if len(q) != len(j) {
		panic("musicquery: keyboard tables differ in length")
	}
	for i := range q {
		qwertyToJcuken[q[i]] = j[i]
		if _, ok := jcukenToQwerty[j[i]]; !ok {
			jcukenToQwerty[j[i]] = q[i]
		}
	}
}

// SwapLayout retypes s as if the other keyboard layout had been on: a text in
// Latin letters becomes Cyrillic and a Cyrillic one becomes Latin, key by key,
// in lower case. ok is false when s has no letters or letters of both
// scripts.
func SwapLayout(s string) (swapped string, ok bool) {
	s = strings.ToLower(truncate(s))
	var table map[rune]rune
	switch ScriptOf(s) {
	case ScriptLatin:
		table = qwertyToJcuken
	case ScriptCyrillic:
		table = jcukenToQwerty
	default:
		return "", false
	}
	var b strings.Builder
	b.Grow(len(s) * 2)
	for _, r := range s {
		if t, found := table[r]; found {
			b.WriteRune(t)
			continue
		}
		b.WriteRune(r)
	}
	return b.String(), true
}

// Thresholds of WrongLayout, in natural log units per letter pair: the
// retyped text must read more likely than the typed one by layoutMargin, or
// by layoutSmallMargin when the typed text is itself very unlikely (below
// layoutUnlikely). A punctuation key inside a Latin word costs
// layoutPunctCost: on the Russian layout those keys are letters. The values
// were chosen on the names and queries of the evaluation set (see
// layout_test.go): every query of the set keeps its layout, and more than
// 95 % of the set's names typed with the wrong layout are recognized.
const (
	layoutMargin      = 0.5
	layoutSmallMargin = 0.1
	layoutUnlikely    = -3.9
	layoutPunctCost   = -8.0
)

// WrongLayout reports whether s reads as text typed with the wrong keyboard
// layout and returns it retyped. It compares how likely the letter pairs of s
// are in its own script (English and transliterated Russian for Latin,
// Russian for Cyrillic) with how likely those of the retyped text are in the
// other: "rbyj uheggf rhjdb" is far more likely as "кино группа крови". Short
// all-consonant abbreviations ("ddt", "lsp") read badly either way and may
// come out as wrong; the search tries the query as typed first, so such a
// mistake costs one more engine call only when the typed query finds nothing.
func WrongLayout(s string) (string, bool) {
	swapped, ok := SwapLayout(s)
	if !ok {
		return "", false
	}
	typed := strings.ToLower(truncate(s))
	var own, other float64
	if ScriptOf(typed) == ScriptLatin {
		own, other = latinLikelihood(typed), cyrillicLikelihood(swapped)
	} else {
		own, other = cyrillicLikelihood(typed), latinLikelihood(swapped)
	}
	gain := other - own
	if gain > layoutMargin || gain > layoutSmallMargin && own < layoutUnlikely {
		return swapped, true
	}
	return "", false
}

// latinLikelihood is the mean log likelihood of the letter pairs of the
// words of s under latinPairs, a word boundary counting as a letter. A
// punctuation key of the Russian layout next to a letter costs
// layoutPunctCost; apostrophes at the edges of a word are quotes and are
// skipped.
func latinLikelihood(s string) float64 {
	var sum float64
	n := 0
	for _, w := range strings.Fields(s) {
		w = strings.Trim(w, "'")
		syms := make([]int, 0, len(w)+2)
		letters := false
		syms = append(syms, 0)
		for _, r := range w {
			switch {
			case r >= 'a' && r <= 'z':
				syms = append(syms, int(r-'a')+1)
				letters = true
			case strings.ContainsRune(layoutPunct, r):
				syms = append(syms, -1)
			}
		}
		if !letters {
			continue
		}
		syms = append(syms, 0)
		for i := 1; i < len(syms); i++ {
			a, b := syms[i-1], syms[i]
			if a < 0 || b < 0 {
				sum += layoutPunctCost
			} else {
				sum += float64(latinPairs[a*latinSymbols+b]) / pairScale
			}
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// cyrillicLikelihood is latinLikelihood for Russian under cyrillicPairs;
// "ё" counts as "е" and runes other than Russian letters are skipped.
func cyrillicLikelihood(s string) float64 {
	var sum float64
	n := 0
	for _, w := range strings.Fields(s) {
		syms := make([]int, 0, len(w)+2)
		syms = append(syms, 0)
		for _, r := range w {
			if i := cyrillicIndex(unicode.ToLower(r)); i > 0 {
				syms = append(syms, i)
			}
		}
		if len(syms) == 1 {
			continue
		}
		syms = append(syms, 0)
		for i := 1; i < len(syms); i++ {
			sum += float64(cyrillicPairs[syms[i-1]*cyrillicSymbols+syms[i]]) / pairScale
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// cyrillicIndex is the symbol of a Russian letter in cyrillicPairs, from 1
// for "а" to 32 for "я", "ё" being "е"; 0 for any other rune.
func cyrillicIndex(r rune) int {
	if r == 'ё' {
		r = 'е'
	}
	if r >= 'а' && r <= 'я' {
		return int(r-'а') + 1
	}
	return 0
}

// The sizes of the pair tables: the letters and the word boundary (symbol 0).
const (
	latinSymbols    = 27
	cyrillicSymbols = 33
)
