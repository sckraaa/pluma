//go:build integration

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

package core

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mcache "github.com/teamgram/marmota/pkg/stores/cache"
	"github.com/teamgram/marmota/pkg/stores/sqlc"
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/biz/chat/chat"
	"github.com/teamgram/teamgram-server/app/service/biz/chat/internal/dao"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/syncx"
)

// gatedCache holds the first load from the database once armed, after the
// load read its rows and before the cache stores them: a slow load that
// overlaps a change of the row, whichever take the reader uses.
type gatedCache struct {
	mcache.BatchCache
	armed   atomic.Bool
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func newGatedCache() *gatedCache {
	return &gatedCache{
		BatchCache: mcache.New(itRedis.CacheConf(), syncx.NewSingleFlight(), cache.NewStat("chat-gated"), sql.ErrNoRows),
		entered:    make(chan struct{}),
		release:    make(chan struct{}),
	}
}

func (g *gatedCache) hold() {
	if g.armed.Load() {
		g.once.Do(func() {
			close(g.entered)
			<-g.release
		})
	}
}

func (g *gatedCache) gate(query func(v any) error) func(v any) error {
	return func(v any) error {
		err := query(v)
		g.hold()
		return err
	}
}

func (g *gatedCache) gateKeys(query func(keys ...string) (map[string]any, error)) func(keys ...string) (map[string]any, error) {
	return func(keys ...string) (map[string]any, error) {
		values, err := query(keys...)
		g.hold()
		return values, err
	}
}

func (g *gatedCache) TakeCtx(ctx context.Context, v any, key string, query func(v any) error) error {
	return g.BatchCache.TakeCtx(ctx, v, key, g.gate(query))
}

func (g *gatedCache) TakeLeasedCtx(ctx context.Context, v any, key string, query func(v any) error) error {
	return g.BatchCache.TakeLeasedCtx(ctx, v, key, g.gate(query))
}

func (g *gatedCache) TakesCtx(ctx context.Context, query func(keys ...string) (map[string]any, error),
	cacheF func(k, v string) (any, error), keys ...string) error {
	return g.BatchCache.TakesCtx(ctx, g.gateKeys(query), cacheF, keys...)
}

func (g *gatedCache) TakesLeasedCtx(ctx context.Context, query func(keys ...string) (map[string]any, error),
	cacheF func(k, v string) (any, error), keys ...string) error {
	return g.BatchCache.TakesLeasedCtx(ctx, g.gateKeys(query), cacheF, keys...)
}

// gatedDao is the dao of the service whose cache reads go through g.
func gatedDao(g *gatedCache) *dao.Dao {
	d := *itSvc.Dao
	d.CachedConn = sqlc.NewConnWithCache(itSvc.Dao.Mysql.DB, g)
	return &d
}

// overlap runs read through a gated dao until its load has read the rows,
// runs change while the load is held, then lets the load finish. A read
// through the gated dao while the load is held must answer at once, from
// the committed rows: fresh checks it.
func overlap(t *testing.T, key string, read func(d *dao.Dao) (*mtproto.MutableChat, error),
	change func(), fresh func(c *mtproto.MutableChat) bool) {
	t.Helper()
	ctx := context.Background()
	g := newGatedCache()
	d := gatedDao(g)
	if err := d.CachedConn.DelCache(ctx, key); err != nil {
		t.Fatal(err)
	}

	g.armed.Store(true)
	var unblock sync.Once
	defer unblock.Do(func() { close(g.release) })
	type result struct {
		chat *mtproto.MutableChat
		err  error
	}
	held := make(chan result, 1)
	go func() {
		c, err := read(d)
		held <- result{c, err}
	}()
	select {
	case <-g.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the read did not load the chat")
	}
	// Only the first load is held: the reads below go through.
	g.armed.Store(false)

	change()

	// A request after the commit is not answered by the load begun before it.
	after := make(chan result, 1)
	go func() {
		c, err := read(d)
		after <- result{c, err}
	}()
	select {
	case r := <-after:
		if r.err != nil || !fresh(r.chat) {
			t.Errorf("a read after the change while the earlier load runs: %v, %v", r.chat, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Error("a read after the change waited for the load begun before it")
	}

	unblock.Do(func() { close(g.release) })
	select {
	case r := <-held:
		// It overlapped the change: either answer is right for it.
		if r.err != nil {
			t.Fatalf("the read overlapping the change: %v", r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the held read did not end")
	}
	// The next request, through the cache of the service: the load that
	// overlapped the change has not put the chat as it read it there.
	if c, err := read(itSvc.Dao); err != nil || !fresh(c) {
		t.Errorf("a read after the overlapping load: %v, %v", c, err)
	}
}

// A read of a basic group that began before a change of the group and ends
// after the change deleted the cache keys (msg building the chat of an
// inbox event while the next change runs, ADR 0021) does not leave the
// group as it read it in the cache.
func TestChatLoadOverlappingAChangeDoesNotFillTheCache(t *testing.T) {
	ctx := context.Background()
	cc := chatCore()
	mentionAll := func(id, operator int64, banned bool) {
		t.Helper()
		if _, err := cc.ChatEditChatDefaultBannedRights(&chat.TLChatEditChatDefaultBannedRights{ChatId: id, OperatorId: operator,
			BannedRights: mtproto.MakeTLChatBannedRights(&mtproto.ChatBannedRights{MentionAllKnown: true, MentionAll: banned}).To_ChatBannedRights()}); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("chat", func(t *testing.T) {
		u := newUsers(2)
		a, b := u[0], u[1]
		id := newChat(t, a, b)
		mentionAll(id, a, true)
		overlap(t, chat.CacheKey(id),
			func(d *dao.Dao) (*mtproto.MutableChat, error) {
				return d.GetExcludeParticipantsMutableChat(ctx, id)
			},
			func() { mentionAll(id, a, false) },
			func(c *mtproto.MutableChat) bool { return !c.DefaultBannedRights().GetMentionAll() })
	})

	// The key of a participant is deleted only after the commit, by the
	// transaction that changed the participant.
	t.Run("participant", func(t *testing.T) {
		u := newUsers(2)
		a, b := u[0], u[1]
		id := newChat(t, a, b)
		// The chat itself in the cache: only the participant is loaded.
		if _, err := itSvc.Dao.GetMutableChat(ctx, id); err != nil {
			t.Fatal(err)
		}
		overlap(t, chat.ParticipantCacheKey(id, b),
			func(d *dao.Dao) (*mtproto.MutableChat, error) {
				return d.GetMutableChat(ctx, id, b)
			},
			func() {
				if _, err := cc.ChatEditChatAdmin(&chat.TLChatEditChatAdmin{ChatId: id, OperatorId: a, EditChatAdminId: b, IsAdmin: mtproto.BoolTrue}); err != nil {
					t.Fatal(err)
				}
			},
			func(c *mtproto.MutableChat) bool {
				me, _ := c.GetImmutableChatParticipant(b)
				return me != nil && me.IsChatMemberAdmin()
			})
	})
}
