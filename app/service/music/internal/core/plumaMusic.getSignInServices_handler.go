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

// PlumaMusicGetSignInServices are the services a person can sign in to, so that
// their whole library moves here (task 166); none where no application of ours
// is set up.
// plumaMusic.getSignInServices = Vector<string>;
func (c *MusicCore) PlumaMusicGetSignInServices(_ *mtproto.TLPlumaMusicGetSignInServices) (*mtproto.Vector_String, error) {
	out := &mtproto.Vector_String{Datas: []string{}}
	if c.svcCtx.SignIns != nil {
		for _, s := range c.svcCtx.SignIns.Services {
			out.Datas = append(out.Datas, s.Name)
		}
	}
	return out, nil
}
