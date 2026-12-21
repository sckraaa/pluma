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

// PlumaMusicClearHistory deletes the caller's listening history.
// plumaMusic.clearHistory = Bool;
func (c *MusicCore) PlumaMusicClearHistory(*mtproto.TLPlumaMusicClearHistory) (*mtproto.Bool, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	if err := c.svcCtx.Library.ClearHistory(c.ctx, me); err != nil {
		return nil, c.failLibrary("plumaMusic.clearHistory", err)
	}
	return mtproto.BoolTrue, nil
}
