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
)

// rekeyBatch is how many records one step of UpdateSearchKeys reads.
const rekeyBatch = 1000

// UpdateSearchKeys writes the search keys that are not what
// musicquery.SearchKey makes of the names now: those of records registered
// by an older service, before its rules changed. SQL cannot make them, so
// the service does it at its start; when nothing changed it only reads the
// names. It returns how many it wrote, and may stop anywhere and run again.
func (r *Registry) UpdateSearchKeys(ctx context.Context) (int, error) {
	written := 0
	for _, t := range []struct{ table, names string }{
		{"music_artists", "name, ''"},
		{"music_albums", "performer, title"},
		{"music_tracks", "COALESCE(NULLIF(credits, ''), performer), title"},
	} {
		for after := int64(0); ; {
			last, stale, err := r.staleKeys(ctx, "SELECT id, search_key, "+t.names+" FROM "+t.table+" WHERE id > ? ORDER BY id LIMIT ?", after)
			if err != nil {
				return written, err
			}
			for id, key := range stale {
				if _, err := r.db.ExecContext(ctx, "UPDATE "+t.table+" SET search_key = ? WHERE id = ?", key, id); err != nil { //nolint:gosec // table is a constant above
					return written, fmt.Errorf("registry: the search key of %s %d: %w", t.table, id, err)
				}
				written++
			}
			if last == 0 {
				break
			}
			after = last
		}
	}
	return written, nil
}

// staleKeys reads the batch of records after the id after; it returns the
// last id of it, 0 when there are no more, and the right keys of those that
// have others.
func (r *Registry) staleKeys(ctx context.Context, query string, after int64) (int64, map[int64]string, error) {
	rows, err := r.db.QueryContext(ctx, query, after, rekeyBatch)
	if err != nil {
		return 0, nil, fmt.Errorf("registry: search keys: %w", err)
	}
	defer rows.Close()
	var last int64
	stale := map[int64]string{}
	for rows.Next() {
		var key, performer, title string
		if err := rows.Scan(&last, &key, &performer, &title); err != nil {
			return 0, nil, fmt.Errorf("registry: search keys: %w", err)
		}
		if want := searchKey(performer, title); want != key {
			stale[last] = want
		}
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("registry: search keys: %w", err)
	}
	return last, stale, nil
}
