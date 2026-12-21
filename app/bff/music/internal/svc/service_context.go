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

	"github.com/teamgram/marmota/pkg/net/rpcx"
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/config"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	"github.com/teamgram/teamgram-server/app/messenger/sync/sync"
	user_client "github.com/teamgram/teamgram-server/app/service/biz/user/client"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	musicclient "github.com/teamgram/teamgram-server/app/service/music/client"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/kv"
)

// Sync pushes updates to sessions: the sync client.
type Sync interface {
	SyncUpdatesNotMe(ctx context.Context, in *sync.TLSyncUpdatesNotMe) (*mtproto.Void, error)
}

// Users reads users: the user client.
type Users interface {
	UserGetMutableUsers(ctx context.Context, in *userpb.TLUserGetMutableUsers) (*userpb.Vector_ImmutableUser, error)
}

type ServiceContext struct {
	Config config.Config
	Music  musicclient.MusicClient
	// FileKey signs the file references of the tracks; nil: no track is
	// handed out.
	FileKey *musicfiles.Key
	// Limits bounds the requests of each user.
	Limits limits.Taker
	Users  Users
	Sync   Sync
	KV     kv.Store
}

func NewServiceContext(c config.Config) *ServiceContext {
	key, err := musicfiles.NewKey(c.FileKey)
	logx.Must(err)
	return &ServiceContext{
		Config:  c,
		FileKey: key,
		Limits:  limits.New(kv.NewStore(c.KV)),
		Music:   musicclient.NewMusicClient(rpcx.GetCachedRpcClient(c.MusicClient)),
		Users:   user_client.NewUserClient(rpcx.GetCachedRpcClient(c.UserClient)),
		Sync:    sync_client.MustNewSyncOutboxClient(c.SyncClient),
		KV:      kv.NewStore(c.KV),
	}
}
