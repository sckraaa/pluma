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
	"time"

	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/home"
	"github.com/teamgram/teamgram-server/app/service/music/internal/renditions"
	"github.com/teamgram/teamgram-server/app/service/music/internal/watch"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/zrpc"
)

// Config is music.yaml.
type Config struct {
	zrpc.RpcServerConf
	// Mysql keeps the registry of the catalog (migrate-20261221-music.sql).
	Mysql sqlx.Config
	// Engine is the music engine and the service's account in it.
	Engine engine.Config
	// CoverWait is how long an answer waits for covers not stored yet;
	// the rest are stored in the background for the next answer.
	CoverWait time.Duration `json:",default=400ms"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// SearchWait is how long plumaMusic.search waits for the engine before
	// it answers from the registry.
	SearchWait time.Duration `json:",default=6s"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// KV keeps the answers of searches for a while (pkg/musicquery).
	KV kv.KvConf
	// Renditions is the cache of the audio files (task 135,
	// migrate-20261222-music-135.sql).
	Renditions renditions.Config
	// Clips is the cache of the music videos beside them (task 155,
	// migrate-20261222-music-155.sql).
	Clips renditions.ClipsConfig
	// SignIn are our applications in the services people sign in to, so that
	// their whole library moves here (task 166): their public ids.
	SignIn SignIn `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// Canary proves that the source still gives recordings (task 133).
	Canary watch.Canary
	// Charts is what the charts are made of (task 138,
	// migrate-20261222-music-138.sql).
	Charts home.Charts
	// IdGen gives the ids of their documents.
	IdGen zrpc.RpcClientConf
	// Dfs and Media store the covers as photos of Pluma.
	Dfs   zrpc.RpcClientConf
	Media zrpc.RpcClientConf
}

// SignIn are the ids, empty for none.
type SignIn struct {
	GoogleClientID  string `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	SpotifyClientID string `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
}
