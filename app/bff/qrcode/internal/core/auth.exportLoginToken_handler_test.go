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
	"github.com/teamgram/teamgram-server/app/bff/qrcode/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/apiapp"

	"github.com/zeromicro/go-zero/core/logx"
)

// A QR login of an application that is not on the list is API_ID_INVALID
// before any token is made (task 124): the core has no store to make one in.
func TestExportLoginTokenChecksTheApp(t *testing.T) {
	ctx := context.Background()
	apps, err := apiapp.New(apiapp.Config{Apps: []apiapp.App{{Name: "web", Id: 10004, Hash: "036e9bcfb4175b817eae73952c7da3c5"}}})
	if err != nil {
		t.Fatal(err)
	}
	c := &QrCodeCore{ctx: ctx, Logger: logx.WithContext(ctx), MD: &metadata.RpcMetadata{PermAuthKeyId: 7},
		svcCtx: &svc.ServiceContext{ApiApps: apps}}
	for _, app := range []struct {
		id   int32
		hash string
	}{{1, "e2e"}, {10004, "036e9bcfb4175b817eae73952c7da3c6"}, {10001, "036e9bcfb4175b817eae73952c7da3c5"}} {
		_, err := c.AuthExportLoginToken(&mtproto.TLAuthExportLoginToken{ApiId: app.id, ApiHash: app.hash})
		if !errors.Is(err, mtproto.ErrApiIdInvalid) {
			t.Errorf("api_id %d: %v, want API_ID_INVALID", app.id, err)
		}
	}
}
