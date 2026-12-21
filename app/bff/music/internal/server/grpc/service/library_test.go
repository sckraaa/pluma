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
	"errors"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/svc"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	"github.com/teamgram/teamgram-server/app/messenger/sync/sync"
	user_client "github.com/teamgram/teamgram-server/app/service/biz/user/client"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	musicclient "github.com/teamgram/teamgram-server/app/service/music/client"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

const ownerID = int64(77)

// library is the music service of the library methods.
type library struct {
	musicclient.MusicClient
	err         error
	notModified bool
}

func (l *library) PlumaMusicSaveToLibrary(context.Context, *mtproto.TLPlumaMusicSaveToLibrary) (*mtproto.Bool, error) {
	return mtproto.BoolTrue, l.err
}

func (l *library) PlumaMusicClearHistory(context.Context, *mtproto.TLPlumaMusicClearHistory) (*mtproto.Bool, error) {
	return mtproto.BoolTrue, l.err
}

func (l *library) PlumaMusicCreatePlaylist(context.Context, *mtproto.TLPlumaMusicCreatePlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	return mtproto.MakeTLPlumaMusicPlaylist(nil).To_PlumaMusicPlaylist(), l.err
}

func (l *library) PlumaMusicEditPlaylist(context.Context, *mtproto.TLPlumaMusicEditPlaylist) (*mtproto.PlumaMusicPlaylist, error) {
	return mtproto.MakeTLPlumaMusicPlaylist(nil).To_PlumaMusicPlaylist(), l.err
}

func (l *library) PlumaMusicDeletePlaylist(context.Context, *mtproto.TLPlumaMusicDeletePlaylist) (*mtproto.Bool, error) {
	return mtproto.BoolTrue, l.err
}

func (l *library) PlumaMusicGetPlaylist(context.Context, *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error) {
	if l.notModified {
		return mtproto.MakeTLPlumaMusicPlaylistFullNotModified(nil).To_PlumaMusic_PlaylistFull(), l.err
	}
	return mtproto.MakeTLPlumaMusicPlaylistFull(&mtproto.PlumaMusic_PlaylistFull{
		Playlist: mtproto.MakeTLPlumaMusicPlaylist(&mtproto.PlumaMusicPlaylist{OwnerId: ownerID}).To_PlumaMusicPlaylist(),
	}).To_PlumaMusic_PlaylistFull(), l.err
}

type pushes struct {
	sync_client.SyncClient
	got []*sync.TLSyncUpdatesNotMe
	err error
}

func (p *pushes) SyncUpdatesNotMe(_ context.Context, in *sync.TLSyncUpdatesNotMe) (*mtproto.Void, error) {
	p.got = append(p.got, in)
	return &mtproto.Void{}, p.err
}

type users struct {
	user_client.UserClient
	err error
}

func (u users) UserGetMutableUsers(_ context.Context, in *userpb.TLUserGetMutableUsers) (*userpb.Vector_ImmutableUser, error) {
	if u.err != nil {
		return nil, u.err
	}
	out := &userpb.Vector_ImmutableUser{}
	for _, id := range in.Id {
		out.Datas = append(out.Datas, mtproto.MakeTLImmutableUser(&mtproto.ImmutableUser{
			User: mtproto.MakeTLUserData(&mtproto.UserData{Id: id, FirstName: "Owner"}).To_UserData(),
		}).To_ImmutableUser())
	}
	return out, nil
}

func newLibrary(t *testing.T) (*Service, *library, *pushes, *svc.ServiceContext, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	l, p := &library{}, &pushes{}
	sc := &svc.ServiceContext{Music: l, Sync: p, Users: users{}, Limits: limits.New(kv.NewStore(kv.KvConf{cache.NodeConf{
		RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType, DisableIdentity: true},
		Weight:    100,
	}}))}
	return New(sc), l, p, sc, mr
}

