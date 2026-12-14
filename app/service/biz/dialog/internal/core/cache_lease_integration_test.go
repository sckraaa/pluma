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

//go:build integration

package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mcache "github.com/teamgram/marmota/pkg/stores/cache"
	"github.com/teamgram/marmota/pkg/stores/sqlc"
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/dialog"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/internal/config"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/testinfra"
	"github.com/teamgram/teamgram-server/pkg/userbox"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/syncx"
)

// The cached lists the handlers read on MySQL and Redis, each read
// overlapping a change of its list.

var (
	itSvc   *svc.ServiceContext
	itCache cache.CacheConf
	itUser  atomic.Int64
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	var (
		wg    sync.WaitGroup
		mysql *testinfra.MySQL
		redis *testinfra.Redis
		errs  = make([]error, 2)
	)
	wg.Add(2)
	go func() { defer wg.Done(); mysql, errs[0] = testinfra.StartMySQL(ctx) }()
	go func() { defer wg.Done(); redis, errs[1] = testinfra.StartRedis(ctx) }()
	wg.Wait()

	code := 1
	if err := errors.Join(errs...); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		itCache = redis.CacheConf()
		itSvc = svc.NewServiceContext(config.Config{Mysql: mysql.Config(), Cache: itCache, Topics: config.Topics{Sync: "Sync-T"}})
		itUser.Store(time.Now().UnixNano() % 1_000_000_000 * 1000)
		code = m.Run()
	}
	if mysql != nil {
		_ = mysql.Terminate(ctx)
	}
	if redis != nil {
		_ = redis.Terminate(ctx)
	}
	os.Exit(code)
}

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
		BatchCache: mcache.New(itCache, syncx.NewSingleFlight(), cache.NewStat("dialog-core-gated"), sql.ErrNoRows),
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

// overlapRead runs read through a service whose cache holds the first load
// of key after it read the database, runs change while the load is held,
// then lets the load finish. A read while the load is held must answer at
// once, and a read after it through the cache of the service must give
// want: the load that overlapped the change does not leave what it read.
func overlapRead(t *testing.T, key string, read func(c *DialogCore) string, change func(), want string) {
	t.Helper()
	ctx := context.Background()
	g := newGatedCache()
	d := *itSvc.Dao
	d.CachedConn = sqlc.NewConnWithCache(itSvc.Dao.Mysql.DB, g)
	gated := New(ctx, &svc.ServiceContext{Config: itSvc.Config, Dao: &d})
	if err := d.CachedConn.DelCache(ctx, key); err != nil {
		t.Fatal(err)
	}

	g.armed.Store(true)
	var unblock sync.Once
	defer unblock.Do(func() { close(g.release) })
	held := make(chan string, 1)
	go func() { held <- read(gated) }()
	select {
	case <-g.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the read did not load the list")
	}
	// Only the first load is held: the reads below go through.
	g.armed.Store(false)

	change()

	after := make(chan string, 1)
	go func() { after <- read(gated) }()
	select {
	case got := <-after:
		if got != want {
			t.Errorf("a read after the change while the earlier load runs: %s, want %s", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Error("a read after the change waited for the load begun before it")
	}

	unblock.Do(func() { close(g.release) })
	select {
	case <-held:
		// It overlapped the change: either answer is right for it.
	case <-time.After(10 * time.Second):
		t.Fatal("the held read did not end")
	}
	if got := read(New(ctx, itSvc)); got != want {
		t.Errorf("a read after the overlapping load: %s, want %s", got, want)
	}
}

func TestHandlerLoadOverlappingAChangeDoesNotFillTheCache(t *testing.T) {
	ctx := context.Background()

	// A folder is saved in a box transaction that deletes the key after
	// the commit.
	t.Run("dialogFilters", func(t *testing.T) {
		userId := itUser.Add(1)
		read := func(c *DialogCore) string {
			r, err := c.DialogGetDialogFilters(&dialog.TLDialogGetDialogFilters{UserId: userId})
			if err != nil {
				return err.Error()
			}
			var titles []string
			for _, f := range r.GetDatas() {
				titles = append(titles, f.GetDialogFilter().GetTitle_TEXTWITHENTITIES().GetText())
			}
			return fmt.Sprint(titles)
		}
		folder := mtproto.MakeTLDialogFilter(&mtproto.DialogFilter{
			Id:                     2,
			Title_TEXTWITHENTITIES: mtproto.MakeTLTextWithEntities(&mtproto.TextWithEntities{Text: "Work"}).To_TextWithEntities(),
			Contacts:               true,
		}).To_DialogFilter()
		overlapRead(t, dialog.GetDialogFilterCacheKey(userId), read,
			func() {
				if err := itSvc.Dao.SaveDialogFilter(ctx, userId, 2, folder, nil, nil); err != nil {
					t.Fatal(err)
				}
			},
			fmt.Sprint([]string{"Work"}))
	})

	// msg creates a dialog row in a box transaction and deletes the list of
	// its type after the commit.
	t.Run("myDialogsData", func(t *testing.T) {
		const chatId = 7304
		userId := itUser.Add(1)
		read := func(c *DialogCore) string {
			r, err := c.DialogGetMyDialogsData(&dialog.TLDialogGetMyDialogsData{UserId: userId, Chat: true})
			if err != nil {
				return err.Error()
			}
			return fmt.Sprint(r.GetChats())
		}
		overlapRead(t, dialog.GetChatsCacheKey(userId), read,
			func() {
				if err := itSvc.Dao.RunBox(ctx, userId, nil, func(b *userbox.Box) error {
					if _, err := b.Tx().Exec(
						"INSERT INTO dialogs (user_id, peer_type, peer_id, peer_dialog_id, draft_message_data, date2) VALUES (?, ?, ?, ?, 'null', 1)",
						userId, mtproto.PEER_CHAT, chatId, mtproto.MakePeerDialogId(mtproto.PEER_CHAT, chatId)); err != nil {
						return err
					}
					b.InvalidateCache(dialog.UpsertCacheKeys(userId, mtproto.PEER_CHAT, chatId, 1)...)
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			},
			fmt.Sprint([]int64{chatId}))
	})
}
