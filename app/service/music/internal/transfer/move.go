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

package transfer

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/search"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
	"golang.org/x/sync/errgroup"
)

const (
	// lookEvery is how often the worker looks for lists by itself; a new
	// list wakes it at once.
	lookEvery = time.Minute
	// turn is how many names of a list are looked for before the next list
	// has its turn, together at once: people wait for the engine too.
	turn     = 12
	together = 3
	// restAfter is how long the worker leaves the catalog alone when it does
	// not answer.
	restAfter = 30 * time.Second
	// findTimeout bounds the search of a name.
	findTimeout = time.Minute
	// near is by how many seconds a recording may be longer or shorter than
	// the one asked for and still be taken before the others.
	near = 12
	// stuckAfter is after how many turns in a row without one answer the
	// names of a turn count as failed: half an hour of a catalog that is
	// away is waited out, a list of names it never answers is not kept
	// forever.
	stuckAfter = 60
)

var metricTracks = metric.NewCounterVec(&metric.CounterVecOpts{
	Namespace: "music",
	Name:      "transfer_tracks_total",
	Help:      "Tracks of the lists moved from other services, by result: moved, missing, failed.",
	Labels:    []string{"result"},
})

// Searcher finds in the catalog (*search.Searcher).
type Searcher interface {
	Whole(ctx context.Context, query string) (*search.Answer, error)
}

// Catalog reads tracks of the registry (*registry.Registry).
type Catalog interface {
	Tracks(ctx context.Context, ids []int64) ([]*registry.Track, error)
}

// Mover moves the lists.
type Mover struct {
	library *musiclibrary.Store
	search  Searcher
	catalog Catalog
	wake    chan struct{}
	rest    time.Duration
	// stuck counts the turns in a row a list got no answer in; Run's alone.
	stuck map[int64]int
}

// New returns a Mover; Run makes it work.
func New(library *musiclibrary.Store, s Searcher, c Catalog) *Mover {
	return &Mover{library: library, search: s, catalog: c, wake: make(chan struct{}, 1), rest: restAfter, stuck: map[int64]int{}}
}

// Wake tells that there is a new list.
func (m *Mover) Wake() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Run moves the lists people gave until ctx ends, also those a restart of the
// service broke off.
func (m *Mover) Run(ctx context.Context) {
	for ctx.Err() == nil {
		busy, err := m.round(ctx)
		wait := lookEvery
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			logx.Errorf("music: moving lists: %v", err)
			wait = m.rest
		case busy:
			continue
		}
		if err := m.library.DropOldTransfers(ctx); err != nil && ctx.Err() == nil {
			logx.Errorf("music: %v", err)
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-t.C:
		case <-m.wake:
		}
		t.Stop()
	}
}

// round gives each waiting list of each user a turn and tells whether there
// was one. The users take turns too: of each only the oldest list goes on.
func (m *Mover) round(ctx context.Context) (bool, error) {
	list, err := m.library.WaitingTransfers(ctx)
	if err != nil {
		return false, err
	}
	served := map[int64]bool{}
	for _, t := range list {
		if served[t.UserID] {
			continue
		}
		served[t.UserID] = true
		if err := m.serve(ctx, t); err != nil {
			return true, err
		}
	}
	return len(list) > 0, nil
}

