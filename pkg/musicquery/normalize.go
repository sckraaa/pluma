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

// Package musicquery turns what a person types into the search of the Music
// section into queries for the engine and orders the engine's answer
// (ADR 0077 §5): normalization, a wrong keyboard layout, transliteration
// between Latin and Cyrillic, the variants of a query in the order they are
// tried, the "album" intent, the ranking of the rows the engine returns, and
// the keys under which answers are cached. It is plain Go and does no I/O
// itself: the engine is reached through the Engine interface.
package musicquery

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// MaxQueryRunes bounds the query that is processed: a longer one is cut at a
// rune boundary. Titles and names stay far below it; the bound only keeps a
// pasted text from costing more than a query.
const MaxQueryRunes = 200

// truncate cuts s to MaxQueryRunes runes.
func truncate(s string) string {
	if utf8.RuneCountInString(s) <= MaxQueryRunes {
		return s
	}
	n := 0
	for i := range s {
		if n == MaxQueryRunes {
			return s[:i]
		}
		n++
	}
	return s
}

// isApostrophe reports the marks that are dropped without leaving a space:
// "Guns N' Roses" is "guns n roses" and "osen'" (a soft sign written as an
// apostrophe) is "osen".
func isApostrophe(r rune) bool {
	switch r {
	case '\'', '\u2019', '\u2018', '\u02bc', '\u02bb', '`', '\u00b4':
		return true
	}
	return false
}

// Clean lower-cases s in its compatibility form, drops apostrophes, turns
// every other rune that is not a letter, a digit or a combining mark into a
// space and leaves single spaces between words. Letters keep their marks:
// "ё" and "й" stay, so a cleaned query can still be sent to a catalog.
func Clean(s string) string {
	s = norm.NFKC.String(truncate(s))
	var b strings.Builder
	b.Grow(len(s))
	space := true
	for _, r := range s {
		switch {
		case isApostrophe(r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r):
			b.WriteRune(unicode.ToLower(r))
			space = false
		default:
			if !space {
				b.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimSuffix(b.String(), " ")
}

// Normalize is Clean without marks on letters: "ё" is "е", "й" is "и",
// "ï" is "i". Two spellings that differ only in these are one text, as the
// people who type them mean.
func Normalize(s string) string {
	c := Clean(s)
	d := norm.NFD.String(c)
	var b strings.Builder
	b.Grow(len(d))
	for _, r := range d {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return norm.NFC.String(b.String())
}

// Tokens returns the words of Normalize(s).
func Tokens(s string) []string {
	return strings.Fields(Normalize(s))
}

// SearchKey is the form in which two writings of one name compare equal
// whatever the script: "kino gruppa krovi" and "Кино, Группа крови!" both
// give "kino gruppa krovi"; "tsoi", "tsoy", "coy" and "Цой" give "tsoi".
// Latin words are read as Russian transliteration (toCyrillic) and every
// word is then written in one Latin scheme without soft and hard signs
// (keyLatin), so the key forgives the spellings people actually use. It is
// the search_key of the registry (ADR 0077 §4). The identity of a track is
// another, stricter key (app/service/music/internal/identity): here "Eva" and
// "Ewa" meet, which helps a search and would make two artists one.
func SearchKey(s string) string {
	words := Tokens(s)
	for i, w := range words {
		words[i] = keyWord(w)
	}
	return strings.Join(words, " ")
}

// maxKeyWords bounds KeyWords: a query of more words is a pasted text, and
// what has its first ones is close enough to be ranked.
const maxKeyWords = 12

// KeyWords returns the words of text by which records are looked for in
// their search keys (Named): the words of SearchKey, each once, without
// those that only say that an album is meant, unless there are no others.
func KeyWords(text string) []string {
	var words, asking []string
	for _, w := range Tokens(text) {
		k := keyWord(w)
		switch {
		case k == "" || slices.Contains(words, k) || slices.Contains(asking, k):
		case albumWords[w]:
			asking = append(asking, k)
		default:
			words = append(words, k)
		}
	}
	if len(words) == 0 {
		words = asking
	}
	return words[:min(len(words), maxKeyWords)]
}

// Named reports whether each of words (KeyWords) starts a word of key, the
// SearchKey of a record.
func Named(key string, words []string) bool {
	for _, w := range words {
		if !strings.HasPrefix(key, w) && !strings.Contains(key, " "+w) {
			return false
		}
	}
	return len(words) > 0
}

// keyTokens is SearchKey split into words, without empty ones.
func keyTokens(s string) []string {
	return strings.Fields(SearchKey(s))
}

// keyWord is the key of one normalized word.
func keyWord(w string) string {
	return keyLatin(toCyrillic(w))
}

// Script is the writing system of a text, judged by its letters.
type Script int

const (
	// ScriptNone is a text without letters.
	ScriptNone Script = iota
	// ScriptLatin is a text whose letters are all Latin.
	ScriptLatin
	// ScriptCyrillic is a text whose letters are all Cyrillic.
	ScriptCyrillic
	// ScriptMixed is a text with letters of both or of other scripts.
	ScriptMixed
)

// ScriptOf returns the script of s.
func ScriptOf(s string) Script {
	latin, cyrillic, other := false, false, false
	for _, r := range s {
		switch {
		case !unicode.IsLetter(r):
		case unicode.Is(unicode.Latin, r):
			latin = true
		case unicode.Is(unicode.Cyrillic, r):
			cyrillic = true
		default:
			other = true
		}
	}
	switch {
	case other || latin && cyrillic:
		return ScriptMixed
	case latin:
		return ScriptLatin
	case cyrillic:
		return ScriptCyrillic
	}
	return ScriptNone
}
