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
	"math"
	"sync"
	"time"

	"github.com/teamgram/proto/mtproto"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/pkg/listening"

	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
)

// userListening is what a viewer is given: the track, or that there is none.
func (c *MusicCore) userListening(userID int64, st listening.State) *mtproto.PlumaUserListening {
	out := &mtproto.PlumaUserListening{UserId: userID}
	if st.Listening() {
		t := &mtproto.PlumaMusicTrack{}
		if err := proto.Unmarshal(st.Track, t); err != nil {
			c.Logger.Errorf("listening: a stored track does not decode: %v", err)
		} else {
			out.Track = t
			out.Expires = int32(st.Until.Unix())
		}
	}
	return mtproto.MakeTLPlumaUserListening(out).To_PlumaUserListening()
}

// allowedViewers returns those of viewers who may see what owner listens to:
// owner's rule of PLUMA_LISTENING lets them and neither has blocked the
// other. Nobody sees a deleted account or the support ghost (ADR 0048)
// listen. A viewer who could not be checked is not among them, and the error
// says that there is one.
func (c *MusicCore) allowedViewers(owner int64, viewers []int64) ([]int64, error) {
	if len(viewers) == 0 {
		return nil, nil
	}
	all := append([]int64{owner}, viewers...)
	users, err := c.svcCtx.Users.UserGetMutableUsers(c.ctx, &userpb.TLUserGetMutableUsers{Id: all, To: all})
	if err != nil {
		return nil, err
	}
	self, ok := users.GetImmutableUser(owner)
	if !ok {
		return nil, mtproto.ErrUserIdInvalid
	}
	if self.Deleted() || self.Ghost() {
		return nil, nil
	}
	may := make([]int64, 0, len(viewers))
	for _, id := range viewers {
		if v, ok := users.GetImmutableUser(id); ok && id != owner && !v.Deleted() && !v.IsBot() &&
			self.CheckPrivacyFor(mtproto.PLUMA_LISTENING, v) {
			may = append(may, id)
		}
	}
	if len(may) == 0 {
		return nil, nil
	}

	mine, err := c.svcCtx.Users.UserCheckBlockUserList(c.ctx, &userpb.TLUserCheckBlockUserList{UserId: owner, Id: may})
	if err != nil {
		return nil, err
	}
	blocked := make(map[int64]bool, len(mine.GetDatas()))
	for _, id := range mine.GetDatas() {
		blocked[id] = true
	}

	var (
		mu sync.Mutex
		g  errgroup.Group
	)
	g.SetLimit(16)
	for _, id := range may {
		if blocked[id] {
			continue
		}
		g.Go(func() error {
			b, err := c.svcCtx.Users.UserBlockedByUser(c.ctx, &userpb.TLUserBlockedByUser{UserId: id, PeerUserId: owner})
			if err != nil || mtproto.FromBool(b) {
				mu.Lock()
				blocked[id] = true
				mu.Unlock()
			}
			return err
		})
	}
	err = g.Wait()
	out := make([]int64, 0, len(may))
	for _, id := range may {
		if !blocked[id] {
			out = append(out, id)
		}
	}
	return out, err
}

// waitSeconds is the X of the FLOOD_WAIT_X of a wait.
func waitSeconds(wait time.Duration) int32 {
	return int32(math.Ceil(wait.Seconds()))
}
