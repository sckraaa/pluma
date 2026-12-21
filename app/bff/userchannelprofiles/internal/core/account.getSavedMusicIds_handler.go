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
// limitations under the License.
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package core

import (
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
)

// AccountGetSavedMusicIds returns the ids of the music of the caller's
// profile, the top first, or account.savedMusicIdsNotModified when hash is
// the hash of that list. Desktop and Web K ask every 30 seconds with the
// hash of the ids they have, their own additions put at the front
// (data/data_saved_music.cpp:71-92, :119; appSavedMusicManager.ts:103-125);
// iOS asks with hash 0 (TelegramEngine/Peers/SavedMusic.swift:93-126).
func (c *UserChannelProfilesCore) AccountGetSavedMusicIds(in *mtproto.TLAccountGetSavedMusicIds) (*mtproto.Account_SavedMusicIds, error) {
	idList, err := c.svcCtx.Dao.UserClient.UserGetSavedMusicIdList(c.ctx, &user.TLUserGetSavedMusicIdList{
		UserId: c.MD.UserId,
	})
	if err != nil {
		c.Logger.Errorf("account.getSavedMusicIds - error: %v", err)
		return nil, err
	}
	ids := idList.GetDatas()
	if in.GetHash() != 0 && in.GetHash() == savedMusicHash(ids) {
		return mtproto.MakeTLAccountSavedMusicIdsNotModified(nil).To_Account_SavedMusicIds(), nil
	}
	if ids == nil {
		ids = []int64{}
	}

	return mtproto.MakeTLAccountSavedMusicIds(&mtproto.Account_SavedMusicIds{
		Ids: ids,
	}).To_Account_SavedMusicIds(), nil
}
