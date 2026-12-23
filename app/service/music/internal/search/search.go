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

// Package search answers plumaMusic.search (task 136, ADR 0077 §5): it asks
// the engine for the variants of a query and the registry for what is known
// by those names, has pkg/musicquery rank them together, and keeps the
// answer in Redis for a while. Every row it gives is an item of the
// registry.
//
// An answer is the same for everybody. What is the user's own is found apart
// (Own) and put in front of it (Before).
//
// A slow or failing engine leaves the registry: what is known by the names
// asked for is found all the same. What anybody searches for is not logged,
// and Redis has the hash of a query, never its text.
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"golang.org/x/sync/singleflight"
)

const (
	// known is how many records of a kind the registry adds to the rows of
	// the engine, or answers alone.
	known = 50
	// ownRows is how many records of a kind of the user's library are found.
	ownRows = 100
	// askTimeout bounds one search with all its variants. It goes on
	// without the request that started it.
	askTimeout = 45 * time.Second
	// fresh is how long an answer is given without looking again: new songs
	// come out by the day.
	fresh = time.Hour
	// cacheTimeout bounds one call of Redis: it answers at once or, when it
	// is away, the client would try for seconds.
	cacheTimeout = 250 * time.Millisecond
)

// counts are the rows one search of the engine asks for: those the ranking
// was measured with (music-prototype eval/run_eval.py).
var counts = engine.Counts{Songs: 20, Albums: 10, Artists: 10}

// ErrUnavailable is an engine that did not answer while the registry knows
// nothing by the names asked for.
var ErrUnavailable = fmt.Errorf("search: %w", registry.ErrUnavailable)

// errSlow stands for the engine where it is not waited for.
var errSlow = errors.New("search: the engine is not waited for")

// Engine is the search of the engine (*engine.Client).
type Engine interface {
	Search(ctx context.Context, query string, n engine.Counts) (*engine.SearchResult, error)
}

// Catalog is the registry (*registry.Registry).
type Catalog interface {
	RegisterUpload(ctx context.Context, v clips.Video) (int64, error)
	RegisterSearch(ctx context.Context, res *engine.SearchResult) (tracks, albums, artists []int64, err error)
	Search(ctx context.Context, words []string, user int64, limit int) (musicquery.Results, error)
}

// Row is an item of an answer: its id in the registry, and whether its own
// names have every word of the query (musicquery.Answer.Named).
type Row struct {
	ID    int64 `json:"i"`
	Named bool  `json:"n,omitempty"`
}

// Answer is what is found, the best first in each kind.
type Answer struct {
	Tracks  []Row `json:"t,omitempty"`
	Albums  []Row `json:"l,omitempty"`
	Artists []Row `json:"r,omitempty"`
	// At is when it was found, in unix seconds: an answer older than
	// fresh is given and found anew.
	At int64 `json:"a,omitempty"`
}

func (a *Answer) empty() bool { return len(a.Tracks)+len(a.Albums)+len(a.Artists) == 0 }

// Searcher answers searches.
type Searcher struct {
	engine  Engine
	catalog Catalog
	kv      kv.Store
	wait    time.Duration
	asks    singleflight.Group
	texts   singleflight.Group
	// outside finds what the engine cannot, nil without it.
	outside Outside
}

// UseOutside has the songs looked for outside the catalog too.
func (s *Searcher) UseOutside(o Outside) { s.outside = o }

// New returns a Searcher that waits for the engine at most wait and keeps
// its answers in store.
func New(e Engine, c Catalog, store kv.Store, wait time.Duration) *Searcher {
	return &Searcher{engine: e, catalog: c, kv: store, wait: wait}
}

// Find answers query for anybody. When the engine fails or is slower than
// the wait, the answer is what the registry knows, ErrUnavailable if that is
// nothing; the search itself goes on, and the next one finds its rows.
func (s *Searcher) Find(ctx context.Context, query string) (*Answer, error) {
	key := musicquery.AnswerCacheKey(query)
	var cached Answer
	if s.read(ctx, key, &cached) {
		metricSearches.Inc("cached")
		if time.Since(time.Unix(cached.At, 0)) > fresh {
			s.start(ctx, key, query)
		}
		return &cached, nil
	}
	ch := s.start(ctx, key, query)
	t := time.NewTimer(s.wait)
	defer t.Stop()
	select {
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.(*Answer), nil
	case <-t.C:
		return s.ask(ctx, query, errSlow)
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
	}
}

// Known returns the tracks of the registry by the names of query. Nobody
// outside is asked.
func (s *Searcher) Known(ctx context.Context, query string) ([]int64, error) {
	found, err := s.catalog.Search(ctx, musicquery.KeyWords(query), 0, counts.Songs)
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(found.Songs))
	for _, r := range found.Songs {
		id, err := strconv.ParseInt(r.ID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("search: a row of the registry: %w", err)
		}
		out = append(out, id)
	}
	return out, nil
}

