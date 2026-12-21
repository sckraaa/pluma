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
	// Incomplete is the error of a variant that failed after an earlier
	// one had answered. The answer holds what the earlier ones found and
	// must not be cached; nil when every variant tried answered.
	Incomplete error
}

// confidentCoverage is the share of the query's words the top row must carry
// to stop: one typo in a two-word query ("raidohead creep") still stops.
const confidentCoverage = 0.85

// Search asks the engine for the variants of query in order and stops at
// the first answer that is confident; the rows of all variants tried are
// ranked together. The error of the first call is returned as it is (the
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
		if ans.Confident || i == len(variants)-1 {
			return ans, nil
		}
	}
	return Rank(query, variants, merged), nil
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

	songOrder := order(m.songs)
	albumOrder := order(m.albums)
	artistOrder := order(m.artists)
	ans.Songs = make([]Song, len(songOrder))
	for i, j := range songOrder {
		ans.Songs[i] = r.Songs[j]
	}
	ans.Albums = make([]Album, len(albumOrder))
	for i, j := range albumOrder {
		ans.Albums[i] = r.Albums[j]
	}
	ans.Artists = make([]Artist, len(artistOrder))
	for i, j := range artistOrder {
		ans.Artists[i] = r.Artists[j]
	}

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
