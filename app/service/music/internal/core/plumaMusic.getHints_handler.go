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

// PlumaMusicGetHints completes what is being typed with items of the catalog
// known already, their covers with them. The engine is not asked.
// plumaMusic.getHints q:string = plumaMusic.Items;
func (c *MusicCore) PlumaMusicGetHints(in *mtproto.TLPlumaMusicGetHints) (*mtproto.PlumaMusic_Items, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	hints, err := c.svcCtx.Registry.Hints(c.ctx, in.GetQ(), MaxSuggestions)
	if err != nil {
		return nil, c.fail("plumaMusic.getHints", err)
	}
	list := make([]musiclibrary.Entry, len(hints))
	for i, h := range hints {
		list[i] = musiclibrary.Entry{Kind: h.Kind, ID: h.ID}
	}
	out, err := c.itemsNow(me, list, int32(len(list)), "")
	if err != nil {
		return nil, c.failLibrary("plumaMusic.getHints", err)
	}
	return out, nil
}
