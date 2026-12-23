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
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/svc"
	musicclient "github.com/teamgram/teamgram-server/app/service/music/client"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/grpc/codes"
	grpcmd "google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var served = map[string]bool{
	"PlumaMusicSearch":             true,
	"PlumaMusicGetHints":           true,
	"PlumaMusicGetPlayer":          true,
	"PlumaMusicSavePlayer":         true,
	"PlumaMusicSetPlaylistCover":   true,
	"PlumaMusicStartTransfer":      true,
	"PlumaMusicGetTransfers":       true,
	"PlumaMusicGetTransferMissing": true,
	"PlumaMusicDeleteTransfer":     true,
	"PlumaMusicGetSignIn":          true,
	"PlumaMusicFinishSignIn":       true,
	"PlumaMusicStartSignIn":        true,
	"PlumaMusicGetSignInServices":  true,
	"PlumaMusicGetSuggestions":     true,
	"PlumaMusicGetHome":            true,
	"PlumaMusicGetChart":           true,
	"PlumaMusicGetRadio":           true,
	"PlumaMusicGetLyrics":          true,
	"PlumaMusicGetTracks":          true,
	"PlumaMusicGetAlbum":           true,
	"PlumaMusicGetArtist":          true,
	"PlumaMusicGetTrackFile":       true,
	"PlumaMusicGetTrackClip":       true,
	"PlumaMusicGetLibrary":         true,
	"PlumaMusicGetLibraryIds":      true,
	"PlumaMusicSaveToLibrary":      true,
	"PlumaMusicCreatePlaylist":     true,
	"PlumaMusicEditPlaylist":       true,
	"PlumaMusicDeletePlaylist":     true,
	"PlumaMusicGetPlaylist":        true,
	"PlumaMusicGetHistory":         true,
	"PlumaMusicClearHistory":       true,
	"PlumaMusicReportPlayback":     true,
	"PlumaMusicGetListening":       true,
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
	if n := iface.NumMethod(); n != 34 {
		t.Errorf("%d methods in RPCPlumaMusic, want 34", n)
	}
}

// music is the music service as bff sees it.
type music struct {
	musicclient.MusicClient
	err  error
	md   *metadata.RpcMetadata
	gotQ string
	// files counts the calls of getTrackFile.
	files int
	// searches counts the calls of search.
	searches int
	// asked counts the calls of getRadio and getLyrics.
	asked int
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

func (m *music) PlumaMusicGetTrackFile(_ context.Context, in *mtproto.TLPlumaMusicGetTrackFile) (*mtproto.PlumaMusic_TrackFile, error) {
	m.files++
	if m.err != nil {
		return nil, m.err
	}
	return mtproto.MakeTLPlumaMusicTrackFile(&mtproto.PlumaMusic_TrackFile{
		Document: mtproto.MakeTLDocument(&mtproto.Document{Id: in.GetId() * 100, AccessHash: 5, FileReference: []byte{}}).To_Document(),
	}).To_PlumaMusic_TrackFile(), nil
}

func (m *music) PlumaMusicGetTrackClip(_ context.Context, in *mtproto.TLPlumaMusicGetTrackClip) (*mtproto.Document, error) {
	m.files++
	if m.err != nil {
		return nil, m.err
	}
	return mtproto.MakeTLDocument(&mtproto.Document{Id: in.GetId() * 100, AccessHash: 5, FileReference: []byte{}}).To_Document(), nil
}

func (m *music) PlumaMusicGetHome(ctx context.Context, _ *mtproto.TLPlumaMusicGetHome) (*mtproto.PlumaMusic_Home, error) {
	m.md = metadata.RpcMetadataFromIncoming(ctx)
	return mtproto.MakeTLPlumaMusicHome(nil).To_PlumaMusic_Home(), m.err
}

func (m *music) PlumaMusicGetChart(context.Context, *mtproto.TLPlumaMusicGetChart) (*mtproto.PlumaMusic_Items, error) {
	return mtproto.MakeTLPlumaMusicItems(nil).To_PlumaMusic_Items(), m.err
}

func (m *music) PlumaMusicGetRadio(context.Context, *mtproto.TLPlumaMusicGetRadio) (*mtproto.PlumaMusic_Items, error) {
	m.asked++
	return mtproto.MakeTLPlumaMusicItems(nil).To_PlumaMusic_Items(), m.err
}

func (m *music) PlumaMusicGetLyrics(context.Context, *mtproto.TLPlumaMusicGetLyrics) (*mtproto.PlumaMusic_Lyrics, error) {
	m.asked++
	return mtproto.MakeTLPlumaMusicLyrics(nil).To_PlumaMusic_Lyrics(), m.err
}

// TestHomeRadioLyrics: the home, the charts, the radio and the lyrics go to
// the music service for people alone; the last two, which may ask the
// engine, are bounded for each user.
func TestHomeRadioLyrics(t *testing.T) {
	mr := miniredis.RunT(t)
	m := &music{}
	s := New(&svc.ServiceContext{Music: m, Limits: limits.New(kv.NewStore(kv.KvConf{cache.NodeConf{RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType}, Weight: 100}}))})
	calls := map[string]func(context.Context) error{
		"getHome": func(ctx context.Context) error {
			_, err := s.PlumaMusicGetHome(ctx, &mtproto.TLPlumaMusicGetHome{})
			return err
		},
		"getChart": func(ctx context.Context) error {
			_, err := s.PlumaMusicGetChart(ctx, &mtproto.TLPlumaMusicGetChart{})
			return err
		},
		"getRadio": func(ctx context.Context) error {
			_, err := s.PlumaMusicGetRadio(ctx, &mtproto.TLPlumaMusicGetRadio{TrackId: 1})
			return err
		},
		"getLyrics": func(ctx context.Context) error {
			_, err := s.PlumaMusicGetLyrics(ctx, &mtproto.TLPlumaMusicGetLyrics{TrackId: 1})
			return err
		},
	}
	user := callerCtx(t, 42, false)
	for name, call := range calls {
		if err := call(user); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if err := call(callerCtx(t, 43, true)); !errors.Is(err, mtproto.ErrBotMethodInvalid) {
			t.Errorf("%s of a bot: %v", name, err)
		}
		m.err = status.Error(codes.Unavailable, "connection refused")
		if err := call(callerCtx(t, 44, false)); !errors.Is(err, mtproto.ErrMusicUnavailable) {
			t.Errorf("%s without the service: %v", name, err)
		}
		m.err = nil
	}
	if m.md.GetUserId() != 42 && m.md.GetUserId() != 44 {
		t.Errorf("the service saw the user %d", m.md.GetUserId())
	}
	for name, l := range map[string]limits.Limit{"getRadio": limits.Radio, "getLyrics": limits.Lyrics} {
		m.asked = 0
		other := callerCtx(t, 45, false)
		var err error
		// A slow machine may earn a token or two while the burst is spent.
		for range l.Burst + 5 {
			if err = calls[name](other); err != nil {
				break
			}
		}
		if err == nil || !strings.Contains(err.Error(), "FLOOD_WAIT_") || m.asked < l.Burst || m.asked > l.Burst+3 {
			t.Errorf("%s: %v after %d calls, want FLOOD_WAIT_X after %d", name, err, m.asked, l.Burst)
		}
	}
}

