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

// Command roundbot is the bot that turns a video into a round video message
// (docs/ops/round-video-bot.md): a video of any shape and length sent to it
// comes back as one, to be forwarded. It is a client of the server like any
// other, over MTProto, and converts with ffmpeg, one video at a time.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/teamgram/marmota/pkg/net/rpcx"
	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"
	authsession_client "github.com/teamgram/teamgram-server/app/service/authsession/client"

	"github.com/zeromicro/go-zero/core/discov"
	"github.com/zeromicro/go-zero/zrpc"
)

type config struct {
	addr      string // host:port of the MTProto port of the server
	keyFile   string // the server's public key, PEM
	tokenFile string // the bot's token
	dataDir   string // the state of the updates and the files being converted
	etcd      string // host:port of etcd, where authsession is found; empty: every text is in English
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	var cfg config
	flag.StringVar(&cfg.addr, "addr", os.Getenv("ROUNDBOT_ADDR"), "host:port of the server")
	flag.StringVar(&cfg.keyFile, "key", os.Getenv("ROUNDBOT_KEY_FILE"), "file with the server's public key")
	flag.StringVar(&cfg.tokenFile, "token", os.Getenv("ROUNDBOT_TOKEN_FILE"), "file with the bot's token")
	flag.StringVar(&cfg.dataDir, "data", os.Getenv("ROUNDBOT_DATA"), "directory of the state and the files")
	flag.StringVar(&cfg.etcd, "etcd", os.Getenv("ROUNDBOT_ETCD"), "host:port of etcd, to know the languages of the users")
	flag.Parse()
	for _, v := range []string{cfg.addr, cfg.keyFile, cfg.tokenFile, cfg.dataDir} {
		if strings.TrimSpace(v) == "" {
			log.Fatal("roundbot: -addr, -key, -token and -data are needed")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	b, err := newBot(cfg, languages(cfg.etcd))
	if err != nil {
		log.Fatalf("roundbot: %v", err)
	}
	if err := b.run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("roundbot: %v", err)
	}
}

// languages is the language of a user's session that connected last, as the
// server's own messages have it; a bot is not told it over MTProto.
func languages(etcd string) func(context.Context, int64) string {
	if etcd == "" {
		return func(context.Context, int64) string { return "" }
	}
	client := authsession_client.NewAuthsessionClient(rpcx.GetCachedRpcClient(zrpc.RpcClientConf{
		Etcd: discov.EtcdConf{Hosts: []string{etcd}, Key: "service.authsession"}, NonBlock: true, Timeout: 5000,
	}))
	return func(ctx context.Context, userId int64) string {
		lang, err := client.AuthsessionGetRecentLangCode(ctx, &authsession.TLAuthsessionGetRecentLangCode{UserId: userId})
		if err != nil {
			log.Printf("roundbot: the language of a user: %v", err)
			return ""
		}
		return lang.GetV()
	}
}
