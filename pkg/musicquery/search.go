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
	"context"
	"sort"
)

// Engine is the search of the engine as the music service reaches it: one
// call of search3 for one text, the rows in the engine's order. An error is
// a failed call (the engine is down, a timeout), not an empty answer.
type Engine interface {
	Search(ctx context.Context, text string) (Results, error)
}

// Answer is a query's answer: the rows of every variant tried, merged and
// ranked, best first in each list.
type Answer struct {
	// Query is the query as given.
	Query string
	// Tried are the variants the engine was asked, in order.
	Tried []Variant
	// Intent is the intent of the query (DetectIntent of the variants).
	Intent Intent
	// Top is the kind of row that answers the query best: what the "all"
	// tab shows first.
	Top Kind
	// Confident is set when the first row of Top answers every word of
	// the query and is not another version or an upload of the release.
	Confident bool
	Results
	// Named tells of each row, list by list in the same order, whether its
	// own names (the performer and the title, not the album) have every
	// word of the query, up to a typo or the word being typed. A row a
	// person has in their library goes first when it is named; one that
	// only came along ("Кукушка" for "Кино Группа крови") does not.
	Named struct{ Songs, Albums, Artists []bool }
	// Incomplete is the error of a variant that failed after an earlier
	// one had answered. The answer holds what the earlier ones found and
	// must not be cached; nil when every variant tried answered.
	Incomplete error
	// lone is set for a song by its title alone that nothing else in the
	// answer speaks for (ranked.lone).
	lone bool
}

// confidentCoverage is the share of the query's words the top row must carry
// to stop: one typo in a two-word query ("raidohead creep") still stops.
const confidentCoverage = 0.85

// Search asks the engine for the variants of query in order and stops at
// the first answer that is confident; the rows of all variants tried are
// ranked together. A song title in Latin letters that only a cover answers
// ("gruppa krovi") is not left there: the title in Cyrillic is asked for
// too, for the one who is covered may be found by it alone. The error of the first call is returned as it is (the
// engine cannot be reached); a later failure ends the search with what was
// found and is reported in Answer.Incomplete; a cancelled ctx returns its
// error. A query without letters or digits returns an empty answer and
// calls nothing.
func Search(ctx context.Context, e Engine, query string) (Answer, error) {
	variants := Variants(query)
	if len(variants) == 0 {
		return Answer{Query: query}, nil
	}
	var merged Results
	for i, v := range variants {
		res, err := e.Search(ctx, v.Text)
		if err != nil {
			if i == 0 || ctx.Err() != nil {
				return Answer{}, err
			}
			ans := Rank(query, variants[:i], merged)
			ans.Incomplete = err
			return ans, nil
		}
		merged.merge(res)
		ans := Rank(query, variants[:i+1], merged)
		if i == len(variants)-1 || ans.Confident && !onlyCovered(ans, v, variants[i+1]) {
			return ans, nil
		}
	}
	return Rank(query, variants, merged), nil
}

// onlyCovered reports whether ans to the variant v, a title in Latin
// letters, may be covers of a song that the next variant finds by its title
// in Cyrillic.
func onlyCovered(ans Answer, v, next Variant) bool {
	return ans.lone && next.Kind == VariantTranslit && ScriptOf(v.Text) == ScriptLatin
}

// Rank orders the rows of r for query, whose variants tried are tried, and
// decides the answer's top kind. The engine's order breaks ties.
func Rank(query string, tried []Variant, r Results) Answer {
	ans := Answer{Query: query, Tried: tried}
	forms := make([]queryForm, len(tried))
	for i, v := range tried {
		forms[i] = newQueryForm(v.Text)
		if DetectIntent(v.Text) == IntentAlbum {
			ans.Intent = IntentAlbum
		}
	}
	m := rank(forms, r)
	ans.lone = m.lone

	songOrder := order(m.songs)
	albumOrder := order(m.albums)
	artistOrder := order(m.artists)
	ans.Songs, ans.Named.Songs = arrange(r.Songs, m.songs, songOrder)
	ans.Albums, ans.Named.Albums = arrange(r.Albums, m.albums, albumOrder)
	ans.Artists, ans.Named.Artists = arrange(r.Artists, m.artists, artistOrder)

	var song, album, artist *match
	if len(songOrder) > 0 {
		song = &m.songs[songOrder[0]]
	}
	if len(albumOrder) > 0 {
		album = &m.albums[albumOrder[0]]
	}
	if len(artistOrder) > 0 {
		artist = &m.artists[artistOrder[0]]
	}
	exactSong := song != nil && full(song) && (song.artist || m.titleOnly)
	exactAlbum := album != nil && full(album) && album.artist
	exactArtist := artist != nil && artist.artist && artist.coverage == 1
	switch {
	case ans.Intent == IntentAlbum && album != nil && album.coverage >= 0.5:
		ans.Top = KindAlbum
		ans.Confident = exactAlbum
	case album != nil && album.another:
		// "The Dark Side of the Moon" is a band too, but the album of Pink
		// Floyd to whoever asks for it.
		ans.Top = KindAlbum
		ans.Confident = true
	case exactArtist && (song == nil || song.artist || !exactSong):
		// An artist's name; but "Yesterday" is the song when the artist
		// called "Yesterday" has no song in the answer.
		ans.Top = KindArtist
		ans.Confident = true
	case exactAlbum && (!exactSong || !song.artist || song.extra):
		// The album the query names, unless a song of the artist is
		// called exactly that: "Radiohead OK Computer", "MACAN I AM 2"
		// over its "I AM 2 (Intro)"; "Кино Группа крови" stays the song.
		ans.Top = KindAlbum
		ans.Confident = true
	default:
		ans.Top = KindSong
		ans.Confident = exactSong || song != nil && m.titleOnly && partialTitle(song)
	}
	return ans
}

// full reports a row that carries the query's words, all of its base name
// and no version or upload mark.
func full(m *match) bool {
	return m.coverage >= confidentCoverage && m.complete == 1 && m.penalty == 0
}

// partialTitle reports a row whose title has every word of a query that
// names only part of it ("Звезда по имени", "Smells like teen").
func partialTitle(m *match) bool {
	return m.coverage == 1 && m.complete >= 0.5 && m.penalty == 0
}

// arrange returns rows in order and which of them are named.
func arrange[T any](rows []T, ms []match, order []int) ([]T, []bool) {
	out, named := make([]T, len(order)), make([]bool, len(order))
	for i, j := range order {
		out[i], named[i] = rows[j], ms[j].named
	}
	return out, named
}

// order returns the indexes of ms by score, best first; equal scores keep
// the engine's order.
func order(ms []match) []int {
	idx := make([]int, len(ms))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return ms[idx[a]].score > ms[idx[b]].score })
	return idx
}
