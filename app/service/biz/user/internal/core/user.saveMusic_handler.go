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

// UserSaveMusic changes the music of the profile of user_id (Dao.SaveMusic).
// It answers boolFalse only when after_id is not a track of the profile.
func (c *UserCore) UserSaveMusic(in *user.TLUserSaveMusic) (*mtproto.Bool, error) {
	if in.GetUserId() == 0 || in.GetId() == 0 {
		err := mtproto.ErrInputRequestInvalid
		c.Logger.Errorf("user.saveMusic - user %d, document %d: %v", in.GetUserId(), in.GetId(), err)
		return nil, err
	}
	// after_id is read for a track that is saved only: Desktop and iOS send
	// none when a track is taken off (data/data_saved_music.cpp:144-168,
	// TelegramEngine/Peers/SavedMusic.swift:188-190).
	var after int64
	if !in.GetUnsave() {
		after = in.GetAfterId().GetValue()
	}
	ok, err := c.svcCtx.Dao.SaveMusic(c.ctx, in.GetUserId(), in.GetId(), after, in.GetUnsave())
	if err != nil {
		c.Logger.Errorf("user.saveMusic - user %d, document %d: %v", in.GetUserId(), in.GetId(), err)
		return nil, err
	}
	return mtproto.ToBool(ok), nil
}
