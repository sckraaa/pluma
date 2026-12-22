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
	"github.com/teamgram/teamgram-server/app/messenger/sync/sync"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
)

// libraryChanged tells the other sessions of the caller that the library,
// a playlist of it or the history changed: updatePlumaMusicLibrary, which
// has no pts and names nothing, so they ask again with the hashes they
// have. The session leaves it out for one without the capability of the
// section (pkg/layercompat). The change is kept already, so a push that
// fails is logged and the request succeeds.
func (c *MusicCore) libraryChanged(method string) {
	if _, err := c.svcCtx.Sync.SyncUpdatesNotMe(c.ctx, &sync.TLSyncUpdatesNotMe{
		UserId:        c.MD.UserId,
		PermAuthKeyId: c.MD.PermAuthKeyId,
		Updates: mtproto.MakeTLUpdateShort(&mtproto.Updates{
			Update: mtproto.MakeTLUpdatePlumaMusicLibrary(nil).To_Update(),
			Date:   int32(time.Now().Unix()),
		}).To_Updates(),
	}); err != nil {
		c.Logger.Errorf("%s: push to the other sessions: %v", method, err)
	}
}

// users returns the user of id as the caller sees them.
func (c *MusicCore) users(id int64) ([]*mtproto.User, error) {
	list, err := c.svcCtx.Users.UserGetMutableUsers(c.ctx, &userpb.TLUserGetMutableUsers{Id: []int64{id, c.MD.UserId}})
	if err != nil {
		return nil, err
	}
	return list.GetUserListByIdList(c.MD.UserId, id), nil
}
