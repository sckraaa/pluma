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

package limits

import (
	"context"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

// A user has the burst at once and then one call in Every; the others and
// the other limits are apart, and without Redis nobody waits.
func TestTake(t *testing.T) {
	mr := miniredis.RunT(t)
	now := time.Unix(1_800_000_000, 0)
	l := Limit{Name: "test", Every: 2 * time.Second, Burst: 3}
	taker := redisTaker{now: func() time.Time { return now }, kv: kv.NewStore(kv.KvConf{cache.NodeConf{
		RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType, DisableIdentity: true},
		Weight:    100,
	}})}
	take := func(what string, l Limit, user int64, want error) {
		t.Helper()
		err := taker.Take(context.Background(), l, user)
		if want == nil && err != nil || want != nil && !mtproto.StatusErrEqual(err, want) {
			t.Errorf("%s: %v, want %v", what, err, want)
		}
	}
	for range l.Burst {
		take("the burst", l, 7, nil)
	}
	take("past the burst", l, 7, mtproto.NewErrFloodWaitX(2))
	take("another user", l, 8, nil)
	take("another limit", Search, 7, nil)
	now = now.Add(time.Second)
	take("a refused call costs nothing", l, 7, mtproto.NewErrFloodWaitX(1))
	now = now.Add(time.Second)
	take("after the wait", l, 7, nil)
	take("and no more than one", l, 7, mtproto.NewErrFloodWaitX(2))
	if ttl := mr.TTL("music:limit:test:7"); ttl != l.Every*time.Duration(l.Burst) {
		t.Errorf("the bucket is kept %v, want until it is full", ttl)
	}
	mr.Close()
	take("without Redis", l, 7, nil)
}
