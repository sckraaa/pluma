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

// findAgainSongs is how many songs of a search are looked at for a track
// whose ids the engine no longer plays.
const findAgainSongs = 10

// TrackEngineIDs returns the ids the engine knows the track by, the one it
// is asked by first; none for a track the registry does not have.
func (r *Registry) TrackEngineIDs(ctx context.Context, id int64) ([]string, error) {
	var first string
	err := r.db.QueryRowContext(ctx, "SELECT engine_id FROM music_tracks WHERE id = ?", id).Scan(&first)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("registry: track %d: %w", id, err)
	}
	return r.engineIDs(ctx, kindTrack, id, first)
}

// FindTrackAgain searches the catalog for the track by its names and
// registers what it finds: a song that is this track (by its identity, as
// any registered song) gives it another id of the engine, which
// TrackEngineIDs then returns.
func (r *Registry) FindTrackAgain(ctx context.Context, id int64) error {
	var title, performer string
	err := r.db.QueryRowContext(ctx, "SELECT title, performer FROM music_tracks WHERE id = ?", id).Scan(&title, &performer)
	if err != nil {
		return fmt.Errorf("registry: track %d: %w", id, err)
	}
	songs, err := r.engine.SearchSongs(ctx, performer+" "+title, findAgainSongs)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	_, err = r.RegisterSongs(ctx, songs)
	return err
}
