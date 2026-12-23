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
	"slices"
	"strings"
	"time"
)

const (
	// MaxTransfers bounds the lists of a user that wait to be moved.
	MaxTransfers = 500
	// TransfersKept is how long a finished transfer is told of.
	TransfersKept = 30 * 24 * time.Hour
	// transferTries is after how many failed searches a name is given up.
	transferTries = 5
	// transfersShown bounds the transfers of a user that are answered.
	transfersShown = 500
)

// ErrTransfer is a transfer that is not there or is another user's.
var ErrTransfer = errors.New("music library: no such transfer")

// The states of a name of a transfer, as in music_transfer_tracks.state.
const (
	transferWaits   = 0
	transferMoved   = 1
	transferMissing = 2
)

// Transfer is a list being moved from another service, and how far it is.
type Transfer struct {
	ID, UserID int64
	Title      string
	Favorites  bool
	// Listed is how many tracks the list has in the other service, Total
	// how many of them were read.
	Listed, Total, Moved, Missing int32
	PlaylistID                    int64
	Done                          bool
}

// TransferName is a track of a transfer by its names.
type TransferName struct {
	Position      int32
	Title, Artist string
	Seconds       int32
	// Video is the id of its video in YouTube, empty for the lists of other
	// services.
	Video string
}

// NewTransfer is a list to be moved.
type NewTransfer struct {
	Title     string
	Favorites bool
	Listed    int
	// Source tells the list in the other service, empty when nothing does.
	// Moved again, the list takes the place of its earlier transfer and adds
	// to the playlist that one made.
	Source string
	Names  []TransferName // Position is not read
}

