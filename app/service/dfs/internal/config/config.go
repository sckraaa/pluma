/*
 * Created from 'scheme.tl' by 'mtprotoc'
 *
 * Copyright (c) 2021-present,  Teamgram Studio (https://teamgram.io).
 *  All rights reserved.
 *
 * Author: teamgramio (teamgram.io@gmail.com)
 */

package config

import (
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/rest"

	"github.com/teamgram/teamgram-server/app/service/dfs/internal/minio_util"
	"github.com/teamgram/teamgram-server/app/service/dfs/internal/model"

	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf
	MiniHttp rest.RestConf
	Minio    minio_util.MinioConfig
	IdGen    zrpc.RpcClientConf
	SSDB     kv.KvConf
	// Parts of uploads on disk (task 057).
	Parts model.PartsConf `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// Music is where the audio files of the Music section are read (task
	// 135, docs/ops/music.md).
	Music MusicConf `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
}

// MusicConf is Music of dfs.yaml.
type MusicConf struct {
	// Dir is the music directory the music service writes, mounted
	// read-only; empty: there is no Music section here.
	Dir string `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
}
