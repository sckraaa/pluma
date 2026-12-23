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

// PlumaMusicGetPlayer answers where the caller stopped listening on any of
// their devices, however long ago.
// plumaMusic.getPlayer = plumaMusic.Player;
func (c *MusicCore) PlumaMusicGetPlayer(_ *mtproto.TLPlumaMusicGetPlayer) (*mtproto.PlumaMusic_Player, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	p, err := c.svcCtx.Library.Player(c.ctx, me)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.getPlayer", err)
	}
	tracks, err := c.svcCtx.Registry.Tracks(c.ctx, p.Queue)
	if err != nil {
		return nil, c.fail("plumaMusic.getPlayer", err)
	}
	out := &mtproto.PlumaMusic_Player{Date: int32(p.UpdatedAt / 1000), Queue: c.tracks(tracks)}
	if int(p.Index) < len(p.Queue) {
		for i, t := range tracks {
			if t.ID == p.Queue[p.Index] {
				out.Index, out.Position = int32(i), p.Position
			}
		}
	}
	return mtproto.MakeTLPlumaMusicPlayer(out).To_PlumaMusic_Player(), nil
}
