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

package config

import (
	"github.com/teamgram/marmota/pkg/stores/sqlx"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	"github.com/teamgram/teamgram-server/pkg/musicswitch"

	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	// MusicClient is the music service (app/service/music). It may be
	// absent: the catalog then answers MUSIC_UNAVAILABLE.
	MusicClient zrpc.RpcClientConf
	// FileKey signs the file references of the tracks (task 135,
	// pkg/musicfiles); empty: no track is handed out.
	FileKey string `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// UserClient reads the owner of a playlist and who may see what a user
	// listens to.
	UserClient zrpc.RpcClientConf
	// SyncClient tells the caller's other sessions of a changed library, and
	// others of what the caller listens to.
	SyncClient sync_client.OutboxConf
	// KV is the Redis of bff: it counts the requests of each user
	// (internal/limits) and keeps what the users listen to (pkg/listening).
	KV kv.KvConf
	// Mysql has the listening history (pkg/musiclibrary).
	Mysql sqlx.Config
	// Section is whom the Music section is on for (ADR 0077 §11): the others
	// are not told what a user listens to.
	Section musicswitch.Switch `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
}
