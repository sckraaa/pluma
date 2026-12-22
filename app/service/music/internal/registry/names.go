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
	"database/sql"
	"errors"
	"fmt"
)

// Name is what a track is told by, without its cover.
type Name struct {
	ID                int64
	Title, Performer  string
	AlbumID, ArtistID int64
	// Genre is the genre of its album as the catalog names it, empty when it
	// names none or the album was not read from the engine (AlbumRead).
	Genre       string
	AlbumRead   bool
	Unavailable bool
}

// Names returns the names of the tracks of ids by id. It is for the work on
// long lists: it reads no cover.
func (r *Registry) Names(ctx context.Context, ids []int64) (map[int64]*Name, error) {
	const part = 1000
	out := make(map[int64]*Name, len(ids))
	for start := 0; start < len(ids); start += part {
		if err := r.names(ctx, ids[start:min(start+part, len(ids))], out); err != nil {
			return nil, fmt.Errorf("registry: names: %w", err)
		}
	}
	return out, nil
}

// names puts the names of the tracks of ids into out.
func (r *Registry) names(ctx context.Context, ids []int64, out map[int64]*Name) error {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.db.QueryContext(ctx,
		"SELECT t.id, t.title, t.performer, t.album_id, t.artist_id, COALESCE(a.genre, ''), COALESCE(a.loaded_at, 0) > 0, u.track_id IS NOT NULL"+ //nolint:gosec // only placeholders are joined into the query
			" FROM music_tracks t LEFT JOIN music_albums a ON a.id = t.album_id LEFT JOIN music_unavailable_tracks u ON u.track_id = t.id"+
			" WHERE t.id IN ("+placeholders(len(ids))+")", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		n := &Name{}
		if err := rows.Scan(&n.ID, &n.Title, &n.Performer, &n.AlbumID, &n.ArtistID, &n.Genre, &n.AlbumRead, &n.Unavailable); err != nil {
			return err
		}
		out[n.ID] = n
	}
	return rows.Err()
}

// ArtistEngineIDs returns the ids the engine knows the artist by, as
// TrackEngineIDs does a track's; found is false for an artist the registry
// does not have.
func (r *Registry) ArtistEngineIDs(ctx context.Context, id int64) (ids []string, found bool, err error) {
	var first string
	err = r.db.QueryRowContext(ctx, "SELECT engine_id FROM music_artists WHERE id = ?", id).Scan(&first)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("registry: artist %d: %w", id, err)
	}
	ids, err = r.engineIDs(ctx, kindArtist, id, first)
	return ids, true, err
}

// KnownTopTracks returns the top tracks of an artist as read before, without
// asking the engine.
func (r *Registry) KnownTopTracks(ctx context.Context, artistID int64) ([]*Track, error) {
	return r.listTracks(ctx, "music_artist_tracks", "artist_id", artistID)
}
