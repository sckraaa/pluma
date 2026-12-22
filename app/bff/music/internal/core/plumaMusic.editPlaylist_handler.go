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
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
)

// PlumaMusicEditPlaylist
// plumaMusic.editPlaylist flags:# playlist:InputPlumaMusicPlaylist title:flags.0?string about:flags.1?string add:flags.2?Vector<long> remove:flags.3?Vector<long> order:flags.4?Vector<long> = PlumaMusicPlaylist;
func (c *MusicCore) PlumaMusicEditPlaylist(in *mtproto.TLPlumaMusicEditPlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	if err := c.svcCtx.Limits.Take(c.ctx, limits.PlaylistEdit, c.MD.UserId); err != nil {
		return nil, err
	}
	r, err := c.svcCtx.Music.PlumaMusicEditPlaylist(c.ctx, in)
	if err != nil {
		return nil, c.fail("plumaMusic.editPlaylist", err)
	}
	c.libraryChanged("plumaMusic.editPlaylist")
	return r, nil
}
