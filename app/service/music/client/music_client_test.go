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

package musicclient

import (
	"context"
	"encoding/base64"
	"net"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	grpcmd "google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

// server keeps who asked for a playlist.
type server struct {
	mtproto.UnimplementedRPCPlumaMusicServer
	caller int64
}

func (s *server) PlumaMusicGetPlaylist(ctx context.Context, _ *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error) {
	s.caller = metadata.RpcMetadataFromIncoming(ctx).GetUserId()
	return mtproto.MakeTLPlumaMusicPlaylistFull(nil).To_PlumaMusic_PlaylistFull(), nil
}

type conn struct{ *grpc.ClientConn }

func (c conn) Conn() *grpc.ClientConn { return c.ClientConn }

// The service learns whose request a call is made for: bff asks for the
// playlist a user sends with the metadata of that user's request.
func TestCallerGoesWithTheCall(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, g := &server{}, grpc.NewServer()
	mtproto.RegisterRPCPlumaMusicServer(g, s)
	go func() { _ = g.Serve(l) }()
	defer g.Stop()
	cc, err := grpc.NewClient(l.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	buf, err := proto.Marshal(&metadata.RpcMetadata{UserId: 42})
	if err != nil {
		t.Fatal(err)
	}
	ctx := grpcmd.NewIncomingContext(t.Context(), grpcmd.Pairs("rpc_metadata", base64.StdEncoding.EncodeToString(buf)))
	if _, err := NewMusicClient(conn{cc}).PlumaMusicGetPlaylist(ctx, &mtproto.TLPlumaMusicGetPlaylist{Limit: 1}); err != nil || s.caller != 42 {
		t.Errorf("the service saw user %d, %v; want 42", s.caller, err)
	}
}