// AddTransfers keeps lists to be moved for userID, all or none, each with a
// playlist its tracks come into, empty at first; those liked need none.
func (s *Store) AddTransfers(ctx context.Context, userID int64, lists []NewTransfer) error {
	return s.inTx(ctx, "add transfers", func(tx *sql.Tx) error {
		for _, l := range lists {
			if l.Source == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE t, n FROM music_transfers t LEFT JOIN music_transfer_tracks n ON n.transfer_id = t.id WHERE t.user_id = ? AND t.source = ?", userID, l.Source); err != nil {
				return err
			}
		}
		var waiting int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM music_transfers WHERE user_id = ? AND done_at = 0 FOR UPDATE", userID).Scan(&waiting); err != nil {
			return err
		}
		if waiting+len(lists) > MaxTransfers {
			return ErrTooMany
		}
		now := s.now().UnixMilli()
		for _, l := range lists {
			var playlist int64
			if !l.Favorites && l.Source != "" {
				made, err := queryIDs(ctx, tx, "SELECT id FROM music_playlists WHERE owner_id = ? AND source = ? ORDER BY id LIMIT 1", userID, l.Source)
				if err != nil {
					return err
				}
				if len(made) > 0 {
					playlist = made[0]
				}
			}
			if !l.Favorites && playlist == 0 {
				title, err := checkTitle(l.Title)
				if err != nil {
					return err
				}
				res, err := tx.ExecContext(ctx,
					"INSERT INTO music_playlists (access_hash, owner_id, title, about, source, created_at, updated_at) VALUES (?, ?, ?, '', ?, ?, ?)",
					newAccessHash(), userID, title, l.Source, now, now)
				if err != nil {
					return err
				}
				if playlist, err = res.LastInsertId(); err != nil {
					return err
				}
				if err := s.add(ctx, tx, userID, Playlist, playlist); err != nil {
					return err
				}
			}
			res, err := tx.ExecContext(ctx, "INSERT INTO music_transfers (user_id, title, favorites, listed, playlist_id, source, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
				userID, l.Title, l.Favorites, max(l.Listed, len(l.Names)), playlist, l.Source, now)
			if err != nil {
				return err
			}
			id, err := res.LastInsertId()
			if err != nil {
				return err
			}
			names := l.Names
			if l.Favorites {
				// Services list what was liked last first; the library has
				// what was saved last first.
				names = slices.Clone(names)
				slices.Reverse(names)
			}
			position := 0
			for chunk := range slices.Chunk(names, batch) {
				args := make([]any, 0, 6*len(chunk))
				for _, n := range chunk {
					args = append(args, id, position, n.Title, n.Artist, n.Seconds, n.Video)
					position++
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO music_transfer_tracks (transfer_id, position, title, artist, seconds, video) VALUES "+ //nolint:gosec // only placeholders are joined into the query
					strings.TrimSuffix(strings.Repeat("(?,?,?,?,?,?),", len(chunk)), ","), args...); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

const transferColumns = "SELECT t.id, t.user_id, t.title, t.favorites, t.listed, t.playlist_id, t.done_at > 0," +
	" COUNT(n.position), COALESCE(SUM(n.state = 1), 0), COALESCE(SUM(n.state = 2), 0)" +
	" FROM music_transfers t LEFT JOIN music_transfer_tracks n ON n.transfer_id = t.id"

func (s *Store) transfers(ctx context.Context, query string, args ...any) ([]*Transfer, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("music library: transfers: %w", err)
	}
	defer rows.Close()
	var out []*Transfer
	for rows.Next() {
		t := &Transfer{}
		if err := rows.Scan(&t.ID, &t.UserID, &t.Title, &t.Favorites, &t.Listed, &t.PlaylistID, &t.Done, &t.Total, &t.Moved, &t.Missing); err != nil {
			return nil, fmt.Errorf("music library: transfers: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: transfers: %w", err)
	}
	return out, nil
}

// Transfers returns the transfers of userID, the newest first.
func (s *Store) Transfers(ctx context.Context, userID int64) ([]*Transfer, error) {
	return s.transfers(ctx, transferColumns+" WHERE t.user_id = ? GROUP BY t.id ORDER BY t.id DESC LIMIT ?", userID, transfersShown)
}

// WaitingTransfers returns the transfers that go on, the oldest first.
func (s *Store) WaitingTransfers(ctx context.Context) ([]*Transfer, error) {
	return s.transfers(ctx, transferColumns+" WHERE t.done_at = 0 GROUP BY t.id ORDER BY t.id")
}

// NextNames returns at most limit names of the transfer of id that were not
// looked for yet, in the order of the list.
func (s *Store) NextNames(ctx context.Context, id int64, limit int) ([]TransferName, error) {
	return s.names(ctx, id, transferWaits, limit)
}

// MissingNames returns at most limit names the transfer of id of userID did
// not find.
func (s *Store) MissingNames(ctx context.Context, userID, id int64, limit int) ([]TransferName, error) {
	var found int
	err := s.db.QueryRowContext(ctx, "SELECT 1 FROM music_transfers WHERE id = ? AND user_id = ?", id, userID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTransfer
	}
	if err != nil {
		return nil, fmt.Errorf("music library: a transfer: %w", err)
	}
	return s.names(ctx, id, transferMissing, limit)
}

func (s *Store) names(ctx context.Context, id int64, state, limit int) ([]TransferName, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT position, title, artist, seconds, video FROM music_transfer_tracks WHERE transfer_id = ? AND state = ? ORDER BY position LIMIT ?", id, state, limit)
	if err != nil {
		return nil, fmt.Errorf("music library: names of a transfer: %w", err)
	}
	defer rows.Close()
	var out []TransferName
	for rows.Next() {
		var n TransferName
		if err := rows.Scan(&n.Position, &n.Title, &n.Artist, &n.Seconds, &n.Video); err != nil {
			return nil, fmt.Errorf("music library: names of a transfer: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: names of a transfer: %w", err)
	}
	return out, nil
}

// TransferFound is what a search of a name of a transfer came to.
type TransferFound struct {
	Position int32
	// Track is the track found, 0 without one.
	Track int64
	// Failed is a search that could not be made: the name is looked for
	// again, a few times.
	Failed bool
}

// MoveFound puts the tracks found for t into its playlist or among the liked
// ones and marks their names, together. It ends the transfer after its last
// name, and ErrTransfer tells that its owner has given it up or deleted the
// playlist.
func (s *Store) MoveFound(ctx context.Context, t *Transfer, found []TransferFound) error {
	return s.inTx(ctx, "move what was found", func(tx *sql.Tx) error {
		// The playlist first, as in the other transactions on one.
		var has []int64
		if !t.Favorites {
			var owner int64
			err := tx.QueryRowContext(ctx, "SELECT owner_id FROM music_playlists WHERE id = ? FOR UPDATE", t.PlaylistID).Scan(&owner)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrTransfer
			}
			if err != nil {
				return err
			}
			if has, err = queryIDs(ctx, tx, "SELECT track_id FROM music_playlist_tracks WHERE playlist_id = ? ORDER BY position", t.PlaylistID); err != nil {
				return err
			}
		}
		var id int64
		err := tx.QueryRowContext(ctx, "SELECT id FROM music_transfers WHERE id = ? FOR UPDATE", t.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTransfer
		}
		if err != nil {
			return err
		}
		// fresh are the tracks this transfer adds, of those found.
		var tracks, fresh []int64
		for _, f := range found {
			switch {
			case f.Failed:
				_, err = tx.ExecContext(ctx, "UPDATE music_transfer_tracks SET tries = tries + 1, state = IF(tries >= ?, ?, ?) WHERE transfer_id = ? AND position = ?",
					transferTries, transferMissing, transferWaits, t.ID, f.Position)
			case f.Track == 0:
				_, err = tx.ExecContext(ctx, "UPDATE music_transfer_tracks SET state = ? WHERE transfer_id = ? AND position = ?", transferMissing, t.ID, f.Position)
			default:
				tracks = append(tracks, f.Track)
				_, err = tx.ExecContext(ctx, "UPDATE music_transfer_tracks SET state = ?, track_id = ? WHERE transfer_id = ? AND position = ?", transferMoved, f.Track, t.ID, f.Position)
			}
			if err != nil {
				return err
			}
		}
		now := s.now().UnixMilli()
		if t.Favorites {
			for _, track := range unique(tracks) {
				added, err := s.addNew(ctx, tx, t.UserID, Track, track)
				if err != nil {
					return err
				}
				if added {
					fresh = append(fresh, track)
				}
			}
		} else if fresh = unique(append(slices.Clone(has), tracks...))[len(has):]; len(fresh) > 0 && len(has)+len(fresh) <= MaxPlaylistTracks {
			var last sql.NullInt64
			if err := tx.QueryRowContext(ctx, "SELECT MAX(position) FROM music_playlist_tracks WHERE playlist_id = ?", t.PlaylistID).Scan(&last); err != nil {
				return err
			}
			if err := addTracks(ctx, tx, t.PlaylistID, fresh, last.Int64+1); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE music_playlists SET updated_at = ? WHERE id = ?", now, t.PlaylistID); err != nil {
				return err
			}
		}
		if len(fresh) > 0 {
			args := append([]any{t.ID}, anys(fresh)...)
			if _, err := tx.ExecContext(ctx, "UPDATE music_transfer_tracks SET added = 1 WHERE transfer_id = ? AND track_id IN ("+placeholders(len(fresh))+")", args...); err != nil { //nolint:gosec // only placeholders are joined into the query
				return err
			}
		}
		res, err := tx.ExecContext(ctx, "UPDATE music_transfers SET done_at = ? WHERE id = ? AND NOT EXISTS (SELECT 1 FROM music_transfer_tracks WHERE transfer_id = ? AND state = ?)",
			now, t.ID, t.ID, transferWaits)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return arrangeMoved(ctx, tx, t)
	})
}

// DeleteTransfer gives up the transfer of id of userID, or stops telling of
// one that is done. What was moved stays.
func (s *Store) DeleteTransfer(ctx context.Context, userID, id int64) error {
	return s.inTx(ctx, "delete a transfer", func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM music_transfers WHERE id = ? AND user_id = ?", id, userID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, ErrTransfer)
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM music_transfer_tracks WHERE transfer_id = ?", id)
		return err
	})
}

// DropOldTransfers forgets the transfers that ended TransfersKept ago.
func (s *Store) DropOldTransfers(ctx context.Context) error {
	return s.inTx(ctx, "drop old transfers", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE t, n FROM music_transfers t LEFT JOIN music_transfer_tracks n ON n.transfer_id = t.id WHERE t.done_at > 0 AND t.done_at < ?",
			s.now().Add(-TransfersKept).UnixMilli())
		return err
	})
}
