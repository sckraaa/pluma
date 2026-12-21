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

// Package identity decides when two records of the catalog are one track,
// one album or one artist (ADR 0077 §4). The engine names a song by a hash
// of what it saw (the video, the names, the length), so one song reaches the
// registry under several engine ids: from a search, from its album, from an
// artist's top songs. The registry keeps one track for them:
//
//   - by ISRC, when the engine gives one: one recording, one code;
//   - else by the key "artist|title|version" of the normalized names, where
//     the version (live, remix, acoustic, karaoke, instrumental) makes a
//     different track of the same song, and two records of one key are one
//     track when their lengths differ by at most DurationTolerance seconds.
//
// Normalization folds case, ё into е, punctuation, brackets, accents and
// Cyrillic into Latin letters, so "Кино — Группа крови" and "Kino - Gruppa
// krovi" meet on one key. The same normalization makes the search key of the
// registry.
package identity

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// DurationTolerance is how far, in seconds, the lengths of two records of
// one key may be apart for them to be one track: two uploads of a song
// differ by the silence at their ends (the measured YouTube files against
// the catalog differ by at most 3.3 s, music-prototype
// eval/youtube/summary.md, "Треки").
const DurationTolerance = 3

// Version tells apart the takes of a song that are different tracks.
type Version string

const (
	VersionNone         Version = ""
	VersionLive         Version = "live"
	VersionRemix        Version = "remix"
	VersionAcoustic     Version = "acoustic"
	VersionKaraoke      Version = "karaoke"
	VersionInstrumental Version = "instrumental"
)

// translit spells Cyrillic letters in Latin ones: one scheme, close to the
// common spellings of names (Цой tsoy, Жуков zhukov). Ё is е (ADR 0077 §4);
// the hard and the soft sign are dropped. Ukrainian, Belarusian and Kazakh
// letters are included.
var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
	'і': "i", 'ї': "yi", 'є': "ye", 'ґ': "g", 'ў': "u",
	'ә': "a", 'ғ': "g", 'қ': "q", 'ң': "n", 'ө': "o", 'ұ': "u", 'ү': "u", 'һ': "h",
}

