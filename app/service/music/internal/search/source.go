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

package search

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/pkg/musicquery"
)

// source is what musicquery asks for the variants of one query: the engine,
// and the registry for what the engine did not name.
type source struct {
	s *Searcher
	// user is whose library the registry is asked for, 0 for all it has;
	// limit bounds its records of a kind.
	user  int64
	limit int
	// engineErr is why the engine is not asked any more.
	engineErr error
	// asked are the words the registry was asked for: the variants of a
	// query often have the same.
	asked map[string]bool
	// The rows of the engine by their ids, and the names of all the rows of
	// the engine (nameOf).
	songs   map[string]*engine.Song
	albums  map[string]*engine.Album
	artists map[string]*engine.Artist
	names   map[string]bool
}

func newSource(s *Searcher, user int64, limit int) *source {
	return &source{
		s: s, user: user, limit: limit, asked: map[string]bool{}, names: map[string]bool{},
		songs: map[string]*engine.Song{}, albums: map[string]*engine.Album{}, artists: map[string]*engine.Artist{},
	}
}

// ours marks the ID of a row of the registry, before its number: the ids of
// the engine are letters and digits.
const ours = "#"

// nameOf is by what a record of the registry is taken for one the engine
// has just named, before that one has an id of the registry: a record must
// not count twice in the ranking.
func nameOf(kind string, names ...string) string {
	for _, n := range names {
		kind += "|" + musicquery.SearchKey(n)
	}
	return kind
}

// Search returns the rows for text (musicquery.Engine). A failure of the
// engine is kept in engineErr and is no error here.
func (q *source) Search(ctx context.Context, text string) (musicquery.Results, error) {
	var out musicquery.Results
	if q.engineErr == nil {
		rows, err := q.s.rows(ctx, text)
		if err != nil {
			q.engineErr = err
		} else {
			q.take(rows, &out)
		}
	}
	return out, q.known(ctx, text, &out)
}

// take adds the rows of the engine to out; one without an id could not be
// played or opened.
func (q *source) take(rows *engine.SearchResult, out *musicquery.Results) {
	for i := range rows.Songs {
		if r := &rows.Songs[i]; r.ID != "" {
			q.songs[r.ID] = r
			q.names[nameOf("song", r.Artist, r.Title)] = true
			out.Songs = append(out.Songs, musicquery.Song{ID: r.ID, Title: r.Title, Artist: r.Artist, Album: r.Album, Duration: int(r.Duration)})
		}
	}
	for i := range rows.Albums {
		if r := &rows.Albums[i]; r.ID != "" {
			q.albums[r.ID] = r
			q.names[nameOf("album", r.Artist, r.Name)] = true
			out.Albums = append(out.Albums, musicquery.Album{ID: r.ID, Name: r.Name, Artist: r.Artist, SongCount: int(r.SongCount), Year: int(r.Year)})
		}
	}
	for i := range rows.Artists {
		if r := &rows.Artists[i]; r.ID != "" {
			q.artists[r.ID] = r
			q.names[nameOf("artist", r.Name)] = true
			out.Artists = append(out.Artists, musicquery.Artist{ID: r.ID, Name: r.Name})
		}
	}
}

// known adds to out the records of the registry with the words of text that
// the engine did not name.
func (q *source) known(ctx context.Context, text string, out *musicquery.Results) error {
	words := musicquery.KeyWords(text)
	key := strings.Join(words, " ")
	if q.asked[key] {
		return nil
	}
	q.asked[key] = true
	rows, err := q.s.catalog.Search(ctx, words, q.user, q.limit)
	if err != nil {
		return err
	}
	for _, r := range rows.Songs {
		// The registry names everybody a song is by, the engine the main
		// one.
		main, _, _ := strings.Cut(r.Artist, ", ")
		if !q.names[nameOf("song", r.Artist, r.Title)] && !q.names[nameOf("song", main, r.Title)] {
			r.ID = ours + r.ID
			out.Songs = append(out.Songs, r)
		}
	}
	for _, r := range rows.Albums {
		if !q.names[nameOf("album", r.Artist, r.Name)] {
			r.ID = ours + r.ID
			out.Albums = append(out.Albums, r)
		}
	}
	for _, r := range rows.Artists {
		if !q.names[nameOf("artist", r.Name)] {
			r.ID = ours + r.ID
			out.Artists = append(out.Artists, r)
		}
	}
	return nil
}

// answer registers the rows of the engine and returns the answer with the
// ids of the registry. They are registered in the order of the ranking: a
// record keeps the names it is first registered with, and of two spellings
// the better row has the right one.
func (q *source) answer(ctx context.Context, a musicquery.Answer) (*Answer, error) {
	var res engine.SearchResult
	for _, r := range a.Songs {
		if s := q.songs[r.ID]; s != nil {
			res.Songs = append(res.Songs, *s)
		}
	}
	for _, r := range a.Albums {
		if s := q.albums[r.ID]; s != nil {
			res.Albums = append(res.Albums, *s)
		}
	}
	for _, r := range a.Artists {
		if s := q.artists[r.ID]; s != nil {
			res.Artists = append(res.Artists, *s)
		}
	}
	tracks, albums, artists, err := q.s.catalog.RegisterSearch(ctx, &res)
	if err != nil {
		return nil, err
	}
	return answerOf(a, tracks, albums, artists)
}

// answerOf gives the ranked rows their ids: tracks, albums and artists are
// those of the rows of the engine, in their order.
func answerOf(a musicquery.Answer, tracks, albums, artists []int64) (*Answer, error) {
	out := &Answer{}
	var ids [3][]string
	for _, r := range a.Songs {
		ids[0] = append(ids[0], r.ID)
	}
	for _, r := range a.Albums {
		ids[1] = append(ids[1], r.ID)
	}
	for _, r := range a.Artists {
		ids[2] = append(ids[2], r.ID)
	}
	var err error
	if out.Tracks, err = rowsOf(ids[0], a.Named.Songs, tracks); err != nil {
		return nil, err
	}
	if out.Albums, err = rowsOf(ids[1], a.Named.Albums, albums); err != nil {
		return nil, err
	}
	if out.Artists, err = rowsOf(ids[2], a.Named.Artists, artists); err != nil {
		return nil, err
	}
	return out, nil
}

// rowsOf returns the rows of one kind: the number in the ID of a row of the
// registry, the next of registered for one of the engine. An item that two
// rows came to is where the first of them is.
func rowsOf(ids []string, named []bool, registered []int64) ([]Row, error) {
	var out []Row
	at := map[int64]int{}
	for i, s := range ids {
		var id int64
		if number, ok := strings.CutPrefix(s, ours); ok {
			var err error
			if id, err = strconv.ParseInt(number, 10, 64); err != nil {
				return nil, fmt.Errorf("search: a row of the registry: %w", err)
			}
		} else {
			id, registered = registered[0], registered[1:]
		}
		if id == 0 {
			continue // a row without a name
		}
		if j, ok := at[id]; ok {
			out[j].Named = out[j].Named || named[i]
			continue
		}
		at[id] = len(out)
		out = append(out, Row{ID: id, Named: named[i]})
	}
	return out, nil
}
