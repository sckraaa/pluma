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
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/appearance"
)

// savedMusicPageLimit is the most tracks one page of users.getSavedMusic
// holds. The clients ask for 30 (Android MessagesController.java:23304-23328),
// 32 (iOS TelegramEngine/Peers/SavedMusic.swift:354) or 50 (Desktop
// data/data_saved_music.cpp:25, Web K appSavedMusicManager.ts:56).
const savedMusicPageLimit = 100

// savedMusicHash is the hash of a list of track ids, the one the clients
// send to learn whether it changed: Desktop folds the ids it has with
// Api::CountHash (data/data_saved_music.cpp:76, :326-330;
// api/api_hash.h:40-70).
func savedMusicHash(ids []int64) int64 {
	var hash int64
	for _, id := range ids {
		hash = appearance.CalcHash(hash, id)
	}
	return hash
}

// savedMusicPage returns the part of list that a request with offset and
// limit asks for: nothing past the end, the whole of savedMusicPageLimit
// for a limit that is not positive or is larger.
func savedMusicPage[T any](list []T, offset, limit int32) []T {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > savedMusicPageLimit {
		limit = savedMusicPageLimit
	}
	if int(offset) >= len(list) {
		return nil
	}
	return list[offset:min(len(list), int(offset)+int(limit))]
}

// orderSavedMusic returns the documents of docs in the order of ids, each
// once; an id without a document is left out.
func orderSavedMusic(ids []int64, docs []*mtproto.Document) []*mtproto.Document {
	byId := make(map[int64]*mtproto.Document, len(docs))
	for _, d := range docs {
		byId[d.GetId()] = d
	}
	out := make([]*mtproto.Document, 0, len(ids))
	for _, id := range ids {
		if d, ok := byId[id]; ok {
			out = append(out, d)
			delete(byId, id)
		}
	}
	return out
}

// savedMusicDocuments loads the documents of the tracks ids, in the order
// of ids: the media service returns them in no order and leaves out the
// ones it does not have.
func (c *UserChannelProfilesCore) savedMusicDocuments(ids []int64) ([]*mtproto.Document, error) {
	if len(ids) == 0 {
		return []*mtproto.Document{}, nil
	}
	docs, err := c.svcCtx.Dao.MediaClient.MediaGetDocumentList(c.ctx, &media.TLMediaGetDocumentList{IdList: ids})
	if err != nil {
		return nil, err
	}
	return orderSavedMusic(ids, docs.GetDatas()), nil
}

// savedMusicAnswer is the answer of users.getSavedMusic for the tracks all,
// the top first: the page of offset and limit with the number of all
// tracks, or users.savedMusicNotModified when hash is the hash of that
// page. Desktop and Web K send the hash of the first page they have when
// they load it again (data/data_saved_music.cpp:289-293, :326-330;
// appSavedMusicManager.ts:56-63) and keep
// their list on notModified (:298); a hash of 0 always gets the page. count
// is the whole list: Android reads on until it has count tracks
// (MessagesController.java:23328), iOS until a page comes empty or its
// offset reaches count (SavedMusic.swift:405).
func savedMusicAnswer(all []*mtproto.Document, offset, limit int32, hash int64) *mtproto.Users_SavedMusic {
	page := savedMusicPage(all, offset, limit)
	ids := make([]int64, len(page))
	for i, d := range page {
		ids[i] = d.GetId()
	}
	if hash != 0 && hash == savedMusicHash(ids) {
		return mtproto.MakeTLUsersSavedMusicNotModified(&mtproto.Users_SavedMusic{
			Count: int32(len(all)),
		}).To_Users_SavedMusic()
	}
	if page == nil {
		page = []*mtproto.Document{}
	}
	return mtproto.MakeTLUsersSavedMusic(&mtproto.Users_SavedMusic{
		Count:     int32(len(all)),
		Documents: page,
	}).To_Users_SavedMusic()
}