// Normalize is the comparable form of a name: lower case, Cyrillic in
// Latin letters, accents dropped, every run of anything but letters and
// digits one space, no space at the ends.
func Normalize(s string) string {
	s = strings.ToLower(norm.NFC.String(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if t, ok := translit[r]; ok {
			b.WriteString(t)
			continue
		}
		b.WriteRune(r)
	}
	// Accents of Latin letters (é, ö, ñ) go after the Cyrillic is spelled:
	// decomposing first would turn й into и and a combining breve.
	decomposed := norm.NFKD.String(b.String())
	b.Reset()
	space := true
	for _, r := range decomposed {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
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

// markers name the versions by the words of a title's decorations. A
// marker ending in * matches the words it starts (концерт* matches
// концертная), any other only the whole word ("live" is not "liverpool").
var markers = []struct {
	version Version
	words   []string
}{
	// The order is the priority when a title has several: a karaoke of a
	// live take is a karaoke.
	{VersionKaraoke, []string{"karaoke", "караоке", "минусовк*", "backing"}},
	{VersionInstrumental, []string{"instrumental", "инструментал*"}},
	{VersionRemix, []string{"remix*", "rmx", "ремикс*"}},
	{VersionAcoustic, []string{"acoustic", "unplugged", "акусти*"}},
	{VersionLive, []string{"live", "концерт*", "живьем", "живьём"}},
}

// decorationWords are words that make the part of a title after a dash a
// decoration ("Song - Remastered 2011", "Song - Live at Wembley") rather
// than part of the name ("Hey - Hey").
var decorationWords = []string{
	"remaster*", "version", "edit", "mix", "feat", "ft", "mono", "stereo",
	"верси*", "ремастер*", "микс",
}

// SplitTitle returns the core of a title, without its decorations
// (bracketed parts, a "feat." part, a decorated part after a dash), and the
// version its decorations name. The version counts only in decorations:
// "Live Forever" is not a live take, "Стыцамэн (Live)" is.
func SplitTitle(title string) (string, Version) {
	title = norm.NFC.String(title)
	var core strings.Builder
	var decorations []string
	depth := 0
	var current strings.Builder
	for _, r := range title {
		switch r {
		case '(', '[', '{':
			if depth == 0 {
				current.Reset()
			} else {
				current.WriteRune(r)
			}
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
				if depth == 0 {
					decorations = append(decorations, current.String())
					continue
				}
				current.WriteRune(r)
			}
		default:
			if depth > 0 {
				current.WriteRune(r)
			} else {
				core.WriteRune(r)
			}
		}
	}
	if depth > 0 {
		// An unclosed bracket: what follows it is a decoration too.
		decorations = append(decorations, current.String())
	}
	rest := core.String()
	if head, tail, ok := cutDash(rest); ok && isDecoration(tail) {
		rest = head
		decorations = append(decorations, tail)
	}
	rest = stripFeat(rest)
	return strings.TrimSpace(rest), versionOf(decorations)
}

// cutDash splits s at its first dash surrounded by spaces.
func cutDash(s string) (string, string, bool) {
	for _, sep := range []string{" - ", " – ", " — ", " ‒ "} {
		if i := strings.Index(s, sep); i >= 0 {
			return s[:i], s[i+len(sep):], true
		}
	}
	return s, "", false
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func hasWord(ws []string, markers []string) bool {
	for _, w := range ws {
		for _, m := range markers {
			if stem, ok := strings.CutSuffix(m, "*"); ok {
				if strings.HasPrefix(w, stem) {
					return true
				}
			} else if w == m {
				return true
			}
		}
	}
	return false
}

func isDecoration(s string) bool {
	ws := words(s)
	if hasWord(ws, decorationWords) {
		return true
	}
	for _, m := range markers {
		if hasWord(ws, m.words) {
			return true
		}
	}
	// A year alone: "Song - 2011".
	return len(ws) == 1 && len(ws[0]) == 4 && strings.Trim(ws[0], "0123456789") == ""
}

func versionOf(decorations []string) Version {
	var ws []string
	for _, d := range decorations {
		ws = append(ws, words(d)...)
	}
	for _, m := range markers {
		if hasWord(ws, m.words) {
			return m.version
		}
	}
	return VersionNone
}

// stripFeat cuts a "feat." part off a name: "Song feat. X", "A ft. B".
func stripFeat(s string) string {
	lower := strings.ToLower(s)
	for _, w := range []string{" feat. ", " feat ", " ft. ", " ft ", " featuring ", " при уч. ", " при участии "} {
		if i := strings.Index(lower, w); i >= 0 {
			return s[:i]
		}
	}
	return s
}

// Performer is the comparable form of a performer: without its "feat."
// guests, normalized.
func Performer(performer string) string {
	return Normalize(stripFeat(norm.NFC.String(performer) + " "))
}

// TrackKey is the identity key of a track without an ISRC.
func TrackKey(performer, title string) string {
	core, version := SplitTitle(title)
	return Performer(performer) + "|" + Normalize(core) + "|" + string(version)
}

// SameTrack reports whether two records of one key are one track by their
// lengths in seconds; an unknown length (0) matches any.
func SameTrack(a, b int32) bool {
	if a <= 0 || b <= 0 {
		return true
	}
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= DurationTolerance
}

// AlbumKey is the identity key of an album: its performer and its whole
// title, decorations included ("Это не любовь (Remake 2024)" is another
// album than "Это не любовь").
func AlbumKey(performer, title string) string {
	return Performer(performer) + "|" + Normalize(title)
}

// ArtistKey is the identity key of an artist: the normalized name. Two
// artists of one name are one artist of the registry.
func ArtistKey(name string) string {
	return Normalize(name)
}

// SearchKey is the search form of the words of a record: every part
// normalized and joined by a space.
func SearchKey(parts ...string) string {
	var b strings.Builder
	for _, p := range parts {
		n := Normalize(p)
		if n == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(n)
	}
	return b.String()
}

// ValidISRC returns code in its canonical form (upper case, no dashes) and
// whether it is an ISRC: two letters of the country, three letters or
// digits of the registrant, two digits of the year and five of the
// designation.
func ValidISRC(code string) (string, bool) {
	c := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	if len(c) != 12 {
		return "", false
	}
	for i := 0; i < 12; i++ {
		ch := c[i]
		letter := ch >= 'A' && ch <= 'Z'
		digit := ch >= '0' && ch <= '9'
		switch {
		case i < 2 && !letter:
			return "", false
		case i >= 2 && i < 5 && !letter && !digit:
			return "", false
		case i >= 5 && !digit:
			return "", false
		}
	}
	return c, true
}
