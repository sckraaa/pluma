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

package musiclibrary

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// registryTables are the tables of the registry the items of a kind are in.
var registryTables = map[Kind]string{
	Track:  "music_tracks",
	Album:  "music_albums",
	Artist: "music_artists",
}

// Save puts a track, an album or an artist into the library of userID; one
// that is there already stays where it is.
func (s *Store) Save(ctx context.Context, userID int64, kind Kind, id int64) error {
	table, ok := registryTables[kind]
	if !ok {
		return fmt.Errorf("music library: save: kind %d", kind)
	}
	var found int
	err := s.db.QueryRowContext(ctx, "SELECT 1 FROM "+table+" WHERE id = ?", id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("music library: save: %w", err)
	}
	// The registry never deletes an item, so nothing changes in between.
	return s.inTx(ctx, "save", func(tx *sql.Tx) error { return s.add(ctx, tx, userID, kind, id) })
}

// SavePlaylist puts the playlist of id and accessHash into the library of
// userID. The user's own playlists are there already.
func (s *Store) SavePlaylist(ctx context.Context, userID, id, accessHash int64) error {
	return s.inTx(ctx, "save a playlist", func(tx *sql.Tx) error {
		// Locked, so that a deletion alongside waits and then takes the
		// new row with the others.
		if _, err := lockPlaylist(ctx, tx, id, accessHash, "FOR SHARE"); err != nil {
			return err
		}
		return s.add(ctx, tx, userID, Playlist, id)
	})
}

func (s *Store) add(ctx context.Context, tx *sql.Tx, userID int64, kind Kind, id int64) error {
	_, err := s.addNew(ctx, tx, userID, kind, id)
	return err
}

// addNew tells whether the item was not in the library before.
func (s *Store) addNew(ctx context.Context, tx *sql.Tx, userID int64, kind Kind, id int64) (bool, error) {
	res, err := tx.ExecContext(ctx,
		"INSERT INTO music_library (user_id, kind, item_id, saved_at) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE user_id = user_id",
		userID, kind, id, s.now().UnixMilli())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Unsave takes an item out of the library of userID; one that is not there
// is no error. A playlist of the user's own leaves the library only by its
// deletion: ErrPlaylist.
func (s *Store) Unsave(ctx context.Context, userID int64, kind Kind, id int64) error {
	return s.inTx(ctx, "unsave", func(tx *sql.Tx) error {
		if kind == Playlist {
			var owner int64
			err := tx.QueryRowContext(ctx, "SELECT owner_id FROM music_playlists WHERE id = ?", id).Scan(&owner)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err == nil && owner == userID {
				return ErrPlaylist
			}
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM music_library WHERE user_id = ? AND kind = ? AND item_id = ?", userID, kind, id)
		return err
	})
}

// Entry is an item of a library.
type Entry struct {
	Kind Kind
	ID   int64
}

// Page is a part of a library, the last saved first.
type Page struct {
	Entries []Entry
	// Count is how many the whole list has.
	Count int32
	// Next is the before of the next page, 0 after the last one.
	Next int64
}

// Page returns at most limit entries of the library of userID, of one kind
// or, with 0, of all, that were saved before the entry the page before
// ended with (its Next; 0 for the first page). What is saved or removed
// meanwhile neither repeats nor skips an entry.
func (s *Store) Page(ctx context.Context, userID int64, kind Kind, before int64, limit int) (*Page, error) {
	where, args := "user_id = ?", []any{userID}
	if kind != 0 {
		where, args = where+" AND kind = ?", append(args, kind)
	}
	p := &Page{}
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM music_library WHERE "+where, args...).Scan(&p.Count); err != nil {
		return nil, fmt.Errorf("music library: count: %w", err)
	}
	if before > 0 {
		where, args = where+" AND id < ?", append(args, before)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id, kind, item_id FROM music_library WHERE "+where+" ORDER BY id DESC LIMIT ?", append(args, limit+1)...) //nolint:gosec // where is one of two constants
	if err != nil {
		return nil, fmt.Errorf("music library: page: %w", err)
	}
	defer rows.Close()
	var last int64
	for rows.Next() {
		var (
			row int64
			e   Entry
		)
		if err := rows.Scan(&row, &e.Kind, &e.ID); err != nil {
			return nil, fmt.Errorf("music library: page: %w", err)
		}
		if len(p.Entries) == limit {
			p.Next = last
			break
		}
		last = row
		p.Entries = append(p.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: page: %w", err)
	}
	return p, nil
}

// IDs returns the ids of the tracks, albums and artists of the library of
// userID, the last saved first: at most MaxIDs of a kind.
func (s *Store) IDs(ctx context.Context, userID int64) (tracks, albums, artists []int64, err error) {
	for _, k := range []struct {
		kind Kind
		out  *[]int64
	}{{Track, &tracks}, {Album, &albums}, {Artist, &artists}} {
		if *k.out, err = queryIDs(ctx, s.db,
			"SELECT item_id FROM music_library WHERE user_id = ? AND kind = ? ORDER BY id DESC LIMIT ?", userID, k.kind, MaxIDs); err != nil {
			return nil, nil, nil, fmt.Errorf("music library: ids: %w", err)
		}
	}
	return tracks, albums, artists, nil
}
