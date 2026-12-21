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
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/svc"
	syncpb "github.com/teamgram/teamgram-server/app/messenger/sync/sync"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/pkg/listening"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/errgroup"
)

const (
	listeningTick = time.Second
	// listeningBatch bounds one pass: the rest wait for the next one.
	listeningBatch = 256
	// listeningAtOnce is how many users are told about at once.
	listeningAtOnce = 4
	// listeningTimeout bounds the work for one user. It is shorter than
	// listening.PushEvery, after which the push is handed out again.
	listeningTimeout = 8 * time.Second
)

// ListeningWorker tells the others what a user listens to
// (updatePlumaUserListening), once a second for the users whose state wants
// it (pkg/listening). It holds no state of its own: a push that was cut
// off by a restart is made again, and of two instances one makes it.
type ListeningWorker struct {
	svcCtx *svc.ServiceContext
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// StartListening starts the worker over svcCtx.
func StartListening(svcCtx *svc.ServiceContext) *ListeningWorker {
	ctx, cancel := context.WithCancel(context.Background())
	w := &ListeningWorker{svcCtx: svcCtx, cancel: cancel}
	w.wg.Go(func() {
		t := time.NewTicker(listeningTick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				w.pass(ctx, time.Now)
			}
		}
	})
	return w
}

// Stop stops the worker and waits for the pass in progress.
func (w *ListeningWorker) Stop() {
	w.cancel()
	w.wg.Wait()
}

// pass does what the timers that ran out ask for.
func (w *ListeningWorker) pass(ctx context.Context, now func() time.Time) {
	users, err := w.svcCtx.Listening.Timers(ctx, now(), listeningBatch)
	if err != nil {
		if ctx.Err() == nil {
			logx.WithContext(ctx).Errorf("listening: %v", err)
		}
		return
	}
	var g errgroup.Group
	g.SetLimit(listeningAtOnce)
	for _, id := range users {
		g.Go(func() error {
			ctx, cancel := context.WithTimeout(ctx, listeningTimeout)
			defer cancel()
			c := &MusicCore{ctx: ctx, svcCtx: w.svcCtx, Logger: logx.WithContext(ctx)}
			if err := c.tellListening(id, now); err != nil {
				c.Logger.Errorf("listening: user %d: %v", id, err)
			}
			return nil
		})
	}
	_ = g.Wait() // the errors are logged by user
}

// tellListening makes the push and the check of the viewers the timer of
// owner asks for. What fails is asked for again by the store.
func (c *MusicCore) tellListening(owner int64, now func() time.Time) error {
	due, err := c.svcCtx.Listening.Tick(c.ctx, owner, now())
	if err != nil {
		return err
	}
	// Who may not see the track any more goes first: the push is for those
	// who still may.
	var errs []error
	if due.Recheck != 0 {
		if err = c.hideFromForbidden(owner, now()); err == nil {
			err = c.svcCtx.Listening.Rechecked(c.ctx, owner, due.Recheck, now())
		}
		errs = append(errs, err)
	}
	if due.Push != 0 {
		if due.State.Listening() {
			err = c.pushTrack(owner, due.State, now())
		} else {
			err = c.pushNothing(owner)
		}
		if err == nil {
			err = c.svcCtx.Listening.Ack(c.ctx, owner, due, now())
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// pushTrack tells the users who see owner's status (user.getStatusWatchers:
// contacts, private dialogs, basic groups) and may see what it listens to.
func (c *MusicCore) pushTrack(owner int64, st listening.State, now time.Time) error {
	watchers, err := c.svcCtx.Users.UserGetStatusWatchers(c.ctx, &userpb.TLUserGetStatusWatchers{UserId: owner})
	if err != nil {
		return fmt.Errorf("watchers: %w", err)
	}
	to, checkErr := c.allowedViewers(owner, watchers.GetDatas())
	if checkErr != nil {
		checkErr = fmt.Errorf("who may see: %w", checkErr)
	}
	// Recorded before they are told: a stop, or a rule that changes
	// meanwhile, has to find them.
	if _, err = c.svcCtx.Listening.AddViewers(c.ctx, owner, to, st.Until, now); err != nil {
		return errors.Join(checkErr, err)
	}
	_, err = c.push(to, c.userListening(owner, st), now)
	return errors.Join(checkErr, err)
}

// pushNothing tells everybody who was told of a track that it is over,
// whether they may see it or not.
func (c *MusicCore) pushNothing(owner int64) error {
	to, err := c.svcCtx.Listening.Viewers(c.ctx, owner, time.Time{})
	if err != nil {
		return err
	}
	return c.clear(owner, to)
}

// hideFromForbidden clears the state for those who see it and may not any
// more. One who could not be checked is cleared too: a viewer who still may
// is told again with the next push.
func (c *MusicCore) hideFromForbidden(owner int64, now time.Time) error {
	seeing, err := c.svcCtx.Listening.Viewers(c.ctx, owner, now)
	if err != nil {
		return err
	}
	allowed, checkErr := c.allowedViewers(owner, seeing)
	may := make(map[int64]bool, len(allowed))
	for _, id := range allowed {
		may[id] = true
	}
	hide := make([]int64, 0, len(seeing))
	for _, id := range seeing {
		if !may[id] {
			hide = append(hide, id)
		}
	}
	return errors.Join(checkErr, c.clear(owner, hide))
}

// clear tells viewers that owner listens to nothing and forgets those who
// were told.
func (c *MusicCore) clear(owner int64, viewers []int64) error {
	told, err := c.push(viewers, c.userListening(owner, listening.State{}), time.Now())
	return errors.Join(err, c.svcCtx.Listening.DropViewers(c.ctx, owner, told))
}

// push sends updatePlumaUserListening without pts, as updateUserStatus goes,
// and returns who it was sent to. The session leaves it out for the clients
// without the Music section (pkg/layercompat).
func (c *MusicCore) push(to []int64, what *mtproto.PlumaUserListening, now time.Time) ([]int64, error) {
	updates := mtproto.MakeTLUpdateShort(&mtproto.Updates{
		Update: mtproto.MakeTLUpdatePlumaUserListening(&mtproto.Update{Listening: what}).To_Update(),
		Date:   int32(now.Unix()),
	}).To_Updates()
	var (
		told = make([]int64, 0, len(to))
		errs []error
	)
	for _, id := range to {
		if _, err := c.svcCtx.Sync.SyncPushUpdates(c.ctx, &syncpb.TLSyncPushUpdates{UserId: id, Updates: updates}); err != nil {
			errs = append(errs, fmt.Errorf("push to user %d: %w", id, err))
			continue
		}
		told = append(told, id)
	}
	return told, errors.Join(errs...)
}
