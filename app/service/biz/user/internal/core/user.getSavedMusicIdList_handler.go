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
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
)

// UserGetSavedMusicIdList returns the ids of the music of the profile of
// user_id, the top first.
func (c *UserCore) UserGetSavedMusicIdList(in *user.TLUserGetSavedMusicIdList) (*user.Vector_Long, error) {
	ids, err := c.svcCtx.Dao.SavedMusicIdList(c.ctx, in.GetUserId())
	if err != nil {
		c.Logger.Errorf("user.getSavedMusicIdList - error: %v", err)
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return &user.Vector_Long{Datas: ids}, nil
}
