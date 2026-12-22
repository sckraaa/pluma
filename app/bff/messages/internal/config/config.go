// Copyright 2022 Teamgram Authors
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
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package config

import (
	"github.com/teamgram/marmota/pkg/stores/sqlx"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	"github.com/teamgram/teamgram-server/pkg/logincode"
	"github.com/teamgram/teamgram-server/pkg/musicswitch"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	UserClient    zrpc.RpcClientConf
	ChatClient    zrpc.RpcClientConf
	MsgClient     zrpc.RpcClientConf
	DialogClient  zrpc.RpcClientConf
	IdgenClient   zrpc.RpcClientConf
	MessageClient zrpc.RpcClientConf
	MediaClient   zrpc.RpcClientConf
	UpdatesClient zrpc.RpcClientConf
	SyncClient    sync_client.OutboxConf
	// The cards of links (pkg/webpage, task 023): their cache and the
	// storage of their pictures.
	Mysql     sqlx.Config
	DfsClient zrpc.RpcClientConf
	// ChannelClient reads the history of channels (task 039).
	ChannelClient zrpc.RpcClientConf
	// LoginCode (only its HmacKey) and KV reach the pending login codes, so
	// that a code the account sends to a chat is invalidated (task 098,
	// logincode.Invalidator).
	LoginCode logincode.Config
	KV        kv.KvConf
	// MusicClient is the music service, whose tracks, albums and playlists
	// messages carry (task 139). It may be absent: such a send then answers
	// MUSIC_UNAVAILABLE and every other one goes on.
	MusicClient zrpc.RpcClientConf
	// Music is whom the Music section is on for (ADR 0077 §11): the others
	// send no message with an item of the section.
	Music musicswitch.Switch `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// AuthsessionClient tells whether the client of a key reads the messages
	// of the Music section (task 139).
	AuthsessionClient zrpc.RpcClientConf
}
