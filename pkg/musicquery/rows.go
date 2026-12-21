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
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Song is a song row of the engine's search answer (search3 "song").
type Song struct {
	ID     string
	Title  string
	Artist string
	Album  string
	// Duration is in seconds, 0 when unknown.
	Duration int
}

// Album is an album row of the engine's search answer (search3 "album").
type Album struct {
	ID     string
	Name   string
	Artist string
	// SongCount and Year are 0 when unknown.
	SongCount int
	Year      int
}

// Artist is an artist row of the engine's search answer (search3 "artist").
type Artist struct {
	ID   string
	Name string
}

// Results are the rows of one engine search, each list in the engine's
// order, or the rows of several searches merged.
type Results struct {
	Songs   []Song
	Albums  []Album
	Artists []Artist
}

// merge appends the rows of r that dst does not have yet: the same ID, or,
// for a row without one, the same artist and name.
func (dst *Results) merge(r Results) {
	songs := make(map[string]bool, len(dst.Songs))
	for _, s := range dst.Songs {
		songs[songKey(s)] = true
	}
	for _, s := range r.Songs {
		if k := songKey(s); !songs[k] {
			songs[k] = true
			dst.Songs = append(dst.Songs, s)
		}
	}
	albums := make(map[string]bool, len(dst.Albums))
	for _, a := range dst.Albums {
		albums[albumKey(a)] = true
	}
	for _, a := range r.Albums {
		if k := albumKey(a); !albums[k] {
			albums[k] = true
			dst.Albums = append(dst.Albums, a)
		}
	}
	artists := make(map[string]bool, len(dst.Artists))
	for _, a := range dst.Artists {
		artists[artistKey(a)] = true
	}
	for _, a := range r.Artists {
		if k := artistKey(a); !artists[k] {
			artists[k] = true
			dst.Artists = append(dst.Artists, a)
		}
	}
}

func songKey(s Song) string {
	if s.ID != "" {
		return "i\x00" + s.ID
	}
	return "n\x00" + Normalize(s.Artist) + "\x00" + Normalize(s.Title) + "\x00" + Normalize(s.Album)
}

func albumKey(a Album) string {
	if a.ID != "" {
		return "i\x00" + a.ID
	}
	return "n\x00" + Normalize(a.Artist) + "\x00" + Normalize(a.Name)
}

func artistKey(a Artist) string {
	if a.ID != "" {
		return "i\x00" + a.ID
	}
	return "n\x00" + Normalize(a.Name)
}

// row is a song or an album as the ranking sees it: everything in key
// tokens (SearchKey), the versions in normalized words.
type row struct {
	// credits are the artists credited, each as key tokens: the whole
	// credit, each name of a joint credit ("Би-2 и Чичерина"), a name in
	// brackets ("Молчат дома (Molchat doma)") and, for a numbered upload
	// ("003_Kino"), the name without the number.
	credits [][]string
	// creditSpellings are the credits normalized but not folded into
	// keys, one for each credit: "zемфира" and "земфира" share a key.
	creditSpellings []string
	// full is the whole title or album name; base is the name without
	// brackets and without a " - " tail.
	full, base []string
	// album is the album of a song; nil for an album.
	album []string
	// title, inAlbum and inArtist are the versions named by the title or
	// name, by the album of a song and by the credit ("Karaoke Hits").
	title, inAlbum, inArtist version
	// spelling is the base name normalized but not folded into keys:
	// "хочеш" and "хочешь" share a key and differ here.
	spelling string
	// numbered is an artist or a title starting with a track or upload
	// number ("003_Kino", "06_Прогулки по воде"); slug a title written as
	// one hyphenated word ("Lana-Del-Rey-Summertime-Sadness").
	numbered, slug bool
}

var (
	bracketed   = regexp.MustCompile(`[\(\[\{]([^\(\)\[\]\{\}]*)[\)\]\}]`)
	creditSplit = regexp.MustCompile(`(?i)\s*(?:,|;|&|/|\+|×|\bfeat\b\.?|\bft\b\.?|\bfeaturing\b|\bvs\b\.?)\s*`)
	tailSplit   = regexp.MustCompile(`\s+[-–—]\s+|\s*//\s*|\s+/\s+`)
)

