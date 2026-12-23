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

// maxMissing bounds the names of one answer.
const maxMissing = 1000

// PlumaMusicGetTransferMissing answers what the catalog has not of a list the
// caller moved, "Artist — Title" each.
// plumaMusic.getTransferMissing id:long = Vector<string>;
func (c *MusicCore) PlumaMusicGetTransferMissing(in *mtproto.TLPlumaMusicGetTransferMissing) (*mtproto.Vector_String, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	names, err := c.svcCtx.Library.MissingNames(c.ctx, me, in.GetId(), maxMissing)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.getTransferMissing", err)
	}
	out := &mtproto.Vector_String{Datas: make([]string, len(names))}
	for i, n := range names {
		out.Datas[i] = n.Title
		if n.Artist != "" {
			out.Datas[i] = n.Artist + " — " + n.Title
		}
	}
	return out, nil
}
