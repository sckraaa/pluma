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
// section (ADR 0077 §12). The limits keep the engine, the database and the
// line of the server from a client that loops; they are no quotas, and a
// listener does not reach them.
package limits

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/teamgram/proto/mtproto"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/kv"
)

// Limit is how often one user may call: once in Every on average, and Burst
// times in a row after a while of silence.
type Limit struct {
	// Name names the counter, a short constant.
	Name  string
	Every time.Duration
	Burst int
}

var (
	// Search is the limit of plumaMusic.search: somebody who types fast.
	Search = Limit{Name: "search", Every: time.Second / 5, Burst: 20}
	// TrackFile is the limit of plumaMusic.getTrackFile.
	TrackFile = Limit{Name: "track_file", Every: time.Second, Burst: 60}
	// TrackClip is the limit of plumaMusic.getTrackClip. A video that is
	// being prepared is asked for again every few seconds.
	TrackClip = Limit{Name: "track_clip", Every: 6 * time.Second, Burst: 10}
	// PlaylistEdit is the limit of the methods that write a playlist.
	PlaylistEdit = Limit{Name: "playlist_edit", Every: 2 * time.Second, Burst: 30}
	// Playback is the limit of plumaMusic.reportPlayback. The burst lets a
	// start be followed by a quick pause, a resume and a few skips.
	Playback = Limit{Name: "playback", Every: 5 * time.Second, Burst: 5}
	// Listening is the limit of plumaMusic.getListening.
	Listening = Limit{Name: "listening", Every: 2 * time.Second, Burst: 20}
)

// Radio and Lyrics are the limits of plumaMusic.getRadio and getLyrics (task
// 138): each may ask the engine and its sources.
var (
	Radio = Limit{Name: "radio", Every: 2 * time.Second, Burst: 30}
	// Hints is the limit of plumaMusic.getHints, asked with every letter.
	Hints = Limit{Name: "hints", Every: time.Second / 8, Burst: 40}
	// Player is the limit of plumaMusic.savePlayer.
	Player = Limit{Name: "player", Every: 3 * time.Second, Burst: 20}
	// Transfer is the limit of plumaMusic.startTransfer: a person gives a
	// link after a link.
	Transfer = Limit{Name: "transfer", Every: 10 * time.Second, Burst: 20}
	// SignIn is that of beginning and ending a sign-in to another service.
	SignIn = Limit{Name: "signin", Every: 10 * time.Second, Burst: 20}
	// SignInRead is that of reading a library: every reading spends what the
	// service gives all of us in a day.
	SignInRead = Limit{Name: "signin_read", Every: 2 * time.Hour, Burst: 6}
	// SignInState is that of asking how far a reading is.
	SignInState = Limit{Name: "signin_state", Every: 2 * time.Second, Burst: 30}
	Lyrics      = Limit{Name: "lyrics", Every: time.Second, Burst: 60}
)

// Taker counts a call.
type Taker interface {
	// Take counts a call of user under l; FLOOD_WAIT_X past the limit.
	Take(ctx context.Context, l Limit, user int64) error
}

type redisTaker struct {
	kv  kv.Store
	now func() time.Time
}

// New returns the Taker whose counters are in store.
func New(store kv.Store) Taker { return redisTaker{kv: store, now: time.Now} }

// takeScript takes a token of the bucket KEYS[1], which gets one in ARGV[2]
// milliseconds and holds ARGV[3]; ARGV[1] is now. It returns the
// milliseconds to wait, 0 when there was one. A refused call takes none.
const takeScript = `
local now, every, burst = tonumber(ARGV[1]), tonumber(ARGV[2]), tonumber(ARGV[3])
local v = redis.call('HMGET', KEYS[1], 'tok', 'at')
local tok = burst
if v[1] then tok = math.min(burst, tonumber(v[1]) + math.max(now - tonumber(v[2]), 0) / every) end
if tok < 1 then return math.ceil((1 - tok) * every) end
redis.call('HSET', KEYS[1], 'tok', string.format('%.3f', tok - 1), 'at', ARGV[1])
redis.call('PEXPIRE', KEYS[1], every * burst)
return 0`

// Take counts by a bucket of tokens. While Redis is away nobody is refused:
// the bounds behind the limits (the queues of the music service) hold
// without it.
func (t redisTaker) Take(ctx context.Context, l Limit, user int64) error {
	wait, err := t.take(ctx, l, user)
	if err != nil {
		logx.WithContext(ctx).Errorf("music: the limit of %s: %v", l.Name, err)
		return nil
	}
	if wait > 0 {
		return mtproto.NewErrFloodWaitX(int32(math.Ceil(wait.Seconds())))
	}
	return nil
}

func (t redisTaker) take(ctx context.Context, l Limit, user int64) (time.Duration, error) {
	v, err := t.kv.EvalCtx(ctx, takeScript, "music:limit:"+l.Name+":"+strconv.FormatInt(user, 10),
		t.now().UnixMilli(), l.Every.Milliseconds(), l.Burst)
	if err != nil {
		return 0, err
	}
	ms, ok := v.(int64)
	if !ok {
		return 0, fmt.Errorf("unexpected reply %T", v)
	}
	return time.Duration(ms) * time.Millisecond, nil
}
