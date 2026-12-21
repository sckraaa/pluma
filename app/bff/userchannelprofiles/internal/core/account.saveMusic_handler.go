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
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/app/service/media/media"
)

// AccountSaveMusic puts a track on the caller's profile, moves it or takes
// it off (core.telegram.org/method/account.saveMusic, users only). A track
// that is added must be a music file the server has, with its access_hash:
// DOCUMENT_INVALID otherwise, and for the file of a track of the Music
// section. One that is taken off is not looked up, so
// that a track whose file is gone can still leave the list. after_id only
// names a track of the list: when it is not one, the answer is boolFalse.
func (c *UserChannelProfilesCore) AccountSaveMusic(in *mtproto.TLAccountSaveMusic) (*mtproto.Bool, error) {
	if c.MD.GetIsBot() {
		err := mtproto.ErrBotMethodInvalid
		c.Logger.Errorf("account.saveMusic - error: %v", err)
		return nil, err
	}
	id := in.GetId()
	if id.GetPredicateName() != mtproto.Predicate_inputDocument || id.GetId() == 0 {
		err := mtproto.ErrDocumentInvalid
		c.Logger.Errorf("account.saveMusic - error: %v", err)
		return nil, err
	}

	var afterId int64
	if !in.GetUnsave() {
		if after := in.GetAfterId(); after != nil {
			if afterId = after.GetId(); after.GetPredicateName() != mtproto.Predicate_inputDocument || afterId == 0 {
				return mtproto.BoolFalse, nil
			}
		}
		doc, err := c.svcCtx.Dao.MediaClient.MediaGetDocument(c.ctx, &media.TLMediaGetDocument{Id: id.GetId()})
		if err != nil {
			c.Logger.Errorf("account.saveMusic - document %d: %v", id.GetId(), err)
			return nil, err
		}
		if doc.GetPredicateName() != mtproto.Predicate_document || doc.GetAccessHash() != id.GetAccessHash() ||
			!mtproto.IsMusicDocument(doc) {
			err = mtproto.ErrDocumentInvalid
			c.Logger.Errorf("account.saveMusic - document %d: %v", id.GetId(), err)
			return nil, err
		}
		// The profile keeps its tracks, and the file of a track of the Music
		// section is a cache that goes: it is not put there (task 139, ADR
		// 0077 §7).
		if c.svcCtx.MusicCopies != nil {
			track, err := c.svcCtx.MusicCopies.TrackOfDocument(c.ctx, id.GetId())
			if err != nil {
				c.Logger.Errorf("account.saveMusic - the track of document %d: %v", id.GetId(), err)
				return nil, mtproto.ErrInternalServerError
			}
			if track != 0 {
				c.Logger.Errorf("account.saveMusic - document %d is the file of track %d", id.GetId(), track)
				return nil, mtproto.ErrDocumentInvalid
			}
		}
	}

	saved, err := c.svcCtx.Dao.UserClient.UserSaveMusic(c.ctx, &userpb.TLUserSaveMusic{
		Unsave:  in.GetUnsave(),
		UserId:  c.MD.UserId,
		Id:      id.GetId(),
		AfterId: mtproto.MakeFlagsInt64(afterId),
	})
	if err != nil {
		c.Logger.Errorf("account.saveMusic - error: %v", err)
		return nil, err
	}

	return saved, nil
}
