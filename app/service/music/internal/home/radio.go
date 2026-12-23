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

package home

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
)

// SeedKind is what a radio starts from.
type SeedKind int

const (
	SeedTrack SeedKind = iota
	SeedArtist
	SeedPlaylist
)

const (
	// RadioTracks is how many tracks a radio has when a client names no
	// limit, MaxRadioTracks the most: the engine gives 50 and some of them
	// are left out.
	RadioTracks    = 30
	MaxRadioTracks = 50

	// playlistSeeds is how many tracks of a playlist its radio starts from,
	// playlistSeedTime how long the first ones may take before the others
	// are left out: the listener waits.
	playlistSeeds    = 3
	playlistSeedTime = 6 * time.Second
	// maxSeedIDs bounds the ids of the engine one seed is tried by.
	maxSeedIDs = 3
	// playlistPart is how many tracks of a playlist are looked at.
	playlistPart = 1000
)

// Radio returns at most limit tracks to play after a track, an artist or a
// playlist of the library of userID. The engine suggests them, arrange puts
// them in order. registry.ErrUnavailable is an engine that does not answer;
// a seed it knows nothing like gives no tracks.
func (h *Home) Radio(ctx context.Context, userID int64, kind SeedKind, id int64, limit int) ([]*registry.Track, error) {
	if limit <= 0 {
		limit = RadioTracks
	}
	limit = min(limit, MaxRadioTracks)
	var (
		candidates []song
		a          = arrangement{limit: limit, perAct: max(2, (limit+9)/10), perSeed: max(2, limit/5), titles: map[string]bool{}}
		err        error
	)
	switch kind {
	case SeedTrack:
		candidates, err = h.trackRadio(ctx, id, &a)
	case SeedArtist:
		candidates, err = h.artistRadio(ctx, id, &a)
	case SeedPlaylist:
		candidates, err = h.playlistRadio(ctx, userID, id, &a)
	default:
		return nil, fmt.Errorf("home: radio of a seed of kind %d", kind)
	}
	if err != nil {
		return nil, err
	}
	return h.registry.Tracks(ctx, songIDs(arrange(candidates, a)))
}

func (h *Home) trackRadio(ctx context.Context, id int64, a *arrangement) ([]song, error) {
	names, err := h.registry.Names(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	n := names[id]
	if n == nil {
		return nil, ErrNotFound
	}
	a.seed = lead(n.Performer)
	a.titles[song{title: n.Title}.titleKey()] = true
	return h.like(ctx, n)
}

// like are the songs the engine suggests after a track; when it has none for
// the track, those after its artist.
func (h *Home) like(ctx context.Context, n *registry.Name) ([]song, error) {
	ids, err := h.registry.TrackEngineIDs(ctx, n.ID)
	if err != nil {
		return nil, err
	}
	list, err := h.similar(ctx, ids)
	if err != nil || len(list) > 0 || n.ArtistID == 0 {
		return list, err
	}
	if ids, _, err = h.registry.ArtistEngineIDs(ctx, n.ArtistID); err != nil {
		return nil, err
	}
	return h.similar(ctx, ids)
}

func (h *Home) artistRadio(ctx context.Context, id int64, a *arrangement) ([]song, error) {
	artists, err := h.registry.Artists(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(artists) == 0 {
		return nil, ErrNotFound
	}
	a.seed = lead(artists[0].Name)
	ids, _, err := h.registry.ArtistEngineIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	list, err := h.similar(ctx, ids)
	if err != nil || len(list) > 0 {
		return list, err
	}
	// An artist the engine forgot may be known by a track.
	top, err := h.registry.KnownTopTracks(ctx, id)
	if err != nil || len(top) == 0 {
		return nil, err
	}
	if ids, err = h.registry.TrackEngineIDs(ctx, top[0].ID); err != nil {
		return nil, err
	}
	return h.similar(ctx, ids)
}

// playlistRadio joins the radios of some tracks of the playlist, others
// each time, without its own tracks.
func (h *Home) playlistRadio(ctx context.Context, userID, id int64, a *arrangement) ([]song, error) {
	has, err := h.library.HasPlaylist(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, ErrNotFound
	}
	tracks, err := h.library.PlaylistTracks(ctx, id, 0, playlistPart)
	if err != nil {
		return nil, err
	}
	names, err := h.registry.Names(ctx, tracks)
	if err != nil {
		return nil, err
	}
	own := namedSongs(tracks, names)
	for _, s := range own {
		a.titles[s.titleKey()] = true
	}
	start := h.now()
	var lists [][]song
	for _, i := range rand.Perm(len(own))[:min(playlistSeeds, len(own))] { //nolint:gosec // an order of songs, not a secret
		list, err := h.like(ctx, names[own[i].id])
		if err != nil {
			if len(lists) > 0 && errors.Is(err, registry.ErrUnavailable) {
				break
			}
			return nil, err
		}
		if len(list) > 0 {
			lists = append(lists, list)
		}
		if h.now().Sub(start) > playlistSeedTime {
			break
		}
	}
	return interleave(lists...), nil
}

// similar asks the engine for the songs like an item by each of its ids in
// turn until one gives some, and registers them.
func (h *Home) similar(ctx context.Context, ids []string) ([]song, error) {
	for _, id := range ids[:min(len(ids), maxSeedIDs)] {
		if strings.HasPrefix(id, registry.UploadPrefix) {
			continue // an upload of YouTube: the engine does not know it
		}
		songs, err := h.engine.Similar(ctx, id, engine.MaxSimilar)
		switch {
		case errors.Is(err, engine.ErrNotFound):
			continue
		case err != nil:
			return nil, fmt.Errorf("%w: %w", registry.ErrUnavailable, err)
		case len(songs) > 0:
			return h.register(ctx, songs)
		}
	}
	return nil, nil
}
