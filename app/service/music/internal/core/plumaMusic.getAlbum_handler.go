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
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
)

// PlumaMusicGetAlbum
// plumaMusic.getAlbum id:long = plumaMusic.AlbumFull;
func (c *MusicCore) PlumaMusicGetAlbum(in *mtproto.TLPlumaMusicGetAlbum) (*mtproto.PlumaMusic_AlbumFull, error) {
	if in.GetId() <= 0 {
		return nil, mtproto.ErrMusicAlbumInvalid
	}
	album, list, err := c.svcCtx.Registry.AlbumFull(c.ctx, in.GetId())
	if err != nil {
		return nil, c.fail("plumaMusic.getAlbum", err)
	}
	if album == nil {
		return nil, mtproto.ErrMusicAlbumInvalid
	}
	if len(list) > 0 {
		c.svcCtx.Files.Soon(list[0].ID)
	}
	c.ensureCovers(append([]*registry.Cover{album.Cover}, trackCovers(list)...))
	return mtproto.MakeTLPlumaMusicAlbumFull(&mtproto.PlumaMusic_AlbumFull{
		Album:  c.album(album),
		Tracks: c.tracks(list),
	}).To_PlumaMusic_AlbumFull(), nil
}
