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

package registry

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicquery"
)

// MaxSuggestionQuery bounds the text a suggestion is looked for by, in
// characters: a longer one is a search, not something being typed.
const MaxSuggestionQuery = 128

// Hint is a record of the registry somebody may be typing the name of.
type Hint struct {
	Kind musiclibrary.Kind
	ID   int64
	// Text is its name as a suggestion: "performer — title".
	Text string
}

// Hints returns at most limit completions of q from the registry alone,
// never the engine (ADR 0077 §3: suggestions as one types must not load it):
// artists by name, tracks and albums by the performer and the title. A record
// whose search key starts with q comes before one with a word that starts
// with it; artists before tracks before albums; shorter before longer.
func (r *Registry) Hints(ctx context.Context, q string, limit int) ([]Hint, error) {
	if len([]rune(q)) > MaxSuggestionQuery {
		q = string([]rune(q)[:MaxSuggestionQuery])
	}
	key := musicquery.SearchKey(q)
	if key == "" || limit <= 0 {
		return nil, nil
	}
	type candidate struct {
		Hint
		whole  bool // the search key starts with key
		order  int
		length int
	}
	var all []candidate
	// key is letters, digits and single spaces (musicquery.SearchKey): no
	// wildcard of LIKE can be in it.
	for order, t := range []struct {
		kind  musiclibrary.Kind
		query string
	}{
		{musiclibrary.Artist, "SELECT id, name, '', search_key FROM music_artists WHERE (%s)"},
		{musiclibrary.Track, "SELECT id, COALESCE(NULLIF(credits, ''), performer), title, search_key FROM music_tracks WHERE (%s)"},
		{musiclibrary.Album, "SELECT id, performer, title, search_key FROM music_albums WHERE (%s) AND engine_id NOT LIKE '" + UploadPrefix + "%%'"},
	} {
		err := r.matches(ctx, t.query, key, limit, func(id int64, performer, title, searchKey string) {
			text := performer
			if title != "" {
				text = performer + " — " + title
			}
			all = append(all, candidate{Hint: Hint{Kind: t.kind, ID: id, Text: text}, whole: strings.HasPrefix(searchKey, key), order: order, length: len(searchKey)})
		})
		if err != nil {
			return nil, err
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.whole != b.whole {
			return a.whole
		}
		if a.order != b.order {
			return a.order < b.order
		}
		return a.length < b.length
	})
	out := make([]Hint, 0, limit)
	seen := map[string]bool{}
	for _, c := range all {
		k := musicquery.Normalize(c.Text)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c.Hint)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// Suggestions returns the texts of Hints, for the clients that show text.
func (r *Registry) Suggestions(ctx context.Context, q string, limit int) ([]string, error) {
	hints, err := r.Hints(ctx, q, limit)
	if err != nil || len(hints) == 0 {
		return nil, err
	}
	out := make([]string, len(hints))
	for i, h := range hints {
		out[i] = h.Text
	}
	return out, nil
}

// matches calls add for at most limit rows of query whose search key
// starts with key or has a word that does, the shortest first.
func (r *Registry) matches(ctx context.Context, query, key string, limit int, add func(id int64, performer, title, searchKey string)) error {
	rows, err := r.db.QueryContext(ctx,
		fmt.Sprintf(query, "search_key LIKE CONCAT(?, '%') OR search_key LIKE CONCAT('% ', ?, '%')")+
			" ORDER BY CHAR_LENGTH(search_key), id LIMIT ?",
		key, key, limit)
	if err != nil {
		return fmt.Errorf("registry: suggestions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id                          int64
			performer, title, searchKey string
		)
		if err := rows.Scan(&id, &performer, &title, &searchKey); err != nil {
			return fmt.Errorf("registry: suggestions: %w", err)
		}
		add(id, performer, title, searchKey)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("registry: suggestions: %w", err)
	}
	return nil
}
