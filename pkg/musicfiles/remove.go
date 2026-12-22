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

package musicfiles

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/teamgram/teamgram-server/pkg/musicquery"
)

// Track is a track as the operator who looks for it sees it.
type Track struct {
	ID                      int64
	Title, Performer, Album string
	Seconds                 int32
	// Files is how many files of it, sound and video, the server has now.
	Files int
	// RemovedAt is when it was removed for good (Remove), zero for others.
	RemovedAt time.Time
}

// Find returns at most limit tracks of the catalog whose title, performer
// and album have a word beginning with each of words, whatever their script,
// as the search of the section compares them.
func Find(ctx context.Context, db *sql.DB, words string, limit int) ([]Track, error) {
	keys := musicquery.KeyWords(words)
	if len(keys) == 0 {
		return nil, nil
	}
	query := "SELECT t.id, t.title, t.performer, COALESCE(a.title, ''), t.duration," +
		" (SELECT COUNT(*) FROM music_renditions r WHERE r.ready_track_id = t.id), COALESCE(u.removed_at, 0)" +
		" FROM music_tracks t LEFT JOIN music_albums a ON a.id = t.album_id LEFT JOIN music_unavailable_tracks u ON u.track_id = t.id" +
		" WHERE TRUE"
	var args []any
	for _, k := range keys {
		// A key has letters, digits and spaces alone: nothing LIKE reads.
		query += " AND CONCAT(' ', t.search_key, ' ', COALESCE(a.search_key, '')) LIKE ?"
		args = append(args, "% "+k+"%")
	}
	rows, err := db.QueryContext(ctx, query+" ORDER BY t.performer, t.title, t.id LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("musicfiles: %w", err)
	}
	defer rows.Close()
	var out []Track
	for rows.Next() {
		var t Track
		var removed int64
		if err := rows.Scan(&t.ID, &t.Title, &t.Performer, &t.Album, &t.Seconds, &t.Files, &removed); err != nil {
			return nil, fmt.Errorf("musicfiles: %w", err)
		}
		if removed != 0 {
			t.RemovedAt = time.UnixMilli(removed)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("musicfiles: %w", err)
	}
	return out, nil
}

// Remove takes the tracks of ids out for good: their files leave the cache,
// their documents stop being served within cacheTTL, and nothing of them is
// fetched again until Restore. The tracks stay in the lists of the users,
// marked unavailable. It returns the paths of the files, in the music
// directory, which the music service deletes with its next sweep. An id the
// catalog does not have is an error, and nothing is removed.
func Remove(ctx context.Context, db *sql.DB, ids []int64, now time.Time) ([]string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("musicfiles: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	at := now.UnixMilli()
	var paths []string
	for _, id := range ids {
		var known bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM music_tracks WHERE id = ?)", id).Scan(&known); err != nil {
			return nil, fmt.Errorf("musicfiles: track %d: %w", id, err)
		}
		if !known {
			return nil, fmt.Errorf("musicfiles: the catalog has no track %d", id)
		}
		// First the mark: a fetch that is being registered waits for its
		// lock and then finds it (renditions, insert).
		if _, err := tx.ExecContext(ctx, "INSERT INTO music_unavailable_tracks (track_id, since, checked_at, removed_at) VALUES (?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE removed_at = IF(removed_at = 0, VALUES(removed_at), removed_at)", id, at, at, at); err != nil {
			return nil, fmt.Errorf("musicfiles: track %d: %w", id, err)
		}
		files, err := readyPaths(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		paths = append(paths, files...)
		if _, err := tx.ExecContext(ctx, "UPDATE music_renditions SET state = ?, ready_track_id = NULL, evicted_at = ? WHERE track_id = ? AND state = ?",
			StateEvicted, at, id, StateReady); err != nil {
			return nil, fmt.Errorf("musicfiles: track %d: %w", id, err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM music_clips WHERE track_id = ?", id); err != nil {
			return nil, fmt.Errorf("musicfiles: track %d: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("musicfiles: %w", err)
	}
	return paths, nil
}

func readyPaths(ctx context.Context, tx *sql.Tx, trackID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT path FROM music_renditions WHERE track_id = ? AND state = ? FOR UPDATE", trackID, StateReady)
	if err != nil {
		return nil, fmt.Errorf("musicfiles: track %d: %w", trackID, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("musicfiles: track %d: %w", trackID, err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("musicfiles: track %d: %w", trackID, err)
	}
	return out, nil
}

// Restore undoes Remove: the files of the tracks are fetched when somebody
// asks for them. An id that was not removed is an error, and nothing is
// restored.
func Restore(ctx context.Context, db *sql.DB, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("musicfiles: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		res, err := tx.ExecContext(ctx, "DELETE FROM music_unavailable_tracks WHERE track_id = ? AND removed_at <> 0", id)
		if err != nil {
			return fmt.Errorf("musicfiles: track %d: %w", id, err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return fmt.Errorf("musicfiles: track %d is not removed (%d rows, %v)", id, n, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("musicfiles: %w", err)
	}
	return nil
}
