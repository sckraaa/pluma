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

// trackColumns are the columns scanTracks reads: a track with the title and
// the cover of its album.
const trackColumns = "t.id, t.title, COALESCE(NULLIF(t.credits, ''), t.performer), t.credits_checked_at, t.duration, t.album_id, t.artist_id, t.explicit," +
	" COALESCE(a.title, ''), COALESCE(a.engine_id, ''), COALESCE(a.cover_state, 0), a.cover_photo, COALESCE(a.cover_checked_at, 0), u.track_id IS NOT NULL, COALESCE(w.state, 0) > 0, COALESCE(v.state, 0) > 0" +
	" FROM music_tracks t LEFT JOIN music_albums a ON a.id = t.album_id" +
	" LEFT JOIN music_unavailable_tracks u ON u.track_id = t.id" +
	" LEFT JOIN music_lyrics w ON w.track_id = t.id" +
	" LEFT JOIN music_clips v ON v.track_id = t.id"

// scanTracks reads the rows of trackColumns; the tracks of one album share
// one Cover.
func scanTracks(rows *sql.Rows) (map[int64]*Track, []*Track, error) {
	defer rows.Close()
	byID := map[int64]*Track{}
	var list []*Track
	covers := map[int64]*Cover{}
	for rows.Next() {
		t := &Track{}
		var (
			engineID  string
			state     int
			photo     []byte
			checkedAt int64
			credited  int64
		)
		if err := rows.Scan(&t.ID, &t.Title, &t.Performer, &credited, &t.Duration, &t.AlbumID, &t.ArtistID, &t.Explicit,
			&t.Album, &engineID, &state, &photo, &checkedAt, &t.Unavailable, &t.HasLyrics, &t.HasClip); err != nil {
			return nil, nil, fmt.Errorf("registry: tracks: %w", err)
		}
		t.creditsDue = credited == 0
		if t.AlbumID != 0 && t.Album != "" {
			c, ok := covers[t.AlbumID]
			if !ok {
				c = &Cover{kind: kindAlbum, id: t.AlbumID, engineID: engineID, state: state, checkedAt: checkedAt}
				if state == coverStored {
					c.Photo = photo
				}
				covers[t.AlbumID] = c
			}
			t.Cover = c
		} else {
			t.AlbumID, t.Album = 0, ""
		}
		byID[t.ID] = t
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("registry: tracks: %w", err)
	}
	return byID, list, nil
}

// Tracks returns the tracks of ids in their order; an id the registry does
// not have is left out, a repeated one answered once.
func (r *Registry) Tracks(ctx context.Context, ids []int64) ([]*Track, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.db.QueryContext(ctx, "SELECT "+trackColumns+" WHERE t.id IN ("+placeholders(len(ids))+")", args...) //nolint:gosec // only placeholders are joined into the query
	if err != nil {
		return nil, fmt.Errorf("registry: tracks: %w", err)
	}
	byID, list, err := scanTracks(rows)
	if err != nil {
		return nil, err
	}
	r.credit(list)
	out := make([]*Track, 0, len(byID))
	seen := map[int64]bool{}
	for _, id := range ids {
		if t, ok := byID[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// listTracks returns the tracks of a list table (music_album_tracks,
// music_artist_tracks) in its order.
func (r *Registry) listTracks(ctx context.Context, table, owner string, id int64) ([]*Track, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+trackColumns+" JOIN "+table+" l ON l.track_id = t.id WHERE l."+owner+" = ? ORDER BY l.position", id) //nolint:gosec // table and owner are constants of this package
	if err != nil {
		return nil, fmt.Errorf("registry: tracks of %s %d: %w", owner, id, err)
	}
	_, list, err := scanTracks(rows)
	r.credit(list)
	return list, err
}

const albumColumns = "id, title, performer, artist_id, year, tracks_count, duration, engine_id, loaded_at, cover_state, cover_photo, cover_checked_at FROM music_albums"

func scanAlbum(scan func(...any) error) (*Album, error) {
	a := &Album{}
	c := &Cover{kind: kindAlbum}
	var photo []byte
	if err := scan(&a.ID, &a.Title, &a.Performer, &a.ArtistID, &a.Year, &a.TracksCount, &a.Duration, &a.engineID, &a.loadedAt,
		&c.state, &photo, &c.checkedAt); err != nil {
		return nil, err
	}
	c.id, c.engineID = a.ID, a.engineID
	if c.state == coverStored {
		c.Photo = photo
	}
	a.Cover = c
	return a, nil
}

// album returns the album of id, nil if the registry has none.
func (r *Registry) album(ctx context.Context, id int64) (*Album, error) {
	a, err := scanAlbum(r.db.QueryRowContext(ctx, "SELECT "+albumColumns+" WHERE id = ?", id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("registry: album %d: %w", id, err)
	}
	return a, nil
}

// artistAlbums returns the albums of an artist, the newest first.
func (r *Registry) artistAlbums(ctx context.Context, artistID int64) ([]*Album, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+albumColumns+" WHERE artist_id = ? ORDER BY year DESC, id DESC LIMIT ?", artistID, MaxArtistAlbums)
	if err != nil {
		return nil, fmt.Errorf("registry: albums of artist %d: %w", artistID, err)
	}
	defer rows.Close()
	var out []*Album
	for rows.Next() {
		a, err := scanAlbum(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("registry: albums of artist %d: %w", artistID, err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: albums of artist %d: %w", artistID, err)
	}
	return out, nil
}

// artistColumns: a cover that is not known to be of the artist themselves
// (cover_own 0: the engine gave it) is as good as not tried.
const artistColumns = "id, name, engine_id, loaded_at, IF(cover_own = 1, cover_state, 0), cover_photo, cover_checked_at FROM music_artists"

func scanArtist(scan func(...any) error) (*Artist, error) {
	a := &Artist{}
	c := &Cover{kind: kindArtist}
	var photo []byte
	if err := scan(&a.ID, &a.Name, &a.engineID, &a.loadedAt, &c.state, &photo, &c.checkedAt); err != nil {
		return nil, err
	}
	c.id, c.engineID = a.ID, a.engineID
	if c.state == coverStored {
		c.Photo = photo
	}
	a.Cover = c
	return a, nil
}

// artist returns the artist of id, nil if the registry has none.
func (r *Registry) artist(ctx context.Context, id int64) (*Artist, error) {
	a, err := scanArtist(r.db.QueryRowContext(ctx, "SELECT "+artistColumns+" WHERE id = ?", id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("registry: artist %d: %w", id, err)
	}
	return a, nil
}

// engineIDs returns the ids the engine gave an item, the one it is asked
// by first.
func (r *Registry) engineIDs(ctx context.Context, kind int, id int64, first string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT engine_id FROM music_engine_refs WHERE kind = ? AND item_id = ?", kind, id)
	if err != nil {
		return nil, fmt.Errorf("registry: engine ids: %w", err)
	}
	defer rows.Close()
	var out []string
	if first != "" {
		out = append(out, first)
	}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, fmt.Errorf("registry: engine ids: %w", err)
		}
		if e != first {
			out = append(out, e)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: engine ids: %w", err)
	}
	return out, nil
}
