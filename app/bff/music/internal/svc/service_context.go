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

package svc

import (
	"context"
	"time"

	"github.com/teamgram/marmota/pkg/net/rpcx"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/config"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	user_client "github.com/teamgram/teamgram-server/app/service/biz/user/client"
	musicclient "github.com/teamgram/teamgram-server/app/service/music/client"
	"github.com/teamgram/teamgram-server/pkg/listening"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/kv"
)

// PlayRecorder keeps what the users played: their history and the chart of
// Pluma (task 137).
type PlayRecorder interface {
	// RecordPlay records that userID began to play the track trackID at at.
	RecordPlay(ctx context.Context, userID, trackID int64, at time.Time) error
}

type ServiceContext struct {
	Config config.Config
	Music  musicclient.MusicClient
	// FileKey signs the file references of the tracks; nil: no track is
	// handed out.
	FileKey *musicfiles.Key
	// Limits bounds the requests of each user.
	Limits limits.Taker
	Users  user_client.UserClient
	Sync   sync_client.SyncClient
	KV     kv.Store
	// Listening is what the users listen to now (task 140).
	Listening *listening.Store
	// Plays records the plays; nil: they are not recorded.
	Plays PlayRecorder
}

func NewServiceContext(c config.Config) *ServiceContext {
	key, err := musicfiles.NewKey(c.FileKey)
	logx.Must(err)
	return &ServiceContext{
		Config:    c,
		FileKey:   key,
		Limits:    limits.New(kv.NewStore(c.KV)),
		Music:     musicclient.NewMusicClient(rpcx.GetCachedRpcClient(c.MusicClient)),
		Users:     user_client.NewUserClient(rpcx.GetCachedRpcClient(c.UserClient)),
		Sync:      sync_client.MustNewSyncOutboxClient(c.SyncClient),
		KV:        kv.NewStore(c.KV),
		Listening: listening.MustNewStore(c.KV),
	}
}
