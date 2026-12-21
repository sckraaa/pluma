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

package server

import (
	"context"
	"flag"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/config"
	"github.com/teamgram/teamgram-server/app/service/music/internal/core"
	"github.com/teamgram/teamgram-server/app/service/music/internal/server/grpc"
	"github.com/teamgram/teamgram-server/app/service/music/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/conf"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
)

var configFile = flag.String("f", "etc/music.yaml", "the config file")

type Server struct {
	grpcSrv *zrpc.RpcServer
	// stop ends the work of the background.
	stop context.CancelFunc
}

func New() *Server {
	return new(Server)
}

func (s *Server) Initialize() error {
	var c config.Config
	conf.MustLoad(*configFile, &c)

	// The config carries secrets from the environment (passwords, keys): never log it whole.
	logx.Infof("loaded config %s", *configFile)

	ctx, err := svc.NewServiceContext(c)
	if err != nil {
		return err
	}
	// The engine is asked once at the start, so that its account is
	// created and a wrong password shows in the log at once; the service
	// starts whether it answers or not.
	pingCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := ctx.Engine.Ping(pingCtx); err != nil {
		logx.Errorf("music: the engine does not answer yet: %v", err)
	}
	cancel()
	background, stop := context.WithCancel(context.Background())
	s.stop = stop
	core.MeasureLibraries(background, ctx.Library)
	s.grpcSrv = grpc.New(ctx, c.RpcServerConf)

	go func() {
		go s.grpcSrv.Start()
	}()
	return nil
}

func (s *Server) RunLoop() {
}

func (s *Server) Destroy() {
	s.stop()
	s.grpcSrv.Stop()
}
