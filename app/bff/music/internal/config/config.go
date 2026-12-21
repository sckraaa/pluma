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
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"

	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	// MusicClient is the music service (app/service/music). It may be
	// absent: the catalog then answers MUSIC_UNAVAILABLE.
	MusicClient zrpc.RpcClientConf
	// What the users listen to (task 140, pkg/listening): the state in KV,
	// who may see it by UserClient, the updates by SyncClient.
	KV         kv.KvConf
	UserClient zrpc.RpcClientConf
	SyncClient sync_client.OutboxConf
}
