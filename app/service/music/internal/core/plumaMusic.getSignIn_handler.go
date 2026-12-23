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

// PlumaMusicGetSignIn tells whether the library is still read, and how it ended.
// plumaMusic.getSignIn id:string = PlumaMusicSignIn;
func (c *MusicCore) PlumaMusicGetSignIn(in *mtproto.TLPlumaMusicGetSignIn) (*mtproto.PlumaMusicSignIn, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	if c.svcCtx.SignIns == nil {
		return nil, mtproto.ErrMusicSignInInvalid
	}
	s, err := c.svcCtx.SignIns.Store.Get(c.ctx, me, in.GetId())
	if err != nil {
		return nil, c.failSignIn("plumaMusic.getSignIn", err)
	}
	return signInOf(s), nil
}
