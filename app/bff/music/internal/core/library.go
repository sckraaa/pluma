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
	"strconv"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/sync/sync"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
)

// The edits of playlists a user may make in a window of seconds (ADR 0077
// §12): a guard against a client in a loop, which no person meets.
const (
	playlistEdits      = 30
	playlistEditWindow = 60
)

// allowPlaylistEdit counts an edit of a playlist and answers FLOOD_WAIT_X
// past playlistEdits. Without Redis the edit goes on: the limit guards the
// database, not a secret.
func (c *MusicCore) allowPlaylistEdit() error {
	key := "music:playlist_edits:" + strconv.FormatInt(c.MD.UserId, 10)
	n, err := c.svcCtx.KV.IncrCtx(c.ctx, key)
	if err != nil {
		c.Logger.Errorf("music: the counter of the edits: %v", err)
		return nil
	}
	if n > 1 && n <= playlistEdits {
		return nil
	}
	ttl := 0
	if n > playlistEdits {
		if ttl, err = c.svcCtx.KV.TtlCtx(c.ctx, key); err != nil {
			c.Logger.Errorf("music: the counter of the edits: %v", err)
			return nil
		}
	}
	if ttl <= 0 {
		// The first of the window, or a window that lost its expiry (a
		// crash between the two calls).
		if err = c.svcCtx.KV.ExpireCtx(c.ctx, key, playlistEditWindow); err != nil {
			c.Logger.Errorf("music: the counter of the edits: %v", err)
		}
		ttl = playlistEditWindow
	}
	if n > playlistEdits {
		return mtproto.NewErrFloodWaitX(int32(ttl))
	}
	return nil
}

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