// creditWords join two names in one credit ("Artik & Asti", "Би-2 и
// Чичерина"), compared as normalized words.
var creditWords = map[string]bool{"и": true, "and": true, "x": true, "with": true, "feat": true, "ft": true, "vs": true}

func newSongRow(s Song) row {
	r := row{album: keyTokens(s.Album), inAlbum: versionsOf(Tokens(s.Album))}
	r.credits, r.creditSpellings, r.numbered, r.inArtist = parseCredits(s.Artist)
	r.parseName(s.Title)
	return r
}

func newAlbumRow(a Album) row {
	var r row
	r.credits, r.creditSpellings, r.numbered, r.inArtist = parseCredits(a.Artist)
	r.parseName(a.Name)
	return r
}

func keysOf(words []string) []string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		if k := keyWord(w); k != "" {
			out = append(out, k)
		}
	}
	return out
}

func parseCredits(raw string) (credits [][]string, spellings []string, numbered bool, v version) {
	v = versionsOf(Tokens(raw)) & versionCover
	seen := map[string]bool{}
	add := func(words []string) {
		k := keysOf(words)
		if len(k) == 0 {
			return
		}
		j := strings.Join(k, " ")
		if !seen[j] {
			seen[j] = true
			credits = append(credits, k)
			spellings = append(spellings, strings.Join(words, " "))
		}
	}
	names := []string{bracketed.ReplaceAllString(raw, " ")}
	for _, m := range bracketed.FindAllStringSubmatch(raw, -1) {
		names = append(names, m[1])
	}
	for i, name := range names {
		words := Tokens(name)
		if i == 0 && len(words) >= 2 && isUploadNumber(words[0]) {
			numbered = true
			words = words[1:]
		}
		add(words)
		for _, part := range creditSplit.Split(name, -1) {
			pw := Tokens(part)
			if i == 0 && len(pw) >= 2 && isUploadNumber(pw[0]) {
				pw = pw[1:]
			}
			add(pw)
			start := 0
			for j, w := range pw {
				if creditWords[w] {
					add(pw[start:j])
					start = j + 1
				}
			}
			if start > 0 {
				add(pw[start:])
			}
		}
	}
	return credits, spellings, numbered, v
}

// isUploadNumber reports a word that a file name of an upload starts with:
// a number with a leading zero ("003", "01") or letters ending in digits
// ("bra05"). A plain number is left alone: "50 Cent" and "21 Savage" are
// names.
func isUploadNumber(w string) bool {
	if w == "" {
		return false
	}
	letters, digits := 0, 0
	for _, r := range w {
		switch {
		case unicode.IsDigit(r):
			digits++
		case digits > 0:
			return false // a letter after the digits: "5утра", "22nd"
		default:
			letters++
		}
	}
	if digits == 0 {
		return false
	}
	return letters > 0 || w[0] == '0'
}

// parseName reads a title or an album name; the credits must be parsed.
func (r *row) parseName(raw string) {
	words := Tokens(raw)
	r.full = keysOf(words)
	r.title = versionsOf(words)
	if len(words) >= 2 && isUploadNumber(words[0]) {
		r.numbered = true
	}
	t := strings.TrimSpace(raw)
	r.slug = !strings.ContainsFunc(t, unicode.IsSpace) && strings.Count(t, "-")+strings.Count(t, "_") >= 2
	parts := tailSplit.Split(bracketed.ReplaceAllString(raw, " "), -1)
	base := parts[0]
	r.base = keyTokens(base)
	if len(parts) > 1 && hasCredit(r.credits, r.base) {
		base = parts[1]
		r.base = keyTokens(base)
	}
	r.spelling = Normalize(base)
	if len(r.base) == 0 {
		r.base = r.full
		r.spelling = Normalize(raw)
	}
}

// hasCredit reports whether one of the credits is exactly the tokens.
func hasCredit(credits [][]string, tokens []string) bool {
	for _, c := range credits {
		if slices.Equal(c, tokens) {
			return true
		}
	}
	return false
}
