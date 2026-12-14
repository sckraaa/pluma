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

//go:build e2e

package e2e

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// Only the applications of the server log in (task 124): auth.sendCode and
// auth.exportLoginToken of an api_id and api_hash that bff does not list
// are API_ID_INVALID (400), as core.telegram.org/method/auth.sendCode lists
// it; the pair of Pluma's Android app (its config/app.env, the server's
// config) gets a code.
func TestLoginOnlyFromListedApps(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	phone := testPhones(t, 1)[0]
	admin(t, "allowlist", "add", phone, "e2e test")

	c, err := mtclient.Dial(ctx, config(t, "e2e apps"))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	closeChecked(t, "apps", c)

	sendCode := func(apiId int32, apiHash string) (mtproto.TLObject, error) {
		req := &mtproto.TLAuthSendCode{
			Constructor: c.Constructor(mtproto.Predicate_auth_sendCode),
			PhoneNumber: phone,
			ApiId:       apiId,
			ApiHash:     apiHash,
			Settings:    &mtproto.CodeSettings{Constructor: c.Constructor(mtproto.Predicate_codeSettings)},
		}
		o, err := c.Invoke(ctx, req)
		if e := (*mtclient.RPCError)(nil); errors.As(err, &e) && strings.HasPrefix(e.Message, "FLOOD_WAIT_") {
			resetLoginsPerAddress(t)
			o, err = c.Invoke(ctx, req)
		}
		return o, err
	}
	invalid := func(step string, err error) {
		t.Helper()
		var e *mtclient.RPCError
		if !errors.As(err, &e) || e.Code != 400 || e.Message != "API_ID_INVALID" {
			t.Fatalf("%s: %v, want 400 API_ID_INVALID", step, err)
		}
	}

	// The pairs of the scripts seen on the server, and Pluma's id with
	// another hash.
	_, err = sendCode(2040, "0123456789abcdef0123456789abcdef")
	invalid("auth.sendCode of api_id 2040", err)
	_, err = sendCode(1, "e2e")
	invalid("auth.sendCode of api_id 1", err)
	_, err = sendCode(10001, "0123456789abcdef0123456789abcdef")
	invalid("auth.sendCode of api_id 10001 with another hash", err)
	_, err = c.Invoke(ctx, &mtproto.TLAuthExportLoginToken{
		Constructor: c.Constructor(mtproto.Predicate_auth_exportLoginToken),
		ApiId:       2040,
		ApiHash:     "0123456789abcdef0123456789abcdef",
	})
	invalid("auth.exportLoginToken of api_id 2040", err)

	o, err := sendCode(10001, "41ea38d2d0f65e642f3147e47c7e28b6")
	sent := sentCodeOf(t, o, err, "auth.sendCode of Pluma for Android")
	if sent.GetPhoneCodeHash() == "" {
		t.Fatal("auth.sendCode of Pluma for Android: no phone_code_hash")
	}
}
