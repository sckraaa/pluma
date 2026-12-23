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
	"strings"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
)

const (
	// findAgainRows is how many rows of a search are looked at for an album
	// or an artist the engine no longer knows.
	findAgainRows = 10
	// findAgainSongs is the same for a track whose ids it no longer plays.
	// Asked for 12 songs or fewer the engine looks through its own library
	// alone, which is empty here (seen on the stand of 2026-12-22; albums
	// and artists have no such bound): as many as the search asks for
	// (search.counts).
	findAgainSongs = 20
)

// TrackEngineIDs returns the ids the engine knows the track by, the one it
// is asked by first; none for a track the registry does not have. One it was
// never asked for is looked for now, with ErrUnavailable when it is away.
func (r *Registry) TrackEngineIDs(ctx context.Context, id int64) ([]string, error) {
	var first string
	err := r.db.QueryRowContext(ctx, "SELECT engine_id FROM music_tracks WHERE id = ?", id).Scan(&first)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("registry: track %d: %w", id, err)
	}
	ids, err := r.engineIDs(ctx, kindTrack, id, first)
	if err != nil || len(ids) > 0 {
		return ids, err
	}
	// A track of a list moved from another service (RegisterListed): the
	// engine is asked for it when somebody plays it.
	if err := r.FindTrackAgain(ctx, id); err != nil {
		return nil, err
	}
	return r.engineIDs(ctx, kindTrack, id, "")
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
	res, err := r.engine.Search(ctx, performer+" "+title, engine.Counts{Songs: findAgainSongs})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	_, err = r.RegisterSongs(ctx, res.Songs)
	return err
}

// FindVideo returns the video of the recording of the track in YouTube Music,
// empty when it has none: for a track the engine does not know, or knows of
// another length only. The song is of the same names, the same take and about
// the same length; of several the one by the most of its people, then the
// nearest in length.
func (r *Registry) FindVideo(ctx context.Context, id int64) (string, error) {
	if r.catalogs == nil {
		return "", nil
	}
	var s wanted
	err := r.db.QueryRowContext(ctx, "SELECT title, performer, credits, duration FROM music_tracks WHERE id = ?", id).Scan(&s.title, &s.performer, &s.credits, &s.seconds)
	if err != nil {
		return "", fmt.Errorf("registry: track %d: %w", id, err)
	}
	list, err := r.catalogs.Songs(ctx, s.performer+" "+s.title)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	video, shared, off := "", 0, int32(0)
	for _, v := range list {
		if v.ID == "" || !s.titled(v.Title) || !s.long(v.Seconds) {
			continue
		}
		have, away := s.shared(strings.Join(v.Artists, ", ")+", "+featured(v.Title)), max(v.Seconds-s.seconds, s.seconds-v.Seconds)
		if have > shared || have == shared && have > 0 && away < off {
			video, shared, off = v.ID, have, away
		}
	}
	return video, nil
}

// findAlbumAgain searches the engine for the album by its names and returns
// the id it has now, which the registry keeps for the next time.
func (r *Registry) findAlbumAgain(ctx context.Context, a *Album) (string, error) {
	res, err := r.engine.Search(ctx, a.Performer+" "+a.Title, engine.Counts{Albums: findAgainRows})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	want := identity.AlbumKey(a.Performer, a.Title)
	for i := range res.Albums {
		al := &res.Albums[i]
		if al.ID != "" && (identity.AlbumKey(albumPerformer(al), al.Name) == want || identity.AlbumKey(al.MainArtist().Name, al.Name) == want) {
			return al.ID, r.replaceEngineID(ctx, kindAlbum, "music_albums", a.ID, al.ID)
		}
	}
	return "", errForgotten
}

// findArtistAgain is findAlbumAgain for an artist.
func (r *Registry) findArtistAgain(ctx context.Context, a *Artist) (string, error) {
	res, err := r.engine.Search(ctx, a.Name, engine.Counts{Artists: findAgainRows})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	want := identity.ArtistKey(a.Name)
	for i := range res.Artists {
		ar := &res.Artists[i]
		if ar.ID != "" && identity.ArtistKey(ar.Name) == want {
			return ar.ID, r.replaceEngineID(ctx, kindArtist, "music_artists", a.ID, ar.ID)
		}
	}
	return "", errForgotten
}

// replaceEngineID has the item asked for by another id of the engine, its
// cover too, which is tried again if the engine had none by the old one.
func (r *Registry) replaceEngineID(ctx context.Context, kind int, table string, id int64, engineID string) error {
	if _, err := r.db.ExecContext(ctx,
		"UPDATE "+table+" SET cover_state = IF(cover_state = ?, cover_state, 0), engine_id = ? WHERE id = ?", //nolint:gosec // table is a constant of this package
		coverStored, engineID, id); err != nil {
		return fmt.Errorf("registry: the engine id of %s %d: %w", table, id, err)
	}
	return r.addRef(ctx, r.db, kind, engineID, id)
}
