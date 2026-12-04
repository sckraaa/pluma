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
	"fmt"

	"github.com/teamgram/marmota/pkg/net/rpcx"
	"github.com/teamgram/marmota/pkg/stores/sqlx"
	media_client "github.com/teamgram/teamgram-server/app/service/media/client"
	"github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/clientmodels"
	"github.com/teamgram/teamgram-server/pkg/userbox"

	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	Mysql       sqlx.Config // client_models
	KV          kv.KvConf   // the rate of the requests
	MediaClient zrpc.RpcClientConf
}

// Models lists the stored models: *clientmodels.Store.
type Models interface {
	List(ctx context.Context, kind clientmodels.Kind) ([]clientmodels.Model, error)
}

// Documents reads documents: the media client.
type Documents interface {
	MediaGetDocumentList(ctx context.Context, in *media.TLMediaGetDocumentList) (*media.Vector_Document, error)
}

type ServiceContext struct {
	Models    Models
	Documents Documents
	KV        kv.Store
}

func NewServiceContext(c Config) *ServiceContext {
	db, err := userbox.Open(c.Mysql.DSN)
	if err != nil {
		panic(fmt.Errorf("client models: %w", err))
	}
	return &ServiceContext{
		Models:    clientmodels.NewStore(db),
		Documents: media_client.NewMediaClient(rpcx.GetCachedRpcClient(c.MediaClient)),
		KV:        kv.NewStore(c.KV),
	}
}
