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
	"strings"
	"time"
)

// ListKind is what a list of the daily job is (music_lists.kind).
type ListKind int8

const (
	// CountryChart is the chart of a country as the source gave it, named by
	// the code of the country.
	CountryChart ListKind = 1
	// Chart is a chart the clients see: "cis", "world", "pluma".
	Chart ListKind = 2
	// Personal is a list made for a user.
	Personal ListKind = 3
)

// List is a list made by the daily job of the music service (task 138,
// migrate-20261222-music-138.sql): ids of the registry in their order.
type List struct {
	Name  string
	Items []int64
	// UpdatedAt is when it was made.
	UpdatedAt time.Time
}

// Lists returns the lists of a kind of owner (0 for charts) by name.
func (s *Store) Lists(ctx context.Context, kind ListKind, owner int64) (map[string]*List, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT l.name, l.updated_at, i.item_id FROM music_lists l LEFT JOIN music_list_items i ON i.list_id = l.id"+
			" WHERE l.kind = ? AND l.owner_id = ? ORDER BY l.id, i.position", kind, owner)
	if err != nil {
		return nil, fmt.Errorf("music library: lists: %w", err)
	}
	defer rows.Close()
	out := map[string]*List{}
	for rows.Next() {
		var (
			name string
			at   int64
			item sql.NullInt64
		)
		if err := rows.Scan(&name, &at, &item); err != nil {
			return nil, fmt.Errorf("music library: lists: %w", err)
		}
		l, ok := out[name]
		if !ok {
			l = &List{Name: name, UpdatedAt: time.UnixMilli(at)}
			out[name] = l
		}
		if item.Valid {
			l.Items = append(l.Items, item.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: lists: %w", err)
	}
	return out, nil
}

// SaveList writes the list of a kind and name of nobody's, a chart, anew.
func (s *Store) SaveList(ctx context.Context, kind ListKind, name string, items []int64) error {
	return s.inTx(ctx, "save a chart", func(tx *sql.Tx) error { return s.writeList(ctx, tx, kind, 0, name, items) })
}

func (s *Store) writeList(ctx context.Context, tx *sql.Tx, kind ListKind, owner int64, name string, items []int64) error {
	res, err := tx.ExecContext(ctx,
		"INSERT INTO music_lists (kind, owner_id, name, updated_at) VALUES (?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE id = LAST_INSERT_ID(id), updated_at = VALUES(updated_at)",
		kind, owner, name, s.now().UnixMilli())
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if id == 0 {
		return errors.New("no id of the list")
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM music_list_items WHERE list_id = ?", id); err != nil {
		return err
	}
	for start := 0; start < len(items); start += batch {
		part := items[start:min(start+batch, len(items))]
		args := make([]any, 0, 3*len(part))
		for i, item := range part {
			args = append(args, id, start+i, item)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO music_list_items (list_id, position, item_id) VALUES "+ //nolint:gosec // only placeholders are joined into the query
			strings.TrimSuffix(strings.Repeat("(?,?,?),", len(part)), ","), args...); err != nil {
			return err
		}
	}
	return nil
}

// deleteLists removes the personal lists of userID but those of keep.
func deleteLists(ctx context.Context, tx *sql.Tx, userID int64, keep []string) error {
	where, args := "", []any{Personal, userID}
	if len(keep) > 0 {
		where = " AND l.name NOT IN (" + placeholders(len(keep)) + ")"
		for _, name := range keep {
			args = append(args, name)
		}
	}
	_, err := tx.ExecContext(ctx, "DELETE l, i FROM music_lists l LEFT JOIN music_list_items i ON i.list_id = l.id"+ //nolint:gosec // where has placeholders alone
		" WHERE l.kind = ? AND l.owner_id = ?"+where, args...)
	return err
}

// PersonalLists are the lists made for a user at once.
type PersonalLists struct {
	// ReadAt is when the library and the history they are made of began to
	// be read.
	ReadAt time.Time
	// Lists are written; Keep names the lists that stay as they are because
	// what they are made of could not be read now. Every other one is
	// removed.
	Lists []List
	Keep  []string
	// Next is when they are to be made again.
	Next time.Time
}

// SavePersonalLists writes the lists made for userID. Lists made of a
// history that was cleared since are not written, nor those of a user who
// has nothing any more, a deleted account: what the user removed does not
// come back.
func (s *Store) SavePersonalLists(ctx context.Context, userID int64, p PersonalLists) error {
	return s.inTx(ctx, "save the lists of a user", func(tx *sql.Tx) error {
		var clearedAt int64
		err := tx.QueryRowContext(ctx, "SELECT cleared_at FROM music_history_clears WHERE user_id = ? FOR SHARE", userID).Scan(&clearedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if clearedAt >= p.ReadAt.UnixMilli() {
			return nil // made again at once: ClearHistory removed the build
		}
		var has bool
		if err := tx.QueryRowContext(ctx,
			"SELECT EXISTS (SELECT 1 FROM music_library WHERE user_id = ?) OR EXISTS (SELECT 1 FROM music_plays WHERE user_id = ?)",
			userID, userID).Scan(&has); err != nil {
			return err
		}
		if !has {
			return deletePersonal(ctx, tx, userID)
		}
		keep := p.Keep
		for _, l := range p.Lists {
			if err := s.writeList(ctx, tx, Personal, userID, l.Name, l.Items); err != nil {
				return err
			}
			keep = append(keep[:len(keep):len(keep)], l.Name)
		}
		if err := deleteLists(ctx, tx, userID, keep); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO music_list_builds (user_id, next_at) VALUES (?, ?) ON DUPLICATE KEY UPDATE next_at = VALUES(next_at)",
			userID, p.Next.UnixMilli())
		return err
	})
}

// deletePersonal removes the lists made for userID and when they are due.
func deletePersonal(ctx context.Context, tx *sql.Tx, userID int64) error {
	if err := deleteLists(ctx, tx, userID, nil); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM music_list_builds WHERE user_id = ?", userID)
	return err
}

// DueLists returns at most limit users whose lists are to be made at now: those
// who listened or saved something after active and have none yet or old
// ones, the longest due first.
func (s *Store) DueLists(ctx context.Context, now, active time.Time, limit int) ([]int64, error) {
	at := active.UnixMilli()
	ids, err := queryIDs(ctx, s.db,
		"SELECT u.user_id FROM (SELECT user_id FROM music_plays WHERE started_at >= ? UNION SELECT user_id FROM music_library WHERE saved_at >= ?) u"+
			" LEFT JOIN music_list_builds b ON b.user_id = u.user_id"+
			" WHERE b.user_id IS NULL OR b.next_at <= ? ORDER BY COALESCE(b.next_at, 0), u.user_id LIMIT ?",
		at, at, now.UnixMilli(), limit)
	if err != nil {
		return nil, fmt.Errorf("music library: the users whose lists are due: %w", err)
	}
	return ids, nil
}

// PlayedTrack is a track of a history with how it was listened to.
type PlayedTrack struct {
	TrackID int64
	Plays   int
	LastAt  time.Time
}

// PlayedTracks returns the tracks userID listened to, at most limit, the
// last played first.
func (s *Store) PlayedTracks(ctx context.Context, userID int64, limit int) ([]PlayedTrack, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT track_id, COUNT(*), MAX(started_at) AS last FROM music_plays WHERE user_id = ? GROUP BY track_id ORDER BY last DESC, track_id DESC LIMIT ?",
		userID, limit)
	if err != nil {
		return nil, fmt.Errorf("music library: played tracks: %w", err)
	}
	defer rows.Close()
	var out []PlayedTrack
	for rows.Next() {
		var (
			t    PlayedTrack
			last int64
		)
		if err := rows.Scan(&t.TrackID, &t.Plays, &last); err != nil {
			return nil, fmt.Errorf("music library: played tracks: %w", err)
		}
		t.LastAt = time.UnixMilli(last)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: played tracks: %w", err)
	}
	return out, nil
}