// TestGetTrackFile: the document of a track gets a file_reference of the
// user who asked; the errors of the service pass, a user who asks too often
// waits, and without the key nothing is handed out.
func TestGetTrackFile(t *testing.T) {
	mr := miniredis.RunT(t)
	key, err := musicfiles.NewKey(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	m := &music{}
	counters := limits.New(kv.NewStore(kv.KvConf{cache.NodeConf{RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType}, Weight: 100}}))
	s := New(&svc.ServiceContext{Music: m, FileKey: key, Limits: counters})
	user := callerCtx(t, 42, false)
	get := func(ctx context.Context) (*mtproto.PlumaMusic_TrackFile, error) {
		return s.PlumaMusicGetTrackFile(ctx, &mtproto.TLPlumaMusicGetTrackFile{Id: 3})
	}
	r, err := get(user)
	if err != nil {
		t.Fatal(err)
	}
	ref := r.GetDocument().GetFileReference()
	if err := key.Check(ref, 42, 300, time.Now()); err != nil {
		t.Errorf("the reference: %v", err)
	}
	if err := key.Check(ref, 43, 300, time.Now()); err == nil {
		t.Error("the reference is another user's too")
	}
	if _, err := get(callerCtx(t, 43, true)); !errors.Is(err, mtproto.ErrBotMethodInvalid) {
		t.Errorf("a bot: %v", err)
	}
	for _, want := range []error{mtproto.ErrMusicTrackPreparing, mtproto.ErrMusicTrackUnavailable, mtproto.ErrMusicTrackInvalid, mtproto.ErrMusicUnavailable} {
		m.err = want
		if _, err := get(user); !mtproto.StatusErrEqual(err, want) {
			t.Errorf("%v, want %v", err, want)
		}
	}
	m.err = nil

	for range limits.TrackFile.Burst {
		if _, err = get(user); err != nil {
			break
		}
	}
	if err == nil || !strings.Contains(err.Error(), "FLOOD_WAIT_") {
		t.Fatalf("after %d calls: %v, want FLOOD_WAIT_X", m.files, err)
	}
	if m.files != limits.TrackFile.Burst {
		t.Errorf("%d calls reached the service, want %d", m.files, limits.TrackFile.Burst)
	}
	if _, err := get(callerCtx(t, 44, false)); err != nil {
		t.Errorf("another user: %v", err)
	}
	mr.FastForward(time.Duration(limits.TrackFile.Burst) * limits.TrackFile.Every)
	if _, err := get(user); err != nil {
		t.Errorf("a minute later: %v", err)
	}
	mr.Close()
	if _, err := get(user); err != nil {
		t.Errorf("without the counters: %v", err)
	}

	s = New(&svc.ServiceContext{Music: m, Limits: counters})
	if _, err := get(user); !errors.Is(err, mtproto.ErrMusicUnavailable) {
		t.Errorf("without a key: %v", err)
	}
}

