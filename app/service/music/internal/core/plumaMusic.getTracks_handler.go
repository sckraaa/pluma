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

// PlumaMusicGetTracks
// plumaMusic.getTracks id:Vector<long> = Vector<PlumaMusicTrack>;
//
// The tracks of the registry in the order asked; an id it does not have is
// left out, as users.getUsers leaves out a user it cannot give.
func (c *MusicCore) PlumaMusicGetTracks(in *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error) {
	if len(in.GetId()) > MaxTracks {
		return nil, mtproto.ErrLimitInvalid
	}
	list, err := c.svcCtx.Registry.Tracks(c.ctx, in.GetId())
	if err != nil {
		return nil, c.fail("plumaMusic.getTracks", err)
	}
	c.ensureCovers(trackCovers(list))
	return &mtproto.Vector_PlumaMusicTrack{Datas: c.tracks(list)}, nil
}
