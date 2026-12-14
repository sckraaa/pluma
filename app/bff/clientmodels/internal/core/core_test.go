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
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/clientmodels/internal/svc"
	"github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/clientmodels"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type models []clientmodels.Model

func (m models) List(_ context.Context, kind clientmodels.Kind) ([]clientmodels.Model, error) {
	var out []clientmodels.Model
	for _, x := range m {
		if x.Kind == kind {
			out = append(out, x)
		}
	}
	return out, nil
}

// documents has every document but number 9.
type documents struct{}

func (documents) MediaGetDocumentList(_ context.Context, in *media.TLMediaGetDocumentList) (*media.Vector_Document, error) {
	out := &media.Vector_Document{}
	for _, id := range in.IdList {
		if id != 9 {
			out.Datas = append(out.Datas, mtproto.MakeTLDocument(&mtproto.Document{Id: id}).To_Document())
		}
	}
	return out, nil
}

func newCore(t *testing.T, bot bool, m models) *ClientModelsCore {
	t.Helper()
	r := miniredis.RunT(t)
	return &ClientModelsCore{
		ctx:    context.Background(),
		Logger: logx.WithContext(context.Background()),
		MD:     &metadata.RpcMetadata{UserId: 5, IsBot: bot},
		svcCtx: &svc.ServiceContext{Models: m, Documents: documents{}, KV: kv.NewStore(kv.KvConf{cache.NodeConf{
			RedisConf: redis.RedisConf{Host: r.Addr(), Type: redis.NodeType}, Weight: 100}})},
	}
}

func TestTranscriptionModels(t *testing.T) {
	c := newCore(t, false, models{
		{Kind: clientmodels.Speech, Line: "vad", MinVersion: 1, Languages: []string{"silero-vad"}, DocumentID: 1},
		{Kind: clientmodels.Speech, Line: "vad", MinVersion: 7, Languages: []string{"silero-vad"}, DocumentID: 2},
		{Kind: clientmodels.Speech, Line: "gone", MinVersion: 1, DocumentID: 9},
		{Kind: clientmodels.Voip, Line: "opus-dred", MinVersion: 1, DocumentID: 3},
	})
	for version, want := range map[int32]int64{6: 1, 7: 2} {
		r, err := c.MessagesGetTranscriptionModels(&mtproto.TLMessagesGetTranscriptionModels{Version: version})
		if err != nil || len(r.Datas) != 1 || r.Datas[0].GetDocument().GetId() != want || r.Datas[0].GetLanguages()[0] != "silero-vad" {
			t.Errorf("version %d: %v, %v", version, r, err)
		}
	}
	if r, err := c.MessagesGetVoipModels(&mtproto.TLMessagesGetVoipModels{Version: 1}); err != nil || len(r.Datas) != 1 || r.Datas[0].GetDocument().GetId() != 3 {
		t.Errorf("voip: %v, %v", r, err)
	}
}

func TestLimits(t *testing.T) {
	c := newCore(t, false, nil)
	for i := range 20 {
		if r, err := c.MessagesGetTranscriptionModels(&mtproto.TLMessagesGetTranscriptionModels{Version: 7}); err != nil || len(r.Datas) != 0 {
			t.Fatalf("request %d: %v, %v", i, r, err)
		}
	}
	if _, err := c.MessagesGetTranscriptionModels(&mtproto.TLMessagesGetTranscriptionModels{Version: 7}); err == nil || err.Error() != mtproto.NewErrFloodWaitX(60).Error() {
		t.Errorf("the 21st request in a minute: %v", err)
	}
	if _, err := newCore(t, true, nil).MessagesGetVoipModels(&mtproto.TLMessagesGetVoipModels{}); err == nil {
		t.Error("a bot is served")
	}
}