func (m *music) PlumaMusicSearch(_ context.Context, in *mtproto.TLPlumaMusicSearch) (*mtproto.PlumaMusic_Items, error) {
	m.searches++
	return mtproto.MakeTLPlumaMusicItems(&mtproto.PlumaMusic_Items{Count: in.GetLimit()}).To_PlumaMusic_Items(), m.err
}

// TestSearch: a search goes to the service as it is, a user who searches in
// a loop waits, bots are refused.
func TestSearch(t *testing.T) {
	mr := miniredis.RunT(t)
	m := &music{}
	s := New(&svc.ServiceContext{Music: m, Limits: limits.New(kv.NewStore(kv.KvConf{cache.NodeConf{RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType}, Weight: 100}}))})
	in := &mtproto.TLPlumaMusicSearch{Q: "кино", Limit: 7}
	r, err := s.PlumaMusicSearch(callerCtx(t, 42, false), in)
	if err != nil || r.GetCount() != 7 {
		t.Fatalf("%v, %v", r, err)
	}
	if _, err := s.PlumaMusicSearch(callerCtx(t, 43, true), in); !errors.Is(err, mtproto.ErrBotMethodInvalid) {
		t.Errorf("a bot: %v", err)
	}
	m.err = status.Error(codes.DeadlineExceeded, "deadline")
	if _, err := s.PlumaMusicSearch(callerCtx(t, 42, false), in); !errors.Is(err, mtproto.ErrMusicUnavailable) {
		t.Errorf("a silent service: %v", err)
	}
	m.err, err = nil, nil
	for i := 0; i < 100 && err == nil; i++ {
		_, err = s.PlumaMusicSearch(callerCtx(t, 42, false), in)
	}
	if err == nil || !strings.Contains(err.Error(), "FLOOD_WAIT_1") {
		t.Errorf("after %d searches: %v, want FLOOD_WAIT_1", m.searches, err)
	}
}

// TestGetTrackClip: the video of a track is handed out as its sound is: with
// a file_reference of the user who asked, within a limit of its own, and
// not at all without the key or the service.
func TestGetTrackClip(t *testing.T) {
	mr := miniredis.RunT(t)
	key, err := musicfiles.NewKey(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	m := &music{}
	counters := limits.New(kv.NewStore(kv.KvConf{cache.NodeConf{RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType}, Weight: 100}}))
	s := New(&svc.ServiceContext{Music: m, FileKey: key, Limits: counters})
	get := func(ctx context.Context) (*mtproto.Document, error) {
		return s.PlumaMusicGetTrackClip(ctx, &mtproto.TLPlumaMusicGetTrackClip{Id: 3})
	}
	user := callerCtx(t, 42, false)
	d, err := get(user)
	if err != nil {
		t.Fatal(err)
	}
	if err := key.Check(d.GetFileReference(), 42, 300, time.Now()); err != nil {
		t.Errorf("the reference: %v", err)
	}
	if err := key.Check(d.GetFileReference(), 43, 300, time.Now()); err == nil {
		t.Error("the reference is another user's too")
	}
	if _, err := get(callerCtx(t, 43, true)); !errors.Is(err, mtproto.ErrBotMethodInvalid) {
		t.Errorf("a bot: %v", err)
	}
	for _, want := range []error{mtproto.ErrMusicTrackPreparing, mtproto.ErrMusicTrackUnavailable, mtproto.ErrMusicTrackInvalid, mtproto.ErrMusicUnavailable} {
		m.err = want
		if _, err := get(user); !mtproto.StatusErrEqual(err, want) {
			t.Errorf("%v, want %v", err, want)
		}
	}
	m.err = nil
	for range limits.TrackClip.Burst {
		if _, err = get(user); err != nil {
			break
		}
	}
	if err == nil || !strings.Contains(err.Error(), "FLOOD_WAIT_") || m.files != limits.TrackClip.Burst {
		t.Errorf("after %d calls: %v, want FLOOD_WAIT_X after %d", m.files, err, limits.TrackClip.Burst)
	}
	if _, err := s.PlumaMusicGetTrackFile(user, &mtproto.TLPlumaMusicGetTrackFile{Id: 3}); err != nil {
		t.Errorf("the sound past the limit of the videos: %v", err)
	}
	s = New(&svc.ServiceContext{Music: m, Limits: counters})
	if _, err := get(callerCtx(t, 44, false)); !errors.Is(err, mtproto.ErrMusicUnavailable) {
		t.Errorf("without a key: %v", err)
	}
}
