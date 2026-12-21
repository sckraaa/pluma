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

// PlumaMusicCreatePlaylist makes a playlist of the caller.
// plumaMusic.createPlaylist flags:# title:string about:flags.0?string tracks:Vector<long> = PlumaMusicPlaylist;
func (c *MusicCore) PlumaMusicCreatePlaylist(in *mtproto.TLPlumaMusicCreatePlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	id, err := c.svcCtx.Library.CreatePlaylist(c.ctx, me, in.GetTitle(), in.GetAbout().GetValue(), in.GetTracks())
	if err != nil {
		return nil, c.failLibrary("plumaMusic.createPlaylist", err)
	}
	out, err := c.playlist(me, id)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.createPlaylist", err)
	}
	return out, nil
}