func (m *Mover) serve(ctx context.Context, t *musiclibrary.Transfer) error {
	names, err := m.library.NextNames(ctx, t.ID, turn)
	if err != nil {
		return err
	}
	found := make([]musiclibrary.TransferFound, len(names))
	var answered atomic.Int32
	g := errgroup.Group{}
	g.SetLimit(together)
	for i, n := range names {
		g.Go(func() error {
			fctx, cancel := context.WithTimeout(ctx, findTimeout)
			defer cancel()
			id, err := m.find(fctx, Track{Title: n.Title, Artist: n.Artist, Seconds: n.Seconds})
			found[i] = musiclibrary.TransferFound{Position: n.Position, Track: id, Failed: err != nil}
			if err == nil {
				answered.Add(1)
			}
			return err
		})
	}
	failed := g.Wait()
	if ctx.Err() != nil {
		return ctx.Err() // of a stop, nothing is written
	}
	if failed != nil && answered.Load() == 0 {
		if m.stuck[t.ID]++; m.stuck[t.ID] < stuckAfter {
			return failed
		}
	}
	delete(m.stuck, t.ID)
	if err := m.library.MoveFound(ctx, t, found); errors.Is(err, musiclibrary.ErrTransfer) {
		// The playlist was deleted: its owner does not want the list.
		if err := m.library.DeleteTransfer(ctx, t.UserID, t.ID); err != nil && !errors.Is(err, musiclibrary.ErrTransfer) {
			return err
		}
		return nil
	} else if err != nil {
		return err
	}
	for _, f := range found {
		switch {
		case f.Failed:
			metricTracks.Inc("failed")
		case f.Track == 0:
			metricTracks.Inc("missing")
		default:
			metricTracks.Inc("moved")
		}
	}
	return nil
}

// find returns the track of the catalog that t is, 0 without one.
func (m *Mover) find(ctx context.Context, t Track) (int64, error) {
	artists := performers(t.Artist)
	core, version := identity.SplitTitle(t.Title)
	if core == "" {
		core = t.Title
	}
	query := core
	if len(artists) > 0 {
		query = artists[0] + " " + core
	}
	if version != identity.VersionNone {
		query += " " + string(version)
	}
	queries := []string{query}
	if whole := strings.TrimSpace(t.Artist + " " + t.Title); !strings.EqualFold(whole, query) {
		queries = append(queries, whole)
	}
	for _, q := range queries {
		a, err := m.search.Whole(ctx, q)
		if err != nil {
			return 0, err
		}
		ids := make([]int64, len(a.Tracks))
		for i, r := range a.Tracks {
			ids[i] = r.ID
		}
		tracks, err := m.catalog.Tracks(ctx, ids)
		if err != nil {
			return 0, err
		}
		if id := choose(t, tracks); id != 0 {
			return id, nil
		}
	}
	return 0, nil
}

// choose returns the track of list that is t: of the same name, the same take
// and an artist of t. Among those the first one of about its length, or the
// one nearest to it.
func choose(t Track, list []*registry.Track) int64 {
	core, version := identity.SplitTitle(t.Title)
	artists := performers(t.Artist)
	var best int64
	var bestOff int32
	for _, c := range list {
		name, take := identity.SplitTitle(c.Title)
		if take != version || !same(name, core) || !share(artists, performers(c.Performer)) {
			continue
		}
		off := int32(0)
		if t.Seconds > 0 && c.Duration > 0 {
			if off = max(c.Duration-t.Seconds, t.Seconds-c.Duration); off <= near {
				off = 0
			}
		}
		if best == 0 || off < bestOff {
			best, bestOff = c.ID, off
		}
	}
	return best
}

// same tells whether two names are one, however they are spelled.
func same(a, b string) bool {
	if x, y := identity.Normalize(a), identity.Normalize(b); x == y && x != "" {
		return true
	}
	x, y := musicquery.SearchKey(a), musicquery.SearchKey(b)
	return x == y && x != ""
}

func share(a, b []string) bool {
	if len(a) == 0 {
		return true // the list names no artist
	}
	for _, x := range a {
		for _, y := range b {
			if same(x, y) {
				return true
			}
		}
	}
	return false
}

// apart are what services put between the performers of a track.
var apart = strings.NewReplacer(";", "\n", ", ", "\n", " & ", "\n", " x ", "\n", " X ", "\n", " и ", "\n", " and ", "\n", " feat. ", "\n", " ft. ", "\n", " feat ", "\n")

// performers are everybody s names, and s itself: "Simon & Garfunkel" are
// one.
func performers(s string) []string {
	var out []string
	for _, p := range strings.Split(apart.Replace(s), "\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) > 1 {
		out = append(out, strings.TrimSpace(s))
	}
	return out
}
