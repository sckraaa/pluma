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

	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
)

// MaxSuggestionQuery bounds the text a suggestion is looked for by, in
// characters: a longer one is a search, not something being typed.
const MaxSuggestionQuery = 128

// Suggestions returns at most limit completions of q from the registry
// alone, never the engine (ADR 0077 §3: suggestions as one types must not
// load it): artists by name, tracks and albums as "performer — title".
// A record whose search key starts with q comes before one with a word
// that starts with it; artists before tracks before albums; shorter before
// longer.
func (r *Registry) Suggestions(ctx context.Context, q string, limit int) ([]string, error) {
	if len([]rune(q)) > MaxSuggestionQuery {
		q = string([]rune(q)[:MaxSuggestionQuery])
	}
	key := identity.Normalize(q)
	if key == "" || limit <= 0 {
		return nil, nil
	}
	type candidate struct {
		text   string
		whole  bool // the search key starts with key
		kind   int  // 0 artist, 1 track, 2 album
		length int
	}
	var all []candidate
	// key is letters, digits and single spaces (identity.Normalize): no
	// wildcard of LIKE can be in it.
	for kind, query := range []string{
		"SELECT name, '', search_key FROM music_artists",
		"SELECT performer, title, search_key FROM music_tracks",
		"SELECT performer, title, search_key FROM music_albums",
	} {
		err := r.matches(ctx, query, key, limit, func(performer, title, searchKey string) {
			text := performer
			if title != "" {
				text = performer + " — " + title
			}
			all = append(all, candidate{text: text, whole: strings.HasPrefix(searchKey, key), kind: kind, length: len(searchKey)})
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
		if a.kind != b.kind {
			return a.kind < b.kind
		}
		return a.length < b.length
	})
	out := make([]string, 0, limit)
	seen := map[string]bool{}
	for _, c := range all {
		k := identity.Normalize(c.text)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c.text)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// matches calls add for at most limit rows of query whose search key
// starts with key or has a word that does, the shortest first.
func (r *Registry) matches(ctx context.Context, query, key string, limit int, add func(performer, title, searchKey string)) error {
	rows, err := r.db.QueryContext(ctx,
		query+" WHERE search_key LIKE CONCAT(?, '%') OR search_key LIKE CONCAT('% ', ?, '%')"+
			" ORDER BY CHAR_LENGTH(search_key), id LIMIT ?",
		key, key, limit)
	if err != nil {
		return fmt.Errorf("registry: suggestions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var performer, title, searchKey string
		if err := rows.Scan(&performer, &title, &searchKey); err != nil {
			return fmt.Errorf("registry: suggestions: %w", err)
		}
		add(performer, title, searchKey)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("registry: suggestions: %w", err)
	}
	return nil
}
