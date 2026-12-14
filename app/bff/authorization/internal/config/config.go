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
	"github.com/teamgram/teamgram-server/pkg/apiapp"
	"github.com/teamgram/teamgram-server/pkg/botkeys"
	"github.com/teamgram/teamgram-server/pkg/logincode"
	"github.com/teamgram/teamgram-server/pkg/mail"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	KV        kv.KvConf
	Mysql     sqlx.Config // phone allowlist, 2FA passwords
	LoginCode logincode.Config
	// ApiApps are the applications that may log in (task 124).
	ApiApps apiapp.Config `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// Mail sends the codes of the recovery email of the cloud password
	// (task 091, ADR 0058), keyed by LoginCode.HmacKey; off without a key.
	Mail              mail.Config
	UserClient        zrpc.RpcClientConf
	AuthsessionClient zrpc.RpcClientConf
	ChatClient        zrpc.RpcClientConf
	StatusClient      zrpc.RpcClientConf
	MsgClient         zrpc.RpcClientConf
	SyncClient        sync_client.OutboxConf
	// BotSecrets seals the keys a bot's login with its token stores
	// (auth.importBotAuthorization, task 106, ADR 0068, p. 3); none are
	// stored without a key.
	BotSecrets botkeys.Config `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
}