// Every change of the library reaches the caller's other sessions as
// updatePlumaMusicLibrary, without pts; one that failed or a push that
// does is told to nobody.
func TestLibraryChanged(t *testing.T) {
	s, l, p, _, _ := newLibrary(t)
	ctx := callerCtx(t, 42, false)
	for name, call := range map[string]func() error{
		"saveToLibrary": func() error {
			_, err := s.PlumaMusicSaveToLibrary(ctx, &mtproto.TLPlumaMusicSaveToLibrary{})
			return err
		},
		"createPlaylist": func() error {
			_, err := s.PlumaMusicCreatePlaylist(ctx, &mtproto.TLPlumaMusicCreatePlaylist{})
			return err
		},
		"editPlaylist": func() error {
			_, err := s.PlumaMusicEditPlaylist(ctx, &mtproto.TLPlumaMusicEditPlaylist{})
			return err
		},
		"deletePlaylist": func() error {
			_, err := s.PlumaMusicDeletePlaylist(ctx, &mtproto.TLPlumaMusicDeletePlaylist{})
			return err
		},
		"clearHistory": func() error {
			_, err := s.PlumaMusicClearHistory(ctx, &mtproto.TLPlumaMusicClearHistory{})
			return err
		},
	} {
		p.got, p.err, l.err = nil, errors.New("sync is down"), nil
		if err := call(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(p.got) != 1 {
			t.Errorf("%s: %d pushes", name, len(p.got))
			continue
		}
		in := p.got[0]
		if in.UserId != 42 || in.PermAuthKeyId != 7 || in.Updates.GetPredicateName() != mtproto.Predicate_updateShort ||
			in.Updates.GetUpdate().GetPredicateName() != mtproto.Predicate_updatePlumaMusicLibrary {
			t.Errorf("%s: pushed %v", name, in)
		}
		p.got, l.err = nil, mtproto.ErrMusicPlaylistInvalid
		if err := call(); !mtproto.StatusErrEqual(err, mtproto.ErrMusicPlaylistInvalid) || len(p.got) != 0 {
			t.Errorf("%s refused: %v, %d pushes", name, err, len(p.got))
		}
	}
}

// The edits of playlists are counted per user; the rest is not.
func TestPlaylistEditLimit(t *testing.T) {
	s, _, _, _, mr := newLibrary(t)
	ctx := callerCtx(t, 42, false)
	edit := func(ctx context.Context) error {
		_, err := s.PlumaMusicEditPlaylist(ctx, &mtproto.TLPlumaMusicEditPlaylist{})
		return err
	}
	for i := range 30 {
		if err := edit(ctx); err != nil {
			t.Fatalf("edit %d: %v", i+1, err)
		}
	}
	if err := edit(ctx); !mtproto.StatusErrEqual(err, mtproto.NewErrFloodWaitX(2)) {
		t.Errorf("edit 31: %v", err)
	}
	if err := edit(callerCtx(t, 43, false)); err != nil {
		t.Errorf("another user: %v", err)
	}
	if _, err := s.PlumaMusicSaveToLibrary(ctx, &mtproto.TLPlumaMusicSaveToLibrary{}); err != nil {
		t.Errorf("a track saved meanwhile: %v", err)
	}
	mr.FastForward(time.Minute)
	if err := edit(ctx); err != nil {
		t.Errorf("a minute later: %v", err)
	}
	mr.Close()
	if err := edit(ctx); err != nil {
		t.Errorf("without Redis: %v", err)
	}
}

// A playlist is answered with its owner.
func TestPlaylistOwner(t *testing.T) {
	s, l, _, sc, _ := newLibrary(t)
	ctx := callerCtx(t, 42, false)
	r, err := s.PlumaMusicGetPlaylist(ctx, &mtproto.TLPlumaMusicGetPlaylist{})
	if err != nil || len(r.GetUsers()) != 1 || r.GetUsers()[0].GetId() != ownerID {
		t.Fatalf("%v %v", r, err)
	}
	sc.Users = users{err: errors.New("biz is down")}
	if _, err := s.PlumaMusicGetPlaylist(ctx, &mtproto.TLPlumaMusicGetPlaylist{}); !mtproto.StatusErrEqual(err, mtproto.ErrInternalServerError) {
		t.Errorf("without the owner: %v", err)
	}
	l.notModified = true
	if r, err = s.PlumaMusicGetPlaylist(ctx, &mtproto.TLPlumaMusicGetPlaylist{}); err != nil || r.GetPredicateName() != mtproto.Predicate_plumaMusic_playlistFullNotModified {
		t.Errorf("not modified: %v %v", r, err)
	}
}
