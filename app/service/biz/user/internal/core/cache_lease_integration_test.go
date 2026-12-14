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
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mcache "github.com/teamgram/marmota/pkg/stores/cache"
	"github.com/teamgram/marmota/pkg/stores/sqlc"
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/biz/user/internal/dao"
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"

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
		BatchCache: mcache.New(itRedis.CacheConf(), syncx.NewSingleFlight(), cache.NewStat("user-gated"), sql.ErrNoRows),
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

// overlapRead runs read through a dao whose cache holds the first load of
// key after it read the database, runs change while the load is held,
// then lets the load finish. A read while the load is held must answer at
// once, and a read after it through the cache of the service must give
// want: the load that overlapped the change does not leave what it read.
func overlapRead(t *testing.T, key string, read func(d *dao.Dao) string, change func(), want string) {
	t.Helper()
	ctx := context.Background()
	g := newGatedCache()
	d := *itSvc.Dao
	d.CachedConn = sqlc.NewConnWithCache(itSvc.Dao.Mysql.DB, g)
	if err := d.CachedConn.DelCache(ctx, key); err != nil {
		t.Fatal(err)
	}

	g.armed.Store(true)
	var unblock sync.Once
	defer unblock.Do(func() { close(g.release) })
	held := make(chan string, 1)
	go func() { held <- read(&d) }()
	select {
	case <-g.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the read did not load the row")
	}
	// Only the first load is held: the reads below go through.
	g.armed.Store(false)

	change()

	after := make(chan string, 1)
	go func() { after <- read(&d) }()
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
	if got := read(itSvc.Dao); got != want {
		t.Errorf("a read after the overlapping load: %s, want %s", got, want)
	}
}

// Loads of the cached rows a box transaction or a write changes, each
// overlapping the change: a read after it gets the changed row.
func TestUserLoadOverlappingAChangeDoesNotFillTheCache(t *testing.T) {
	ctx := context.Background()
	c := userCore(t)

	// The contact rows and the presences, read together by the users with
	// their contacts (GetMutableUsersV2).
	t.Run("contact", func(t *testing.T) {
		ann, _ := newUser(t, "Ann")
		bob, _ := newUser(t, "Bob")
		addContact := func(first string) {
			t.Helper()
			if _, err := c.UserAddContact(&user.TLUserAddContact{UserId: bob, Id: ann, FirstName: first, AddPhonePrivacyException: mtproto.BoolFalse}); err != nil {
				t.Fatal(err)
			}
		}
		addContact("Annie")
		read := func(d *dao.Dao) string {
			users := d.GetMutableUsersV2(ctx, []int64{ann}, false, true, []int64{bob})
			if len(users) != 1 {
				return fmt.Sprintf("%d users", len(users))
			}
			for _, r := range users[0].GetReverseContacts() {
				if r.GetUserId() == bob {
					return r.GetFirstName().GetValue()
				}
			}
			return "no contact row"
		}
		// The user itself in the cache: only the contact row is loaded.
		if got := read(itSvc.Dao); got != "Annie" {
			t.Fatalf("before: %s", got)
		}
		overlapRead(t, dao.GenContactCacheKey(bob, ann), read, func() { addContact("Anna") }, "Anna")
	})

	// The presence is written to MySQL and then over the cache entry.
	t.Run("presence", func(t *testing.T) {
		ann, _ := newUser(t, "Ann")
		now := time.Now().Unix()
		seen := func(at int64) {
			t.Helper()
			if _, err := c.UserUpdateLastSeen(&user.TLUserUpdateLastSeen{Id: ann, LastSeenAt: at, Expires: 0}); err != nil {
				t.Fatal(err)
			}
		}
		seen(now - 60)
		read := func(d *dao.Dao) string {
			do, err := d.GetLastSeenAt(ctx, ann)
			if err != nil {
				return err.Error()
			}
			return fmt.Sprint(do.LastSeenAt)
		}
		overlapRead(t, dao.GenUserPresencesKey(ann), read, func() { seen(now) }, fmt.Sprint(now))
	})

	t.Run("privacy", func(t *testing.T) {
		ann, _ := newUser(t, "Ann")
		set := func(rule *mtproto.PrivacyRule) {
			t.Helper()
			if _, err := c.UserSetPrivacy(&user.TLUserSetPrivacy{UserId: ann, KeyType: mtproto.ABOUT, Rules: []*mtproto.PrivacyRule{rule}}); err != nil {
				t.Fatal(err)
			}
		}
		set(mtproto.MakeTLPrivacyValueAllowAll(nil).To_PrivacyRule())
		read := func(d *dao.Dao) string {
			rules, err := d.GetUserPrivacyRules(ctx, ann, mtproto.ABOUT)
			if err != nil {
				return err.Error()
			}
			var names []string
			for _, r := range rules.GetRules() {
				names = append(names, r.GetPredicateName())
			}
			return fmt.Sprint(names)
		}
		overlapRead(t, dao.GenUserPrivacyKey(ann, mtproto.ABOUT), read,
			func() { set(mtproto.MakeTLPrivacyValueDisallowAll(nil).To_PrivacyRule()) },
			fmt.Sprint([]string{mtproto.Predicate_privacyValueDisallowAll}))
	})

	t.Run("block", func(t *testing.T) {
		ann, _ := newUser(t, "Ann")
		bob, _ := newUser(t, "Bob")
		read := func(d *dao.Dao) string { return fmt.Sprint(d.CheckBlocked(ctx, ann, bob)) }
		overlapRead(t, dao.GenContactsBlockPeerCacheKey(ann, bob), read,
			func() {
				if _, err := c.UserBlockPeer(&user.TLUserBlockPeer{UserId: ann, PeerType: mtproto.PEER_USER, PeerId: bob}); err != nil {
					t.Fatal(err)
				}
			},
			"true")
	})
}
