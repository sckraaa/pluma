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
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

// PlumaMusicEditPlaylist changes a playlist of the caller: its texts, then
// remove, add and order, in this turn (musiclibrary.Edit).
// plumaMusic.editPlaylist flags:# playlist:InputPlumaMusicPlaylist title:flags.0?string about:flags.1?string add:flags.2?Vector<long> remove:flags.3?Vector<long> order:flags.4?Vector<long> = PlumaMusicPlaylist;
func (c *MusicCore) PlumaMusicEditPlaylist(in *mtproto.TLPlumaMusicEditPlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	e := musiclibrary.Edit{Add: in.GetAdd(), Remove: in.GetRemove(), Order: in.GetOrder()}
	if t := in.GetTitle(); t != nil {
		e.Title = &t.Value
	}
	if a := in.GetAbout(); a != nil {
		e.About = &a.Value
	}
	id := in.GetPlaylist().GetId()
	if err := c.svcCtx.Library.EditPlaylist(c.ctx, me, id, in.GetPlaylist().GetAccessHash(), e); err != nil {
		return nil, c.failLibrary("plumaMusic.editPlaylist", err)
	}
	out, err := c.playlist(me, id)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.editPlaylist", err)
	}
	return out, nil
}