// TopArtists returns the artists userID listened to most since a time, at
// most limit.
func (s *Store) TopArtists(ctx context.Context, userID int64, since time.Time, limit int) ([]int64, error) {
	ids, err := queryIDs(ctx, s.db,
		"SELECT t.artist_id FROM music_plays p JOIN music_tracks t ON t.id = p.track_id"+
			" WHERE p.user_id = ? AND p.started_at >= ? AND t.artist_id <> 0"+
			" GROUP BY t.artist_id ORDER BY COUNT(*) DESC, MAX(p.started_at) DESC, t.artist_id LIMIT ?",
		userID, since.UnixMilli(), limit)
	if err != nil {
		return nil, fmt.Errorf("music library: top artists: %w", err)
	}
	return ids, nil
}

// OwnPlaylistTracks returns the tracks of the playlists userID made, at most
// limit.
func (s *Store) OwnPlaylistTracks(ctx context.Context, userID int64, limit int) ([]int64, error) {
	ids, err := queryIDs(ctx, s.db,
		"SELECT DISTINCT t.track_id FROM music_playlists p JOIN music_playlist_tracks t ON t.playlist_id = p.id WHERE p.owner_id = ? LIMIT ?", userID, limit)
	if err != nil {
		return nil, fmt.Errorf("music library: the tracks of the playlists: %w", err)
	}
	return ids, nil
}

// HasPlaylist reports whether the playlist of id is in the library of
// userID, where the user's own are from the start.
func (s *Store) HasPlaylist(ctx context.Context, userID, id int64) (bool, error) {
	var has bool
	if err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM music_library WHERE user_id = ? AND kind = ? AND item_id = ?)",
		userID, Playlist, id).Scan(&has); err != nil {
		return false, fmt.Errorf("music library: a playlist of the library: %w", err)
	}
	return has, nil
}

// MostHeard returns the tracks of the chart of Pluma: those at least
// listeners different users listened to since a time, at most limit, by
// how many they are and then by the plays. It names no user.
func (s *Store) MostHeard(ctx context.Context, since time.Time, listeners, limit int) ([]int64, error) {
	ids, err := queryIDs(ctx, s.db,
		"SELECT track_id FROM music_plays WHERE started_at >= ? GROUP BY track_id HAVING COUNT(DISTINCT user_id) >= ?"+
			" ORDER BY COUNT(DISTINCT user_id) DESC, COUNT(*) DESC, track_id LIMIT ?",
		since.UnixMilli(), listeners, limit)
	if err != nil {
		return nil, fmt.Errorf("music library: the most heard: %w", err)
	}
	return ids, nil
}
