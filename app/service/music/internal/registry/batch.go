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

// Albums returns the albums of ids in their order, without asking the
// engine; an id the registry does not have is left out.
func (r *Registry) Albums(ctx context.Context, ids []int64) ([]*Album, error) {
	return batch(ctx, r, "albums", "SELECT "+albumColumns, ids, scanAlbum, func(a *Album) int64 { return a.ID })
}

// Artists returns the artists of ids as Albums does the albums.
func (r *Registry) Artists(ctx context.Context, ids []int64) ([]*Artist, error) {
	return batch(ctx, r, "artists", "SELECT "+artistColumns, ids, scanArtist, func(a *Artist) int64 { return a.ID })
}

// batch reads the rows of ids with query, which ends with its table, and
// returns them in the order of ids.
func batch[T any](ctx context.Context, r *Registry, what, query string, ids []int64, scan func(func(...any) error) (*T, error), id func(*T) int64) ([]*T, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, len(ids))
	for i, v := range ids {
		args[i] = v
	}
	rows, err := r.db.QueryContext(ctx, query+" WHERE id IN ("+placeholders(len(ids))+")", args...) //nolint:gosec // only placeholders are joined into the query
	if err != nil {
		return nil, fmt.Errorf("registry: %s: %w", what, err)
	}
	defer rows.Close()
	byID := make(map[int64]*T, len(ids))
	for rows.Next() {
		v, err := scan(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("registry: %s: %w", what, err)
		}
		byID[id(v)] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: %s: %w", what, err)
	}
	out := make([]*T, 0, len(byID))
	for _, k := range ids {
		if v, ok := byID[k]; ok {
			out = append(out, v)
			delete(byID, k)
		}
	}
	return out, nil
}
