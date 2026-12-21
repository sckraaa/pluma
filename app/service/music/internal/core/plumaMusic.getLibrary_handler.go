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
	"strconv"

	"github.com/teamgram/proto/mtproto"
)

// PlumaMusicGetLibrary answers a page of the caller's library, the last
// saved first; plumaMusicFilterAll takes every kind in one order.
// plumaMusic.getLibrary filter:PlumaMusicFilter offset:string limit:int hash:long = plumaMusic.Items;
func (c *MusicCore) PlumaMusicGetLibrary(in *mtproto.TLPlumaMusicGetLibrary) (*mtproto.PlumaMusic_Items, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	kind, err := filterKind(in.GetFilter())
	if err != nil {
		return nil, err
	}
	before, err := libraryOffset(in.GetOffset())
	if err != nil {
		return nil, err
	}
	page, err := c.svcCtx.Library.Page(c.ctx, me, kind, before, pageLimit(in.GetLimit()))
	if err != nil {
		return nil, c.failLibrary("plumaMusic.getLibrary", err)
	}
	next := ""
	if page.Next != 0 {
		next = strconv.FormatInt(page.Next, 10)
	}
	out, err := c.items(me, page.Entries, page.Count, next)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.getLibrary", err)
	}
	if in.GetHash() == out.Hash {
		return mtproto.MakeTLPlumaMusicItemsNotModified(nil).To_PlumaMusic_Items(), nil
	}
	return out, nil
}
