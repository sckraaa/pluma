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

// Package signin moves here the whole library of a person who signed in to
// another music service (task 166, pkg/musicsignin): the library is read
// beside the requests and its lists are handed to the transfers.
package signin

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/transfer"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicsignin"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/threading"
)

const (
	// endTimeout bounds the word of how it ended.
	endTimeout = 5 * time.Second
)

// Source reads libraries (*clips.Client).
type Source interface {
	Library(ctx context.Context, service, code, redirect string) (*clips.Library, error)
}

// Transfers keeps lists to be moved (*musiclibrary.Store).
type Transfers interface {
	AddTransfers(ctx context.Context, userID int64, lists []musiclibrary.NewTransfer) error
}

// Reader reads them.
type Reader struct {
	Services []musicsignin.Service
	Store    *musicsignin.Store

	source  Source
	library Transfers
	wake    func()

	ctx     context.Context
	stop    context.CancelFunc
	mu      sync.Mutex
	stopped bool
	users   map[int64]bool // whose libraries are being read
	running sync.WaitGroup
}

// New returns a Reader; wake is called when lists wait to be moved.
func New(services []musicsignin.Service, store *musicsignin.Store, source Source, library Transfers, wake func()) *Reader {
	r := &Reader{Services: services, Store: store, source: source, library: library, wake: wake, users: map[int64]bool{}}
	r.ctx, r.stop = context.WithCancel(context.Background())
	return r
}

// Begin reads the library of the grant for user; id is the sign-in it is of.
// A person has one read at a time: a second reading of the same account would
// end with the first, whose token Google takes back with all the others.
func (r *Reader) Begin(user int64, id string, g *musicsignin.Grant) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped || r.users[user] {
		r.end(id, false, musicsignin.ErrorFailed)
		return
	}
	r.users[user] = true
	r.running.Add(1)
	threading.GoSafe(func() {
		defer r.running.Done()
		defer func() {
			r.mu.Lock()
			delete(r.users, user)
			r.mu.Unlock()
		}()
		done, why := false, musicsignin.ErrorFailed
		defer func() { r.end(id, done, why) }()
		done, why = r.read(user, g)
	})
}

// Stop ends the readings and waits for them.
func (r *Reader) Stop() {
	r.mu.Lock()
	r.stopped = true
	r.mu.Unlock()
	r.stop()
	r.running.Wait()
}

func (r *Reader) end(id string, done bool, why string) {
	ctx, cancel := context.WithTimeout(context.Background(), endTimeout)
	defer cancel()
	if err := r.Store.End(ctx, id, done, why); err != nil {
		logx.Errorf("music: %v", err)
	}
}

// read returns how a reading ended, as Store.End takes it.
func (r *Reader) read(user int64, g *musicsignin.Grant) (done bool, why string) {
	ctx, cancel := context.WithTimeout(r.ctx, musicsignin.ReadTTL-endTimeout)
	defer cancel()
	lib, err := r.source.Library(ctx, g.Service, g.Code, g.Redirect)
	switch {
	case errors.Is(err, clips.ErrRefused):
		return false, musicsignin.ErrorRefused
	case errors.Is(err, clips.ErrLimited):
		return false, musicsignin.ErrorLimited
	case err != nil:
		logx.Errorf("music: a library of %s: %v", g.Service, err)
		return false, musicsignin.ErrorFailed
	}
	lists := make([]transfer.List, 0, len(lib.Lists))
	for i := range lib.Lists {
		if l := transfer.OfService(&lib.Lists[i]); len(l.Tracks) > 0 {
			lists = append(lists, l)
		}
	}
	switch lib.Error {
	case "limited":
		why = musicsignin.ErrorLimited
	case "partial":
		why = musicsignin.ErrorPartial
	}
	if len(lists) == 0 {
		if why == "" {
			why = musicsignin.ErrorEmpty
		}
		return false, why
	}
	err = r.library.AddTransfers(ctx, user, transfer.Waiting(lists))
	switch {
	case errors.Is(err, musiclibrary.ErrTooMany):
		return false, musicsignin.ErrorTooMuch
	case err != nil:
		logx.Errorf("music: the lists of a library: %v", err)
		return false, musicsignin.ErrorFailed
	}
	r.wake()
	return true, why
}
