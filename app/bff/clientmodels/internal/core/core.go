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

// Package core answers with the models the clients run themselves (task 121):
// the documents they download for speech recognition and for the recovery of
// lost sound in calls.
package core

import (
	"context"
	"strconv"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/clientmodels/internal/svc"
	"github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/clientmodels"

	"github.com/zeromicro/go-zero/core/logx"
)

// internalWait is the X of the FLOOD_WAIT_X answered when the models cannot
// be read. Never 500: Android and tdesktop repeat a 500 without end.
const internalWait = 60

// The limits of the method Telegram's integration guide names (Telegram-iOS
// docs/superpowers/specs/2026-11-16-tinyasr-server-models-design.md).
var limits = []struct {
	name   string
	per    int64
	window int
}{{"m", 20, 60}, {"h", 200, 3600}}

type ClientModelsCore struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
	MD *metadata.RpcMetadata
}

func New(ctx context.Context, svcCtx *svc.ServiceContext) *ClientModelsCore {
	return &ClientModelsCore{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
		MD:     metadata.RpcMetadataFromIncoming(ctx),
	}
}

// record is a model with its document.
type record struct {
	clientmodels.Model
	Document *mtproto.Document
}

// models returns what a client with the library of version takes; none when
// none are stored. A model whose document is gone is left out.
func (c *ClientModelsCore) models(method string, kind clientmodels.Kind, version int32) ([]record, error) {
	if c.MD.IsBot {
		return nil, mtproto.ErrBotMethodInvalid
	}
	if err := c.allow(kind); err != nil {
		return nil, err
	}
	all, err := c.svcCtx.Models.List(c.ctx, kind)
	if err != nil {
		c.Logger.Errorf("%s - error: %v", method, err)
		return nil, mtproto.NewErrFloodWaitX(internalWait)
	}
	taken := clientmodels.Select(all, version)
	if len(taken) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(taken))
	for _, m := range taken {
		ids = append(ids, m.DocumentID)
	}
	list, err := c.svcCtx.Documents.MediaGetDocumentList(c.ctx, &media.TLMediaGetDocumentList{IdList: ids})
	if err != nil {
		c.Logger.Errorf("%s - documents: %v", method, err)
		return nil, mtproto.NewErrFloodWaitX(internalWait)
	}
	docs := map[int64]*mtproto.Document{}
	for _, d := range list.GetDatas() {
		if d.GetPredicateName() == mtproto.Predicate_document {
			docs[d.GetId()] = d
		}
	}
	out := make([]record, 0, len(taken))
	for _, m := range taken {
		if d := docs[m.DocumentID]; d != nil {
			out = append(out, record{m, d})
		} else {
			c.Logger.Errorf("%s - the document %d of %s is gone", method, m.DocumentID, m.Line)
		}
	}
	return out, nil
}

// allow counts the requests of the user in each window. The models are public
// files: with the counters away the request goes on.
func (c *ClientModelsCore) allow(kind clientmodels.Kind) error {
	for _, l := range limits {
		key := "client_models:" + string(kind) + ":" + l.name + ":" + strconv.FormatInt(c.MD.UserId, 10)
		n, err := c.svcCtx.KV.IncrCtx(c.ctx, key)
		if err != nil {
			c.Logger.Errorf("client models - the counter: %v", err)
			return nil
		}
		ttl := 0
		if n > 1 && n <= l.per {
			continue
		}
		if n > l.per {
			if ttl, err = c.svcCtx.KV.TtlCtx(c.ctx, key); err != nil {
				c.Logger.Errorf("client models - the counter: %v", err)
				return nil
			}
		}
		if ttl <= 0 {
			// The first of the window, or a window that lost its expiry (a
			// crash between the two calls).
			if err = c.svcCtx.KV.ExpireCtx(c.ctx, key, l.window); err != nil {
				c.Logger.Errorf("client models - the counter: %v", err)
			}
			ttl = l.window
		}
		if n > l.per {
			return mtproto.NewErrFloodWaitX(int32(ttl)) //nolint:gosec // G115: at most the window
		}
	}
	return nil
}
