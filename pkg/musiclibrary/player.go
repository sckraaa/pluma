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
	"encoding/json"
	"errors"
	"fmt"
)

// MaxQueue bounds the queue kept of a player.
const MaxQueue = 200

// Player is where a user stopped listening. It has no term: a year later it
// is where they left it.
type Player struct {
	Queue []int64
	// Index is the track played, in the queue; Position the second of it.
	Index, Position int32
	// UpdatedAt is in unix milliseconds.
	UpdatedAt int64
}

// SavePlayer keeps where userID is; an empty queue forgets it.
func (s *Store) SavePlayer(ctx context.Context, userID int64, p Player) error {
	if len(p.Queue) == 0 {
		if _, err := s.db.ExecContext(ctx, "DELETE FROM music_players WHERE user_id = ?", userID); err != nil {
			return fmt.Errorf("music library: player: %w", err)
		}
		return nil
	}
	if len(p.Queue) > MaxQueue {
		return ErrTooMany
	}
	if p.Index < 0 || int(p.Index) >= len(p.Queue) || p.Position < 0 {
		return ErrNotFound
	}
	queue, err := json.Marshal(p.Queue)
	if err != nil {
		return fmt.Errorf("music library: player: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO music_players (user_id, queue, queue_index, position, updated_at) VALUES (?, ?, ?, ?, ?)"+
		" ON DUPLICATE KEY UPDATE queue = VALUES(queue), queue_index = VALUES(queue_index), position = VALUES(position), updated_at = VALUES(updated_at)",
		userID, queue, p.Index, p.Position, s.now().UnixMilli()); err != nil {
		return fmt.Errorf("music library: player: %w", err)
	}
	return nil
}

// Player returns where userID stopped, an empty one when nowhere.
func (s *Store) Player(ctx context.Context, userID int64) (Player, error) {
	var (
		p     Player
		queue []byte
	)
	err := s.db.QueryRowContext(ctx, "SELECT queue, queue_index, position, updated_at FROM music_players WHERE user_id = ?", userID).
		Scan(&queue, &p.Index, &p.Position, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Player{}, nil
	}
	if err == nil {
		err = json.Unmarshal(queue, &p.Queue)
	}
	if err != nil {
		return Player{}, fmt.Errorf("music library: player: %w", err)
	}
	return p, nil
}

// SetPlaylistCover gives the playlist of userID a cover: the owner's own
// photo, or none with nil, and then the one drawn of its tracks comes back.
func (s *Store) SetPlaylistCover(ctx context.Context, userID, id, accessHash int64, photo []byte) error {
	return s.inTx(ctx, "the cover of a playlist", func(tx *sql.Tx) error {
		owner, err := lockPlaylist(ctx, tx, id, accessHash, "FOR UPDATE")
		if err != nil {
			return err
		}
		if owner != userID {
			return ErrPlaylist
		}
		_, err = tx.ExecContext(ctx, "UPDATE music_playlists SET cover_photo = ?, own_cover = ?, cover_key = '' WHERE id = ?", photo, photo != nil, id)
		return err
	})
}

// SetDrawnCover keeps the cover drawn of the tracks key names, unless the
// owner has set one meanwhile.
func (s *Store) SetDrawnCover(ctx context.Context, id int64, key string, photo []byte) error {
	if _, err := s.db.ExecContext(ctx, "UPDATE music_playlists SET cover_photo = ?, cover_key = ? WHERE id = ? AND own_cover = 0", photo, key, id); err != nil {
		return fmt.Errorf("music library: the cover of a playlist: %w", err)
	}
	return nil
}
