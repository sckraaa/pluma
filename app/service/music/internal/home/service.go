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

// Package home makes what the Music section offers a listener by itself
// (task 138, ADR 0077 §5): the charts, the personal mixes, the new releases
// and the radio, and puts the home screen together.
//
// The charts and the personal lists are made by a job in the background
// (Run) from the charts of countries and the radio of the engine and from
// the libraries and histories of the users, and kept in MySQL
// (musiclibrary.List): the home screen and the charts are read from there
// alone, the engine up or not. The radio is asked of the engine as it is
// played.
package home

import (
	"context"
	"errors"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

// ErrNotFound is a track, an artist or a playlist that is not there, or a
// playlist that is not the listener's.
var ErrNotFound = errors.New("home: no such item")

// Home makes and reads the lists.
type Home struct {
	registry *registry.Registry
	library  *musiclibrary.Store
	engine   *engine.Client

	cis, world   []source
	minListeners int

	now func() time.Time
	// again is the pause before a country's chart is asked for once more
	// (chartAgain).
	again time.Duration

	// The state of the job, used by its goroutine alone: merged is set once
	// the charts were merged with the settings of this process, plumaAt is
	// when the chart of Pluma was made, emptyAt when a country had none.
	merged  bool
	plumaAt time.Time
	emptyAt map[string]time.Time
}

// New returns the lists over the registry, the libraries and the engine.
func New(c Charts, r *registry.Registry, l *musiclibrary.Store, e *engine.Client) (*Home, error) {
	h := &Home{registry: r, library: l, engine: e, minListeners: c.MinListeners, now: time.Now, again: chartAgain, emptyAt: map[string]time.Time{}}
	if h.minListeners == 0 {
		h.minListeners = DefaultMinListeners
	}
	if h.minListeners < 2 {
		return nil, errors.New("music: charts: MinListeners under 2 would show what one user plays")
	}
	var err error
	if h.cis, err = parseSources(c.CIS, DefaultCIS); err != nil {
		return nil, err
	}
	if h.world, err = parseSources(c.World, DefaultWorld); err != nil {
		return nil, err
	}
	return h, nil
}

// register puts songs of the engine into the registry and returns them as
// songs to arrange, in their order, each once.
func (h *Home) register(ctx context.Context, songs []engine.Song) ([]song, error) {
	ids, err := h.registry.RegisterSongs(ctx, songs)
	if err != nil {
		return nil, err
	}
	names, err := h.registry.Names(ctx, ids)
	if err != nil {
		return nil, err
	}
	return namedSongs(ids, names), nil
}

// namedSongs are the tracks of ids as songs, each once; one the source has
// no recording of is left out.
func namedSongs(ids []int64, names map[int64]*registry.Name) []song {
	out := make([]song, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		n := names[id]
		if n == nil || n.Unavailable || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, song{id: id, title: n.Title, performer: n.Performer})
	}
	return out
}

func songIDs(list []song) []int64 {
	out := make([]int64, 0, len(list))
	for _, s := range list {
		out = append(out, s.id)
	}
	return out
}
