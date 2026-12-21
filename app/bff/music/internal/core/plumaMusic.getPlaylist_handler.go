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
)

// PlumaMusicGetPlaylist
// plumaMusic.getPlaylist playlist:InputPlumaMusicPlaylist offset:int limit:int hash:long = plumaMusic.PlaylistFull;
func (c *MusicCore) PlumaMusicGetPlaylist(in *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	r, err := c.svcCtx.Music.PlumaMusicGetPlaylist(c.ctx, in)
	if err != nil {
		return nil, c.fail("plumaMusic.getPlaylist", err)
	}
	if p := r.GetPlaylist(); p != nil {
		if r.Users, err = c.users(p.GetOwnerId()); err != nil {
			c.Logger.Errorf("plumaMusic.getPlaylist: the owner: %v", err)
			return nil, mtproto.ErrInternalServerError
		}
	}
	return r, nil
}
