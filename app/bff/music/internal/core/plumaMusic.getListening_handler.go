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
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/listening"
)

// maxListening bounds the users of one plumaMusic.getListening.
const maxListening = 100

// PlumaMusicGetListening
// plumaMusic.getListening id:Vector<InputUser> = Vector<PlumaUserListening>;
//
// What the users listen to now, for the chats on the screen and an open
// profile: one entry for each user asked for, in their order. Who listens to
// nothing, hides it from the caller or does not exist gets the same entry
// without a track, so the answer does not tell a hidden track from silence.
// The caller is told when a track it is given here is over or hidden, as
// those who are pushed the state.
func (c *MusicCore) PlumaMusicGetListening(in *mtproto.TLPlumaMusicGetListening) (*mtproto.Vector_PlumaUserListening, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	if len(in.GetId()) > maxListening {
		return nil, mtproto.ErrLimitInvalid
	}
	var (
		ids  = make([]int64, 0, len(in.GetId()))
		seen = make(map[int64]bool, len(in.GetId()))
	)
	for _, u := range in.GetId() {
		if id := mtproto.FromInputUser(c.MD.UserId, u).PeerId; id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	now := time.Now()
	wait, err := c.svcCtx.Listening.AllowRead(c.ctx, c.MD.UserId, now)
	if err != nil {
		c.Logger.Errorf("plumaMusic.getListening - error: %v", err)
		return nil, mtproto.ErrInternalServerError
	}
	if wait > 0 {
		return nil, mtproto.NewErrFloodWaitX(waitSeconds(wait))
	}
	states, err := c.svcCtx.Listening.Visible(c.ctx, ids, now)
	if err != nil {
		c.Logger.Errorf("plumaMusic.getListening - error: %v", err)
		return nil, mtproto.ErrInternalServerError
	}

	out := &mtproto.Vector_PlumaUserListening{Datas: make([]*mtproto.PlumaUserListening, 0, len(ids))}
	for i, id := range ids {
		st := states[i]
		if st.Listening() && id != c.MD.UserId {
			ok, err := c.see(id, st, now)
			if err != nil {
				c.Logger.Errorf("plumaMusic.getListening - user %d: %v", id, err)
				return nil, mtproto.ErrInternalServerError
			}
			if !ok {
				st = listening.State{}
			}
		}
		out.Datas = append(out.Datas, c.userListening(id, st))
	}
	return out, nil
}

// see answers whether the caller may see what owner listens to and, if so,
// records that it does.
func (c *MusicCore) see(owner int64, st listening.State, now time.Time) (bool, error) {
	// Recorded before the rule is read: a rule that changes in between
	// finds the caller among the viewers.
	added, err := c.svcCtx.Listening.AddViewers(c.ctx, owner, []int64{c.MD.UserId}, st.Until, now)
	if err != nil {
		return false, err
	}
	allowed, err := c.allowedViewers(owner, []int64{c.MD.UserId})
	if err == nil && len(allowed) == 1 {
		return true, nil
	}
	// Only what this request added: one who was told before the rule
	// changed still has to be told that it is over.
	if dropErr := c.svcCtx.Listening.DropViewers(c.ctx, owner, added); err == nil {
		err = dropErr
	}
	return false, err
}
