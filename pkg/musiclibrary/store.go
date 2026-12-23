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

// Package musiclibrary keeps what each user has in the Music section (task
// 137, ADR 0077 §4, §6): the library, the playlists and the listening
// history. They are lists of ids of the registry of the catalog
// (app/service/music/internal/registry), which this package only reads.
//
// The music service serves them; the user service deletes them with an
// account (DeleteUser), pluma-admin prints their statistics (Stats).
//
// There are no quotas. The limits here keep one request and one answer
// within what the protocol carries.
package musiclibrary

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Kind is what an entry of the library is (music_library.kind).
type Kind int8

const (
	Track    Kind = 1
	Album    Kind = 2
	Artist   Kind = 3
	Playlist Kind = 4
)

const (
	// MaxPlaylistTracks bounds a playlist: plumaMusic.editPlaylist carries
	// its whole order in one request.
	MaxPlaylistTracks = 10000
	// MaxTitle and MaxAbout bound the texts of a playlist, in characters.
	MaxTitle = 128
	MaxAbout = 255
	// MaxIDs is how many ids of a kind IDs answers, the newest: they go in
	// one message to the client. The library itself may be longer.
	MaxIDs = 50000
	// batch is how many rows one statement writes or looks up.
	batch = 1000
)

var (
	// ErrNotFound is a track, an album or an artist the registry has not.
	ErrNotFound = errors.New("music library: no such item")
	// ErrPlaylist is a playlist that is not there, or not with this access
	// hash, or not the user's to change.
	ErrPlaylist = errors.New("music library: no such playlist")
	// ErrTitle and ErrAbout are texts a playlist cannot have.
	ErrTitle = errors.New("music library: the title is empty or too long")
	ErrAbout = errors.New("music library: the description is too long")
	// ErrTooMany is more tracks than MaxPlaylistTracks.
	ErrTooMany = errors.New("music library: too many tracks for a playlist")
)

// Store is the tables of migrate-20261222-music-137.sql and the lists of
// migrate-20261222-music-138.sql.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// New returns the store in db.
func New(db *sql.DB) *Store {
	return &Store{db: db, now: time.Now}
}

// DeleteUser removes everything userID has, whose account is deleted: the
// library, the playlists, also from the libraries of those who saved them,
// the history and the lists made of them. It may run again.
func (s *Store) DeleteUser(ctx context.Context, userID int64) error {
	return s.inTx(ctx, "delete a user", func(tx *sql.Tx) error {
		// The playlists first and locked, as in Save and DeletePlaylist.
		ids, err := queryIDs(ctx, tx, "SELECT id FROM music_playlists WHERE owner_id = ? ORDER BY id FOR UPDATE", userID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := deletePlaylist(ctx, tx, id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE t, n FROM music_transfers t LEFT JOIN music_transfer_tracks n ON n.transfer_id = t.id WHERE t.user_id = ?", userID); err != nil {
			return err
		}
		for _, table := range []string{"music_library", "music_plays", "music_history_clears", "music_players"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE user_id = ?", userID); err != nil { //nolint:gosec // table is one of the constants above
				return err
			}
		}
		return deletePersonal(ctx, tx, userID)
	})
}

// querier is a *sql.DB or a *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// maxAttempts bounds how often a transaction is tried when MySQL gives it
// up for another one.
const maxAttempts = 3

// inTx runs fn in a transaction, again when MySQL gave it up on a deadlock;
// fn must start from nothing each time. The errors of this package are
// returned as they are, those of MySQL with what was being done.
func (s *Store) inTx(ctx context.Context, what string, fn func(*sql.Tx) error) error {
	for attempt := 1; ; attempt++ {
		err := s.tryTx(ctx, fn)
		var me *mysql.MySQLError
		switch {
		case err == nil:
			return nil
		case errors.As(err, &me) && (me.Number == 1213 || me.Number == 1205) && attempt < maxAttempts:
			continue
		default:
			return fmt.Errorf("music library: %s: %w", what, err)
		}
	}
}

func (s *Store) tryTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func queryIDs(ctx context.Context, q querier, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// placeholders returns "?,?,…" for n arguments.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func anys(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// unique returns ids without repeats, each where it came first.
func unique(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