// start makes the search once for all who ask for it, beside the request.
func (s *Searcher) start(ctx context.Context, key, query string) <-chan singleflight.Result {
	return s.asks.DoChan(key, func() (any, error) {
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), askTimeout)
		defer cancel()
		return s.ask(actx, query, nil)
	})
}

// ask makes the search; with an error of the engine given it is not asked.
func (s *Searcher) ask(ctx context.Context, query string, engineErr error) (*Answer, error) {
	src := newSource(s, 0, known)
	src.engineErr = engineErr
	var refused atomic.Bool
	line, remixes := none[sung](), none[Row]()
	if engineErr == nil {
		line, remixes = s.lookOutside(ctx, query, &refused)
		// The second spelling is asked for beside the first: most queries
		// that need one need just it.
		if v := musicquery.Variants(query); len(v) > 1 {
			go func() { _, _ = s.rows(ctx, v[1].Text) }()
		}
	}
	ranked, err := musicquery.Search(ctx, src, query)
	if err == nil {
		err = ranked.Incomplete // of the registry: source keeps those of the engine
	}
	var out *Answer
	if err == nil {
		out, err = src.answer(ctx, ranked)
	}
	if err == nil {
		found := extra{}
		at := time.Now().Unix()
		select {
		case found.remixes = <-remixes:
		case <-time.After(remixWait(query)):
			at = 0 // the next one asks again and finds them
		}
		switch {
		case !ranked.Confident:
			found.line = tracks(<-line, false)
		case titled(query, ranked):
			select {
			case songs := <-line:
				found.line = tracks(songs, true)
			case <-time.After(titledWait):
				at = 0
			}
		}
		out.join(query, found)
		if refused.Load() {
			at = 0
		}
		out.At = at
	}
	switch {
	case err != nil:
		metricSearches.Inc("error")
		return nil, err
	case src.engineErr == nil:
		metricSearches.Inc("found")
		s.write(ctx, musicquery.AnswerCacheKey(query), out, musicquery.CacheTTL)
	case out.empty():
		metricSearches.Inc("unavailable")
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, src.engineErr)
	default:
		metricSearches.Inc("known")
		logx.WithContext(ctx).Infof("search: answered without the engine: %v", src.engineErr)
	}
	return out, nil
}

// Own returns what the library of user has by the names of query, the best
// first. It asks the registry alone.
func (s *Searcher) Own(ctx context.Context, user int64, query string) (*Answer, error) {
	src := newSource(s, user, ownRows)
	variants := musicquery.Variants(query)
	var found musicquery.Results
	for _, v := range variants {
		if err := src.known(ctx, v.Text, &found); err != nil {
			return nil, err
		}
	}
	return answerOf(musicquery.Rank(query, variants, found), nil, nil, nil)
}

// Before returns the ids of rows with the user's own first: those of own,
// and the named rows that are among saved, the ids of the library, which
// the query found through a typo. Everything else keeps its order.
func Before(own, rows []Row, saved []int64) []int64 {
	inLibrary := make(map[int64]bool, len(saved))
	for _, id := range saved {
		inLibrary[id] = true
	}
	out := make([]int64, 0, len(own)+len(rows))
	seen := make(map[int64]bool, len(own)+len(rows))
	add := func(id int64) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, r := range own {
		add(r.ID)
	}
	for _, r := range rows {
		if r.Named && inLibrary[r.ID] {
			add(r.ID)
		}
	}
	for _, r := range rows {
		add(r.ID)
	}
	return out
}

// rows are the rows of the engine for text, from Redis when they are there.
func (s *Searcher) rows(ctx context.Context, text string) (*engine.SearchResult, error) {
	key := musicquery.EngineCacheKey(text)
	res := &engine.SearchResult{}
	if s.read(ctx, key, res) {
		return res, nil
	}
	v, err, _ := s.texts.Do(key, func() (any, error) {
		res, err := s.engine.Search(ctx, text, counts)
		if err == nil {
			s.write(ctx, key, res, fresh/2)
		}
		return res, err
	})
	if err != nil {
		return nil, err
	}
	return v.(*engine.SearchResult), nil
}

// read reads what is kept under key into v and tells whether there was
// anything. Redis only saves work: without it the search goes on.
func (s *Searcher) read(ctx context.Context, key string, v any) bool {
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	data, err := s.kv.GetCtx(ctx, key)
	if err != nil {
		logx.WithContext(ctx).Errorf("search: reading the cache: %v", err)
		return false
	}
	if data == "" {
		return false
	}
	if err := json.Unmarshal([]byte(data), v); err != nil {
		logx.WithContext(ctx).Errorf("search: a value of the cache: %v", err)
		return false
	}
	return true
}

func (s *Searcher) write(ctx context.Context, key string, v any, ttl time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	data, err := json.Marshal(v)
	if err == nil {
		err = s.kv.SetexCtx(ctx, key, string(data), int(ttl/time.Second))
	}
	if err != nil {
		logx.WithContext(ctx).Errorf("search: writing the cache: %v", err)
	}
}
