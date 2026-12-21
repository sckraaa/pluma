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

// Package limits bounds how often one user calls the methods of the Music
// section (ADR 0077 §12). The limits keep the engine and the line of the
// server from a client that loops; they are no quotas, and a listener does
// not reach them.
package limits

import (
	"context"
	"strconv"

	"github.com/teamgram/proto/mtproto"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/kv"
)

// Limit is how many calls of a method one user may make in a window.
type Limit struct {
	// Name names the counter, a short constant.
	Name string
	// Calls in Window seconds.
	Calls  int64
	Window int
}

// TrackFile is the limit of plumaMusic.getTrackFile.
var TrackFile = Limit{Name: "track_file", Calls: 60, Window: 60}

// Radio and Lyrics are the limits of plumaMusic.getRadio and getLyrics (task
// 138): each may ask the engine and its sources.
var (
	Radio  = Limit{Name: "radio", Calls: 30, Window: 60}
	Lyrics = Limit{Name: "lyrics", Calls: 60, Window: 60}
)

// Taker counts a call.
type Taker interface {
	// Take counts a call of user under l; FLOOD_WAIT_X past the limit.
	Take(ctx context.Context, l Limit, user int64) error
}

type redisTaker struct{ kv kv.Store }

// New returns the Taker whose counters are in store.
func New(store kv.Store) Taker { return redisTaker{kv: store} }

// Take counts in windows that start with a user's first call. While Redis is
// away nobody is refused: the bounds behind the limits (the queues of the
// music service) hold without it.
func (t redisTaker) Take(ctx context.Context, l Limit, user int64) error {
	key := "music:" + l.Name + ":" + strconv.FormatInt(user, 10)
	n, err := t.kv.IncrCtx(ctx, key)
	if err != nil {
		logx.WithContext(ctx).Errorf("music: the counter of %s: %v", l.Name, err)
		return nil
	}
	if n > 1 && n <= l.Calls {
		return nil
	}
	ttl := 0
	if n > l.Calls {
		if ttl, err = t.kv.TtlCtx(ctx, key); err != nil {
			logx.WithContext(ctx).Errorf("music: the counter of %s: %v", l.Name, err)
			return nil
		}
	}
	if ttl <= 0 {
		// The first call of a window, or a window that lost its expiry (a
		// stop between the two calls).
		if err = t.kv.ExpireCtx(ctx, key, l.Window); err != nil {
			logx.WithContext(ctx).Errorf("music: the counter of %s: %v", l.Name, err)
		}
		ttl = l.Window
	}
	if n > l.Calls {
		return mtproto.NewErrFloodWaitX(int32(ttl))
	}
	return nil
}
