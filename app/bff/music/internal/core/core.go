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

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type MusicCore struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
	MD *metadata.RpcMetadata
}

func New(ctx context.Context, svcCtx *svc.ServiceContext) *MusicCore {
	return &MusicCore{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
		MD:     metadata.RpcMetadataFromIncoming(ctx),
	}
}

// check refuses what no user may ask: the section is for people, bots
// have none.
func (c *MusicCore) check() error {
	if c.MD == nil {
		return mtproto.ErrInternalServerError
	}
	if c.MD.IsBot {
		return mtproto.ErrBotMethodInvalid
	}
	return nil
}

// fail answers an error of the music service. The errors of the protocol
// it answers (MUSIC_*, LIMIT_INVALID, its internal error) go on as they
// are; a service that is not running, does not answer in time or answers
// what is not an error of the protocol is MUSIC_UNAVAILABLE, a 400 (ADR
// 0077 §2: a 500 is sent again by the clients). Messenger and music stay
// apart: without the music service everything else of bff works.
func (c *MusicCore) fail(method string, err error) error {
	st, ok := status.FromError(err)
	if ok {
		switch code := st.Code(); {
		case code == codes.Unavailable, code == codes.DeadlineExceeded, code == codes.Canceled, code == codes.ResourceExhausted:
			c.Logger.Infof("%s: the music service: %v", method, err)
			return mtproto.ErrMusicUnavailable
		case code >= mtproto.ErrBadRequest && code <= mtproto.ErrInternal:
			return err
		}
	}
	c.Logger.Errorf("%s: the music service: %v", method, err)
	return mtproto.ErrMusicUnavailable
}
