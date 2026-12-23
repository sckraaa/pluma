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

package signin

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicsignin"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

const user = 7

type source func(ctx context.Context) (*clips.Library, error)

func (s source) Library(ctx context.Context, service, code, redirect string) (*clips.Library, error) {
	if service != musicsignin.YouTube || code != "code" || redirect != "https://o.example" {
		return nil, errors.New("not what the service gave")
	}
	return s(ctx)
}

type kept struct {
	mu    sync.Mutex
	lists []musiclibrary.NewTransfer
	err   error
}

func (k *kept) AddTransfers(_ context.Context, id int64, lists []musiclibrary.NewTransfer) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if id != user {
		return errors.New("another user")
	}
	if k.err == nil {
		k.lists = lists
	}
	return k.err
}

// begin takes a sign-in to where the library is read.
func begin(t *testing.T, from source, to *kept) (*Reader, string, *int) {
	t.Helper()
	ctx := context.Background()
	store := musicsignin.NewStore(kv.NewStore(kv.KvConf{cache.NodeConf{
		RedisConf: redis.RedisConf{Host: miniredis.RunT(t).Addr(), Type: redis.NodeType, DisableIdentity: true},
		Weight:    100,
	}}))
	woken := 0
	r := New(nil, store, from, to, func() { woken++ })
	in, err := store.Create(ctx, user, musicsignin.YouTube)
	if err != nil {
		t.Fatal(err)
	}
	browser, err := musicsignin.Secret()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Open(ctx, in.ID, browser, "https://o.example"); err != nil {
		t.Fatal(err)
	}
	ticket, err := store.Return(ctx, in.ID, browser, "code")
	if err != nil {
		t.Fatal(err)
	}
	g, err := store.Take(ctx, user, in.ID, ticket)
	if err != nil {
		t.Fatal(err)
	}
	r.Begin(user, in.ID, g)
	return r, in.ID, &woken
}

func list(title, source string, favorites bool, tracks ...string) clips.List {
	l := clips.List{Title: title, Source: source, Favorites: favorites, Total: len(tracks)}
	for _, name := range tracks {
		l.Tracks = append(l.Tracks, struct {
			Title   string `json:"title"`
			Artist  string `json:"artist"`
			Seconds int32  `json:"seconds"`
			Video   string `json:"video"`
		}{Title: name, Artist: "Band", Video: "v" + name})
	}
	return l
}

func TestReader(t *testing.T) {
	full := &clips.Library{Lists: []clips.List{list("", "youtube:LM", true, "One", "Two"), list("Road", "youtube:PL1", false, "Three"), list("Empty", "youtube:PL2", false)}}
	short := *full
	short.Error = "partial"
	for name, c := range map[string]struct {
		lib   *clips.Library
		err   error
		keep  error
		done  bool
		why   string
		lists int
	}{
		"whole":    {lib: full, done: true, lists: 2},
		"partial":  {lib: &short, done: true, why: musicsignin.ErrorPartial, lists: 2},
		"empty":    {lib: &clips.Library{}, why: musicsignin.ErrorEmpty},
		"refused":  {err: clips.ErrRefused, why: musicsignin.ErrorRefused},
		"limited":  {err: clips.ErrLimited, why: musicsignin.ErrorLimited},
		"away":     {err: clips.ErrUnavailable, why: musicsignin.ErrorFailed},
		"too much": {lib: full, keep: musiclibrary.ErrTooMany, why: musicsignin.ErrorTooMuch},
	} {
		t.Run(name, func(t *testing.T) {
			to := &kept{err: c.keep}
			r, id, woken := begin(t, func(context.Context) (*clips.Library, error) { return c.lib, c.err }, to)
			r.running.Wait()
			got, err := r.Store.Get(context.Background(), user, id)
			if err != nil || got.Reading || got.Done != c.done || got.Error != c.why {
				t.Fatalf("%+v, %v", got, err)
			}
			if len(to.lists) != c.lists || (*woken == 1) != c.done {
				t.Fatalf("%d lists, woken %d times", len(to.lists), *woken)
			}
			if c.lists > 0 && (!to.lists[0].Favorites || to.lists[0].Source != "youtube:LM" || len(to.lists[0].Names) != 2 || to.lists[0].Names[1].Video != "vTwo" || to.lists[1].Title != "Road") {
				t.Errorf("the lists: %+v", to.lists)
			}
		})
	}
}

// A service that stops says that the library was not read.
func TestReaderStops(t *testing.T) {
	reading := make(chan struct{})
	r, id, _ := begin(t, func(ctx context.Context) (*clips.Library, error) {
		close(reading)
		<-ctx.Done()
		return nil, ctx.Err()
	}, &kept{})
	select {
	case <-reading:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing is read")
	}
	// Another sign-in of the same person meanwhile reads nothing.
	second, err := r.Store.Create(context.Background(), user, musicsignin.YouTube)
	if err != nil {
		t.Fatal(err)
	}
	r.Begin(user, second.ID, nil)
	r.Stop()
	if got, err := r.Store.Get(context.Background(), user, id); err != nil || got.Reading || got.Error != musicsignin.ErrorFailed {
		t.Errorf("%+v, %v", got, err)
	}
}
