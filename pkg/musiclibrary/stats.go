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
	"fmt"
	"time"
)

// StatsWindow is the time the plays of Stats are of.
const StatsWindow = 30 * 24 * time.Hour

// The qualities the size of a library is estimated in (ADR 0077 §4), in
// kilobits a second: as YouTube gives it, AAC 256 and lossless, whose
// figure is an average.
const (
	KbpsYouTube  = 128
	KbpsAAC256   = 256
	KbpsLossless = 900
)

// Figures are the size of a library and what is listened to of it.
type Figures struct {
	// Tracks are the different tracks saved: by themselves, in a saved
	// album or in a playlist of the library; Seconds is their length.
	Tracks, Seconds int64
	// Plays are the listens of the last StatsWindow, PlayedTracks the
	// different tracks of them, SavedPlays the listens of tracks that are
	// in the library of the one who listened.
	Plays, PlayedTracks, SavedPlays int64
}

// Bytes estimates the size of the tracks at kbps.
func (f Figures) Bytes(kbps int64) int64 { return f.Seconds * kbps * 1000 / 8 }

// SavedShare is the share of SavedPlays in Plays, 0 without plays.
func (f Figures) SavedShare() float64 {
	if f.Plays == 0 {
		return 0
	}
	return float64(f.SavedPlays) / float64(f.Plays)
}

// UserFigures are the figures of one user.
type UserFigures struct {
	UserID int64
	Figures
}

// LibraryStats measures the libraries, to decide what storing them would
// take.
type LibraryStats struct {
	// Users are those with a track saved or a listen, the longest library
	// first.
	Users []UserFigures
	// All counts a track once however many users have it.
	All Figures
	// UnreadAlbums are the saved albums whose track list was never read
	// from the engine: their tracks are not in the figures.
	UnreadAlbums int64
}

// savedTracks is the track set of every library.
const savedTracks = "WITH saved AS (" +
	"SELECT user_id, item_id AS track_id FROM music_library WHERE kind = 1" +
	" UNION SELECT l.user_id, a.track_id FROM music_library l JOIN music_album_tracks a ON a.album_id = l.item_id WHERE l.kind = 2" +
	" UNION SELECT l.user_id, p.track_id FROM music_library l JOIN music_playlist_tracks p ON p.playlist_id = l.item_id WHERE l.kind = 4) "

// Stats measures the libraries as they are now.
func (s *Store) Stats(ctx context.Context) (*LibraryStats, error) {
	since := s.now().Add(-StatsWindow).UnixMilli()
	st := &LibraryStats{}
	// One snapshot for all the queries.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("music library: stats: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, savedTracks+
		", sizes AS (SELECT s.user_id, COUNT(*) AS tracks, SUM(t.duration) AS seconds FROM saved s JOIN music_tracks t ON t.id = s.track_id GROUP BY s.user_id)"+
		", heard AS (SELECT p.user_id, COUNT(*) AS plays, COUNT(DISTINCT p.track_id) AS played, COUNT(s.track_id) AS saved_plays"+
		" FROM music_plays p LEFT JOIN saved s ON s.user_id = p.user_id AND s.track_id = p.track_id WHERE p.started_at >= ? GROUP BY p.user_id)"+
		" SELECT u.user_id, COALESCE(z.tracks, 0), COALESCE(z.seconds, 0) AS seconds, COALESCE(h.plays, 0), COALESCE(h.played, 0), COALESCE(h.saved_plays, 0)"+
		" FROM (SELECT user_id FROM sizes UNION SELECT user_id FROM heard) u"+
		" LEFT JOIN sizes z ON z.user_id = u.user_id LEFT JOIN heard h ON h.user_id = u.user_id ORDER BY seconds DESC, u.user_id", since)
	if err != nil {
		return nil, fmt.Errorf("music library: stats of the users: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var u UserFigures
		if err := rows.Scan(&u.UserID, &u.Tracks, &u.Seconds, &u.Plays, &u.PlayedTracks, &u.SavedPlays); err != nil {
			return nil, fmt.Errorf("music library: stats of the users: %w", err)
		}
		st.All.Plays += u.Plays
		st.All.SavedPlays += u.SavedPlays
		st.Users = append(st.Users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: stats of the users: %w", err)
	}

	if err := tx.QueryRowContext(ctx, savedTracks+
		"SELECT COUNT(*), COALESCE(SUM(t.duration), 0) FROM (SELECT DISTINCT track_id FROM saved) d JOIN music_tracks t ON t.id = d.track_id").
		Scan(&st.All.Tracks, &st.All.Seconds); err != nil {
		return nil, fmt.Errorf("music library: stats of all: %w", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(DISTINCT track_id) FROM music_plays WHERE started_at >= ?", since).
		Scan(&st.All.PlayedTracks); err != nil {
		return nil, fmt.Errorf("music library: stats of the plays: %w", err)
	}
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(DISTINCT a.id) FROM music_library l JOIN music_albums a ON a.id = l.item_id WHERE l.kind = 2 AND a.loaded_at = 0").
		Scan(&st.UnreadAlbums); err != nil {
		return nil, fmt.Errorf("music library: stats of the albums: %w", err)
	}
	return st, nil
}
