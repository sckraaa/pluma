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

// PlumaMusicSavePlayer keeps where the caller is in what they listen to.
// plumaMusic.savePlayer queue:Vector<long> index:int position:int = Bool;
func (c *MusicCore) PlumaMusicSavePlayer(in *mtproto.TLPlumaMusicSavePlayer) (*mtproto.Bool, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	p := musiclibrary.Player{Queue: in.GetQueue(), Index: in.GetIndex(), Position: in.GetPosition()}
	if err := c.svcCtx.Library.SavePlayer(c.ctx, me, p); err != nil {
		return nil, c.failLibrary("plumaMusic.savePlayer", err)
	}
	return mtproto.BoolTrue, nil
}
