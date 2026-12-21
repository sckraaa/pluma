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
	"time"
)

// listenAfter is how long a track is heard before the play counts, and is
// kept in the history (ADR 0077 §9). A track shorter than twice that counts
// from its half.
const listenAfter = 30 * time.Second

// Play is one playing of a track, from its start to its end, the next
// track or the stop. A track played again is another play.
type Play struct {
	UserID, TrackID int64
	// StartedAt is when it began, by the clock of the server; it names the
	// play among those of the track.
	StartedAt time.Time
	// Played is how long the track has been heard up to now, pauses and
	// skipped parts aside.
	Played time.Duration
}

// counts reports whether a play of a track of duration seconds (0 is not
// known) heard for played is a listen.
func counts(played time.Duration, duration int32) bool {
	need := listenAfter
	if d := time.Duration(duration) * time.Second; d > 0 {
		need = min(need, d/2)
	}
	return played >= need
}

// RecordPlay writes a play into the history once it counts as a listen,
// and reports whether it does. It is called on every report of the play,
// with Played growing: the play is one row however often it is called, in
// whatever order the calls come. A play that began before the user cleared
// the history is not written. ErrNotFound is a track the registry has not.
func (s *Store) RecordPlay(ctx context.Context, p Play) (bool, error) {
	var duration int32
	err := s.db.QueryRowContext(ctx, "SELECT duration FROM music_tracks WHERE id = ?", p.TrackID).Scan(&duration)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("music library: record a play: %w", err)
	}
	if !counts(p.Played, duration) {
		return false, nil
	}
	counted := false
	err = s.inTx(ctx, "record a play", func(tx *sql.Tx) error {
		counted = false
		var clearedAt int64
		err := tx.QueryRowContext(ctx, "SELECT cleared_at FROM music_history_clears WHERE user_id = ? FOR SHARE", p.UserID).Scan(&clearedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if p.StartedAt.UnixMilli() <= clearedAt {
			return nil
		}
		counted = true
		_, err = tx.ExecContext(ctx,
			"INSERT INTO music_plays (user_id, track_id, started_at, played_ms) VALUES (?, ?, ?, ?)"+
				" ON DUPLICATE KEY UPDATE played_ms = GREATEST(played_ms, VALUES(played_ms))",
			p.UserID, p.TrackID, p.StartedAt.UnixMilli(), p.Played.Milliseconds())
		return err
	})
	return counted, err
}

// HistoryOffset is where a page of the history ends; the zero value is
// before the first page.
type HistoryOffset struct {
	// StartedAt is of the last play of TrackID, in unix milliseconds.
	StartedAt, TrackID int64
}

// History returns at most limit tracks userID listened to, each once, the
// last played first, that come after the page that ended at after; how many
// tracks the whole history has; and where this page ends, zero when it is
// the last.
func (s *Store) History(ctx context.Context, userID int64, after HistoryOffset, limit int) (tracks []int64, count int32, next HistoryOffset, err error) {
	if err = s.db.QueryRowContext(ctx, "SELECT COUNT(DISTINCT track_id) FROM music_plays WHERE user_id = ?", userID).Scan(&count); err != nil {
		return nil, 0, next, fmt.Errorf("music library: history: %w", err)
	}
	having, args := "", []any{userID}
	if after != (HistoryOffset{}) {
		having = " HAVING last < ? OR (last = ? AND track_id < ?)"
		args = append(args, after.StartedAt, after.StartedAt, after.TrackID)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT track_id, MAX(started_at) AS last FROM music_plays WHERE user_id = ? GROUP BY track_id"+having+ //nolint:gosec // having is a constant
		" ORDER BY last DESC, track_id DESC LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return nil, 0, next, fmt.Errorf("music library: history: %w", err)
	}
	defer rows.Close()
	var last HistoryOffset
	for rows.Next() {
		var at HistoryOffset
		if err := rows.Scan(&at.TrackID, &at.StartedAt); err != nil {
			return nil, 0, next, fmt.Errorf("music library: history: %w", err)
		}
		if len(tracks) == limit {
			next = last
			break
		}
		last = at
		tracks = append(tracks, at.TrackID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, next, fmt.Errorf("music library: history: %w", err)
	}
	return tracks, count, next, nil
}

// ClearHistory deletes the history of userID and the lists made of it, which
// are then made again of what is left.
func (s *Store) ClearHistory(ctx context.Context, userID int64) error {
	return s.inTx(ctx, "clear the history", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO music_history_clears (user_id, cleared_at) VALUES (?, ?) ON DUPLICATE KEY UPDATE cleared_at = GREATEST(cleared_at, VALUES(cleared_at))",
			userID, s.now().UnixMilli()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM music_plays WHERE user_id = ?", userID); err != nil {
			return err
		}
		return deletePersonal(ctx, tx, userID)
	})
}
