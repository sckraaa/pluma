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

package service

import (
	"context"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/clientmodels/internal/core"
	"github.com/teamgram/teamgram-server/app/bff/clientmodels/internal/svc"
)

// Service is RPCClientModels.
type Service struct {
	svcCtx *svc.ServiceContext
}

var _ mtproto.RPCClientModelsServer = (*Service)(nil)

func New(ctx *svc.ServiceContext) *Service {
	return &Service{svcCtx: ctx}
}

// MessagesGetTranscriptionModels
// messages.getTranscriptionModels#81f6321 version:int = Vector<TranscriptionModel>;
func (s *Service) MessagesGetTranscriptionModels(ctx context.Context, request *mtproto.TLMessagesGetTranscriptionModels) (*mtproto.Vector_TranscriptionModel, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("messages.getTranscriptionModels - metadata: {%s}, version: %d", c.MD, request.GetVersion())
	return c.MessagesGetTranscriptionModels(request)
}

// MessagesGetVoipModels
// messages.getVoipModels#208de40b version:int = Vector<VoipModel>;
func (s *Service) MessagesGetVoipModels(ctx context.Context, request *mtproto.TLMessagesGetVoipModels) (*mtproto.Vector_VoipModel, error) {
	c := core.New(ctx, s.svcCtx)
	c.Logger.Debugf("messages.getVoipModels - metadata: {%s}, version: %d", c.MD, request.GetVersion())
	return c.MessagesGetVoipModels(request)
}
