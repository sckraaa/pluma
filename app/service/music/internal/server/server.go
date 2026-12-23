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
	"github.com/zeromicro/go-zero/core/threading"
	"github.com/zeromicro/go-zero/zrpc"
)

var configFile = flag.String("f", "etc/music.yaml", "the config file")

type Server struct {
	grpcSrv *zrpc.RpcServer
	svcCtx  *svc.ServiceContext
	// stop ends the work beside the requests, background waits for it.
	stop       context.CancelFunc
	background *threading.RoutineGroup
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
	s.svcCtx = ctx
	s.grpcSrv = grpc.New(ctx, c.RpcServerConf)
	s.startBackground()
	go s.grpcSrv.Start()
	return nil
}

// startBackground starts what runs beside the requests until stop.
func (s *Server) startBackground() {
	ctx, stop := context.WithCancel(context.Background())
	s.stop, s.background = stop, threading.NewRoutineGroup()
	s.background.RunSafe(func() { s.svcCtx.Files.Run(ctx) })
	if s.svcCtx.Clips != nil {
		s.background.RunSafe(func() { s.svcCtx.Clips.Run(ctx) })
	}
	s.background.RunSafe(func() { s.svcCtx.Registry.Run(ctx) })
	s.background.RunSafe(func() { s.svcCtx.Watch.Run(ctx) })
	s.background.RunSafe(func() { core.MeasureLibraries(ctx, s.svcCtx.Library) })
	s.background.RunSafe(func() { s.svcCtx.Home.Run(ctx) })
	if s.svcCtx.Transfers != nil {
		s.background.RunSafe(func() { s.svcCtx.Transfers.Run(ctx) })
	}
	s.background.RunSafe(func() { s.svcCtx.Registry.KeepDroppingPlaceholders(ctx) })
	s.background.RunSafe(func() {
		n, err := s.svcCtx.Registry.UpdateSearchKeys(ctx)
		if n > 0 {
			logx.Infof("music: %d search keys written anew", n)
		}
		if err != nil && ctx.Err() == nil {
			logx.Errorf("music: %v", err)
		}
	})
}

func (s *Server) RunLoop() {
}

// Destroy ends the work beside the requests and waits for it.
func (s *Server) Destroy() {
	s.stop()
	// The fetches let go of their tracks, so that the next process need not
	// wait for their leases to run out.
	s.svcCtx.Files.Stop()
	if s.svcCtx.Clips != nil {
		s.svcCtx.Clips.Stop()
	}
	if s.svcCtx.SignIns != nil {
		s.svcCtx.SignIns.Stop()
	}
	s.background.Wait()
	// Last: it closes the log.
	s.grpcSrv.Stop()
}
