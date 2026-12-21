// Copyright 2025 Teamgram Authors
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
// limitations under the License.s
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package core

import (
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
)

// UsersGetSavedMusic returns a page of the music of a user's profile, the
// top first (savedMusicAnswer). Its first track is userFull.saved_music.
func (c *UserChannelProfilesCore) UsersGetSavedMusic(in *mtproto.TLUsersGetSavedMusic) (*mtproto.Users_SavedMusic, error) {
	peer := mtproto.FromInputUser(c.MD.UserId, in.GetId())

	// Saved music hidden by the user's privacy is no music at all (task 034).
	visible, err := c.canSee(peer.PeerId, mtproto.SAVED_MUSIC)
	if err != nil {
		c.Logger.Errorf("users.getSavedMusic - error: %v", err)
		return nil, err
	}
	if !visible {
		return mtproto.MakeTLUsersSavedMusic(&mtproto.Users_SavedMusic{
			Count:     0,
			Documents: []*mtproto.Document{},
		}).To_Users_SavedMusic(), nil
	}

	idList, err := c.svcCtx.Dao.UserClient.UserGetSavedMusicIdList(c.ctx, &user.TLUserGetSavedMusicIdList{
		UserId: peer.PeerId,
	})
	if err != nil {
		c.Logger.Errorf("users.getSavedMusic - error: %v", err)
		return nil, err
	}

	// The whole list is loaded, not the page alone: a track whose document
	// is gone is not counted, so that count is what the pages add up to.
	documents, err := c.savedMusicDocuments(idList.GetDatas())
	if err != nil {
		c.Logger.Errorf("users.getSavedMusic - error: %v", err)
		return nil, err
	}

	return savedMusicAnswer(documents, in.GetOffset(), in.GetLimit(), in.GetHash()), nil
}
