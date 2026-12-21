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

package service

import (
	"context"
	"encoding/base64"
	"errors"
	"reflect"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/svc"
	musicclient "github.com/teamgram/teamgram-server/app/service/music/client"

	"google.golang.org/grpc/codes"
	grpcmd "google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var served = map[string]bool{
	"PlumaMusicGetSuggestions": true,
	"PlumaMusicGetTracks":      true,
	"PlumaMusicGetAlbum":       true,
	"PlumaMusicGetArtist":      true,
	"PlumaMusicGetLibrary":     true,
	"PlumaMusicGetLibraryIds":  true,
	"PlumaMusicSaveToLibrary":  true,
	"PlumaMusicCreatePlaylist": true,
	"PlumaMusicEditPlaylist":   true,
	"PlumaMusicDeletePlaylist": true,
	"PlumaMusicGetPlaylist":    true,
	"PlumaMusicGetHistory":     true,
	"PlumaMusicClearHistory":   true,
}

// TestNotServed: every method of RPCPlumaMusic the session routes to bff
// (session.yaml) and that is not served yet answers ERR_ENTERPRISE_IS_BLOCKED
// (400), which the clients do not send again.
func TestNotServed(t *testing.T) {
	s := New(&svc.ServiceContext{})
	v := reflect.ValueOf(s)
	iface := reflect.TypeOf((*mtproto.RPCPlumaMusicServer)(nil)).Elem()
	for i := range iface.NumMethod() {
		m := iface.Method(i)
		if served[m.Name] {
			continue
		}
		req := reflect.New(m.Type.In(1).Elem())
		out := v.MethodByName(m.Name).Call([]reflect.Value{reflect.ValueOf(context.Background()), req})
		err, _ := out[1].Interface().(error)
		if !errors.Is(err, mtproto.ErrEnterpriseIsBlocked) {
			t.Errorf("%s: %v, want ERR_ENTERPRISE_IS_BLOCKED", m.Name, err)
		}
	}
	if n := iface.NumMethod(); n != 22 {
		t.Errorf("%d methods in RPCPlumaMusic, want 22", n)
	}
}

// music is the music service as bff sees it.
type music struct {
	musicclient.MusicClient
	err  error
	md   *metadata.RpcMetadata
	gotQ string
}

func (m *music) PlumaMusicGetSuggestions(ctx context.Context, in *mtproto.TLPlumaMusicGetSuggestions) (*mtproto.Vector_String, error) {
	m.md, m.gotQ = metadata.RpcMetadataFromIncoming(ctx), in.Q
	if m.err != nil {
		return nil, m.err
	}
	return &mtproto.Vector_String{Datas: []string{"Кино"}}, nil
}

func (m *music) PlumaMusicGetTracks(context.Context, *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error) {
	return &mtproto.Vector_PlumaMusicTrack{}, m.err
}

func (m *music) PlumaMusicGetAlbum(context.Context, *mtproto.TLPlumaMusicGetAlbum) (*mtproto.PlumaMusic_AlbumFull, error) {
	if m.err != nil {
		return nil, m.err
	}
	return mtproto.MakeTLPlumaMusicAlbumFull(nil).To_PlumaMusic_AlbumFull(), nil
}

func (m *music) PlumaMusicGetArtist(context.Context, *mtproto.TLPlumaMusicGetArtist) (*mtproto.PlumaMusic_ArtistFull, error) {
	if m.err != nil {
		return nil, m.err
	}
	return mtproto.MakeTLPlumaMusicArtistFull(nil).To_PlumaMusic_ArtistFull(), nil
}

func callerCtx(t *testing.T, userID int64, bot bool) context.Context {
	t.Helper()
	buf, err := proto.Marshal(&metadata.RpcMetadata{UserId: userID, IsBot: bot, PermAuthKeyId: 7})
	if err != nil {
		t.Fatal(err)
	}
	return grpcmd.NewIncomingContext(context.Background(), grpcmd.Pairs("rpc_metadata", base64.StdEncoding.EncodeToString(buf)))
}

// TestServed: the catalog goes to the music service with the caller's
// metadata, bots are refused, and a music service that is down or does not
// answer is MUSIC_UNAVAILABLE (400), never a 500 the clients would repeat.
func TestServed(t *testing.T) {
	m := &music{}
	s := New(&svc.ServiceContext{Music: m})
	user := callerCtx(t, 42, false)

	r, err := s.PlumaMusicGetSuggestions(user, &mtproto.TLPlumaMusicGetSuggestions{Q: "кин"})
	if err != nil || len(r.Datas) != 1 || m.gotQ != "кин" || m.md.GetUserId() != 42 {
		t.Fatalf("suggestions: %v %v, the service saw %q of user %d", r, err, m.gotQ, m.md.GetUserId())
	}
	if _, err := s.PlumaMusicGetAlbum(callerCtx(t, 43, true), &mtproto.TLPlumaMusicGetAlbum{Id: 1}); !errors.Is(err, mtproto.ErrBotMethodInvalid) {
		t.Errorf("a bot: %v", err)
	}

	for _, c := range []struct {
		name string
		err  error
		want error
	}{
		{"not running", status.Error(codes.Unavailable, "connection refused"), mtproto.ErrMusicUnavailable},
		{"too slow", status.Error(codes.DeadlineExceeded, "deadline"), mtproto.ErrMusicUnavailable},
		{"an error of the protocol", mtproto.ErrMusicAlbumInvalid, mtproto.ErrMusicAlbumInvalid},
		{"the engine down", mtproto.ErrMusicUnavailable, mtproto.ErrMusicUnavailable},
		{"its database down", mtproto.ErrInternalServerError, mtproto.ErrInternalServerError},
		{"not an error of the protocol", status.Error(codes.Unknown, "panic"), mtproto.ErrMusicUnavailable},
		{"not a gRPC error", errors.New("broken"), mtproto.ErrMusicUnavailable},
	} {
		m.err = c.err
		_, err := s.PlumaMusicGetAlbum(user, &mtproto.TLPlumaMusicGetAlbum{Id: 1})
		if !mtproto.StatusErrEqual(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}
