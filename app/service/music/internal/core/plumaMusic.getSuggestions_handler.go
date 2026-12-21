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

// PlumaMusicGetSuggestions
// plumaMusic.getSuggestions q:string = Vector<string>;
//
// Completions of what is being typed, from the registry alone: the engine
// is not asked (ADR 0077 §3).
func (c *MusicCore) PlumaMusicGetSuggestions(in *mtproto.TLPlumaMusicGetSuggestions) (*mtproto.Vector_String, error) {
	list, err := c.svcCtx.Registry.Suggestions(c.ctx, in.GetQ(), MaxSuggestions)
	if err != nil {
		return nil, c.fail("plumaMusic.getSuggestions", err)
	}
	if list == nil {
		list = []string{}
	}
	return &mtproto.Vector_String{Datas: list}, nil
}
