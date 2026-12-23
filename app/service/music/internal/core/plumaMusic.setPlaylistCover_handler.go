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
	"github.com/teamgram/teamgram-server/pkg/mediaerr"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	"google.golang.org/protobuf/proto"
)

// PlumaMusicSetPlaylistCover gives a playlist of the caller their own cover,
// a picture they uploaded; without one the cover drawn of the tracks comes
// back.
// plumaMusic.setPlaylistCover flags:# playlist:InputPlumaMusicPlaylist file:flags.0?InputFile = PlumaMusicPlaylist;
func (c *MusicCore) PlumaMusicSetPlaylistCover(in *mtproto.TLPlumaMusicSetPlaylistCover) (*mtproto.PlumaMusicPlaylist, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	id, hash := in.GetPlaylist().GetId(), in.GetPlaylist().GetAccessHash()
	var photo []byte
	if in.GetFile() != nil {
		// The playlist first: nothing is stored for one that is not theirs.
		p, err := c.svcCtx.Library.Playlist(c.ctx, id, hash)
		if err == nil && p.OwnerID != me {
			err = musiclibrary.ErrPlaylist
		}
		if err != nil {
			return nil, c.failLibrary("plumaMusic.setPlaylistCover", err)
		}
		stored, err := c.svcCtx.Media.MediaUploadPhotoFile(c.ctx, &media.TLMediaUploadPhotoFile{OwnerId: c.MD.GetPermAuthKeyId(), File: in.GetFile()})
		if err != nil {
			c.Logger.Infof("plumaMusic.setPlaylistCover: %v", err)
			return nil, mediaerr.ForClient(err)
		}
		if stored.GetPredicateName() != mtproto.Predicate_photo || stored.GetId() == 0 {
			return nil, mtproto.ErrPhotoInvalid
		}
		if photo, err = proto.Marshal(stored); err != nil {
			return nil, c.fail("plumaMusic.setPlaylistCover", err)
		}
	}
	if err := c.svcCtx.Library.SetPlaylistCover(c.ctx, me, id, hash, photo); err != nil {
		return nil, c.failLibrary("plumaMusic.setPlaylistCover", err)
	}
	out, err := c.playlist(me, id)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.setPlaylistCover", err)
	}
	return out, nil
}
