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
	"errors"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/musicsignin"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// signInOf is a sign-in as the clients read it.
func signInOf(s *musicsignin.SignIn) *mtproto.PlumaMusicSignIn {
	out := &mtproto.PlumaMusicSignIn{Id: s.ID, Service: s.Service, Reading: s.Reading, Done: s.Done}
	if s.Error != "" {
		out.Error = wrapperspb.String(s.Error)
	}
	return mtproto.MakeTLPlumaMusicSignIn(out).To_PlumaMusicSignIn()
}

// failSignIn answers an error of a sign-in.
func (c *MusicCore) failSignIn(method string, err error) error {
	if errors.Is(err, musicsignin.ErrInvalid) {
		return mtproto.ErrMusicSignInInvalid
	}
	return c.fail(method, err)
}
