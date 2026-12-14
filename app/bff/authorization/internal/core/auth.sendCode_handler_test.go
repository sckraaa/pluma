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
	"context"
	"errors"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/authorization/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/apiapp"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	testAppId   = 10001
	testAppHash = "41ea38d2d0f65e642f3147e47c7e28b6"
)

// auth.sendCode of an application that is not on the list is API_ID_INVALID
// before anything else is looked at (task 124); a listed one goes on to the
// phone, whose absence is PHONE_NUMBER_INVALID. Neither reaches the login
// codes, which the core has none of.
func TestSendCodeChecksTheApp(t *testing.T) {
	ctx := context.Background()
	apps, err := apiapp.New(apiapp.Config{Apps: []apiapp.App{{Name: "android", Id: testAppId, Hash: testAppHash}}})
	if err != nil {
		t.Fatal(err)
	}
	c := &AuthorizationCore{ctx: ctx, Logger: logx.WithContext(ctx), MD: &metadata.RpcMetadata{PermAuthKeyId: 7},
		svcCtx: &svc.ServiceContext{ApiApps: apps}}
	for _, app := range []struct {
		id   int32
		hash string
	}{{1, "e2e"}, {2040, "0123456789abcdef0123456789abcdef"}, {testAppId, "0123456789abcdef0123456789abcdef"}, {testAppId + 1, testAppHash}} {
		_, err := c.AuthSendCode(&mtproto.TLAuthSendCode{PhoneNumber: "+79991234567", ApiId: app.id, ApiHash: app.hash})
		if !errors.Is(err, mtproto.ErrApiIdInvalid) {
			t.Errorf("api_id %d: %v, want API_ID_INVALID", app.id, err)
		}
	}
	_, err = c.AuthSendCode(&mtproto.TLAuthSendCode{PhoneNumber: "", ApiId: testAppId, ApiHash: testAppHash})
	if !errors.Is(err, mtproto.ErrPhoneNumberInvalid) {
		t.Fatalf("a listed app: %v, want PHONE_NUMBER_INVALID", err)
	}
}
