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

//go:build integration

package core

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/testinfra"

	_ "github.com/go-sql-driver/mysql"
	grpcmd "google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

var testMySQL *testinfra.MySQL

func TestMain(m *testing.M) {
	ctx := context.Background()
	var err error
	if testMySQL, err = testinfra.StartMySQL(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "mysql:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = testMySQL.Terminate(ctx)
	os.Exit(code)
}

type noPhotos struct{}

func (noPhotos) UploadPhoto(context.Context, []byte) ([]byte, error) {
	return nil, errors.New("no photos here")
}

type fixture struct {
	t   *testing.T
	db  *sql.DB
	svc *svc.ServiceContext
}

func setup(t *testing.T) *fixture {
	t.Helper()
	if err := testMySQL.Reset(context.Background()); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", testMySQL.DSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := enginetest.New()
	t.Cleanup(e.Close)
	c := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef0123456789abcdef", Slots: 4, Queue: 16, Timeout: 5 * time.Second}
	e.User, e.Password = c.User, c.Password
	client, err := engine.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, db: db, svc: &svc.ServiceContext{Registry: registry.New(db, client, noPhotos{}), Library: musiclibrary.New(db), Photos: noPhotos{}}}
}

// as is the core of a request of user.
func (f *fixture) as(user int64) *MusicCore {
	f.t.Helper()
	buf, err := proto.Marshal(&metadata.RpcMetadata{UserId: user, PermAuthKeyId: user})
	if err != nil {
		f.t.Fatal(err)
	}
	ctx := grpcmd.NewIncomingContext(context.Background(), grpcmd.Pairs("rpc_metadata", base64.StdEncoding.EncodeToString(buf)))
	return New(ctx, f.svc)
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// play writes a play of a track by the listener of the tests of search.
func (f *fixture) play(id int64) {
	f.t.Helper()
	ok, err := f.svc.Library.RecordPlay(context.Background(), musiclibrary.Play{UserID: listener, TrackID: id, StartedAt: time.Now(), Played: time.Minute})
	if err != nil || !ok {
		f.t.Fatal(ok, err)
	}
}

func trackIDs(list []*mtproto.PlumaMusicTrack) []int64 {
	out := make([]int64, 0, len(list))
	for _, t := range list {
		out = append(out, t.GetId())
	}
	return out
}

func item(kind string, id int64) *mtproto.InputPlumaMusicItem {
	m := &mtproto.InputPlumaMusicItem{Id: id}
	switch kind {
	case "track":
		return mtproto.MakeTLInputPlumaMusicTrack(m).To_InputPlumaMusicItem()
	case "album":
		return mtproto.MakeTLInputPlumaMusicAlbum(m).To_InputPlumaMusicItem()
	}
	return mtproto.MakeTLInputPlumaMusicArtist(m).To_InputPlumaMusicItem()
}

// TestLibraryMethods walks the methods of the library as a client does: it
// saves, reads the pages, sends the hashes back and shares a playlist.
func TestLibraryMethods(t *testing.T) {
	f := setup(t)
	const alice, bob = 101, 102
	ids, err := f.svc.Registry.RegisterSongs(context.Background(), []engine.Song{
		{ID: "s1", Title: "Группа крови", Artist: "Кино", ArtistID: "ar1", Album: "Группа крови", AlbumID: "al1", Duration: 236},
		{ID: "s2", Title: "Кукушка", Artist: "Кино", ArtistID: "ar1", Album: "Чёрный альбом", AlbumID: "al2", Duration: 399},
		{ID: "s3", Title: "Искала", Artist: "Земфира", ArtistID: "ar2", Album: "Прости меня моя любовь", AlbumID: "al3", Duration: 214},
	})
	f.must(err)
	tracks, err := f.svc.Registry.Tracks(context.Background(), ids)
	f.must(err)
	me := f.as(alice)
	save := func(it *mtproto.InputPlumaMusicItem, unsave bool) error {
		_, err := me.PlumaMusicSaveToLibrary(&mtproto.TLPlumaMusicSaveToLibrary{Item: it, Unsave: unsave})
		return err
	}
	for _, id := range ids {
		f.must(save(item("track", id), false))
	}
	f.must(save(item("album", tracks[0].AlbumID), false))
	f.must(save(item("artist", tracks[0].ArtistID), false))
	for kind, want := range map[string]error{"track": mtproto.ErrMusicTrackInvalid, "album": mtproto.ErrMusicAlbumInvalid, "artist": mtproto.ErrMusicArtistInvalid} {
		if err := save(item(kind, 1<<60), false); !mtproto.StatusErrEqual(err, want) {
			t.Errorf("an unknown %s: %v", kind, err)
		}
	}

	all := allKinds
	library := func(c *MusicCore, filter *mtproto.PlumaMusicFilter, offset string, limit int32, hash int64) *mtproto.PlumaMusic_Items {
		t.Helper()
		r, err := c.PlumaMusicGetLibrary(&mtproto.TLPlumaMusicGetLibrary{Filter: filter, Offset: offset, Limit: limit, Hash: hash})
		f.must(err)
		return r
	}
	r := library(me, all, "", 0, 0)
	if r.GetCount() != 5 || len(r.GetTracks()) != 3 || len(r.GetAlbums()) != 1 || len(r.GetArtists()) != 1 || r.GetNextOffset() != nil || r.GetHash() == 0 {
		t.Fatalf("the library: %v", r)
	}
	if r.GetAlbums()[0].GetTitle() != "Группа крови" || r.GetArtists()[0].GetName() != "Кино" {
		t.Errorf("the album and the artist: %v %v", r.GetAlbums()[0], r.GetArtists()[0])
	}
	if got := library(me, all, "", 0, r.GetHash()); got.GetPredicateName() != mtproto.Predicate_plumaMusic_itemsNotModified {
		t.Errorf("the same library: %s", got.GetPredicateName())
	}
	page := library(me, onlyTracks, "", 2, 0)
	if !slices.Equal(trackIDs(page.GetTracks()), []int64{ids[2], ids[1]}) || page.GetNextOffset() == nil {
		t.Fatalf("the first page: %v", page)
	}
	page = library(me, onlyTracks, page.GetNextOffset().GetValue(), 2, 0)
	if !slices.Equal(trackIDs(page.GetTracks()), []int64{ids[0]}) || page.GetNextOffset() != nil {
		t.Fatalf("the last page: %v", page)
	}

	saved, err := me.PlumaMusicGetLibraryIds(&mtproto.TLPlumaMusicGetLibraryIds{})
	f.must(err)
	if !slices.Equal(saved.GetTracks(), []int64{ids[2], ids[1], ids[0]}) || len(saved.GetAlbums()) != 1 || len(saved.GetArtists()) != 1 {
		t.Fatalf("the ids: %v", saved)
	}
	same, err := me.PlumaMusicGetLibraryIds(&mtproto.TLPlumaMusicGetLibraryIds{Hash: saved.GetHash()})
	if err != nil || same.GetPredicateName() != mtproto.Predicate_plumaMusic_libraryIdsNotModified {
		t.Errorf("the same ids: %v %v", same, err)
	}
	f.must(save(item("track", ids[1]), true))
	if got := library(me, all, "", 0, r.GetHash()); got.GetPredicateName() != mtproto.Predicate_plumaMusic_items || got.GetCount() != 4 {
		t.Errorf("after an item left: %v", got)
	}

	// A playlist: made, opened by another user with its hash, edited.
	p, err := me.PlumaMusicCreatePlaylist(&mtproto.TLPlumaMusicCreatePlaylist{Title: "Дорога", About: wrapperspb.String("в машину"), Tracks: ids})
	f.must(err)
	if !p.GetCreator() || p.GetOwnerId() != alice || p.GetTracksCount() != 3 || p.GetDuration() != 849 || p.GetAbout().GetValue() != "в машину" {
		t.Fatalf("the playlist: %v", p)
	}
	in := mtproto.MakeTLInputPlumaMusicPlaylist(&mtproto.InputPlumaMusicPlaylist{Id: p.GetId(), AccessHash: p.GetAccessHash()}).To_InputPlumaMusicPlaylist()
	he := f.as(bob)
	full, err := he.PlumaMusicGetPlaylist(&mtproto.TLPlumaMusicGetPlaylist{Playlist: in, Limit: 2})
	f.must(err)
	if full.GetPlaylist().GetCreator() || full.GetCount() != 3 || !slices.Equal(trackIDs(full.GetTracks()), ids[:2]) {
		t.Fatalf("the shared playlist: %v", full)
	}
	again, err := he.PlumaMusicGetPlaylist(&mtproto.TLPlumaMusicGetPlaylist{Playlist: in, Limit: 2, Hash: full.GetHash()})
	if err != nil || again.GetPredicateName() != mtproto.Predicate_plumaMusic_playlistFullNotModified {
		t.Errorf("the same playlist: %v %v", again, err)
	}
	if _, err := he.PlumaMusicEditPlaylist(&mtproto.TLPlumaMusicEditPlaylist{Playlist: in, Title: wrapperspb.String("x")}); !mtproto.StatusErrEqual(err, mtproto.ErrMusicPlaylistInvalid) {
		t.Errorf("edited by another: %v", err)
	}
	if _, err := me.PlumaMusicEditPlaylist(&mtproto.TLPlumaMusicEditPlaylist{Playlist: in, Title: wrapperspb.String(" ")}); !mtproto.StatusErrEqual(err, mtproto.ErrTitleInvalid) {
		t.Errorf("an empty title: %v", err)
	}
	p, err = me.PlumaMusicEditPlaylist(&mtproto.TLPlumaMusicEditPlaylist{Playlist: in, Title: wrapperspb.String("Путь"), Order: []int64{ids[2]}})
	if err != nil || p.GetTitle() != "Путь" {
		t.Fatalf("edited: %v %v", p, err)
	}
	full, err = he.PlumaMusicGetPlaylist(&mtproto.TLPlumaMusicGetPlaylist{Playlist: in, Offset: 0, Limit: 2, Hash: full.GetHash()})
	if err != nil || !slices.Equal(trackIDs(full.GetTracks()), []int64{ids[2], ids[0]}) {
		t.Errorf("the edited playlist: %v %v", full, err)
	}
	_, err = he.PlumaMusicSaveToLibrary(&mtproto.TLPlumaMusicSaveToLibrary{Item: mtproto.MakeTLInputPlumaMusicItemPlaylist(&mtproto.InputPlumaMusicItem{Playlist: in}).To_InputPlumaMusicItem()})
	f.must(err)
	if got := library(he, all, "", 0, 0); len(got.GetPlaylists()) != 1 || got.GetPlaylists()[0].GetCreator() || got.GetPlaylists()[0].GetAccessHash() != p.GetAccessHash() {
		t.Errorf("bob's library: %v", got)
	}
	_, err = me.PlumaMusicDeletePlaylist(&mtproto.TLPlumaMusicDeletePlaylist{Playlist: in})
	f.must(err)
	if _, err := he.PlumaMusicGetPlaylist(&mtproto.TLPlumaMusicGetPlaylist{Playlist: in}); !mtproto.StatusErrEqual(err, mtproto.ErrMusicPlaylistInvalid) {
		t.Errorf("a deleted playlist: %v", err)
	}

	// The history.
	now := time.Now()
	for i, id := range ids {
		if ok, err := f.svc.Library.RecordPlay(context.Background(), musiclibrary.Play{UserID: alice, TrackID: id, StartedAt: now.Add(time.Duration(i-10) * time.Minute), Played: time.Minute}); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	h, err := me.PlumaMusicGetHistory(&mtproto.TLPlumaMusicGetHistory{Limit: 2})
	if err != nil || h.GetCount() != 3 || !slices.Equal(trackIDs(h.GetTracks()), []int64{ids[2], ids[1]}) {
		t.Fatalf("the history: %v %v", h, err)
	}
	h, err = me.PlumaMusicGetHistory(&mtproto.TLPlumaMusicGetHistory{Offset: h.GetNextOffset().GetValue(), Limit: 2})
	if err != nil || h.GetNextOffset() != nil || !slices.Equal(trackIDs(h.GetTracks()), []int64{ids[0]}) {
		t.Fatalf("its last page: %v %v", h, err)
	}
	_, err = me.PlumaMusicClearHistory(&mtproto.TLPlumaMusicClearHistory{})
	f.must(err)
	if h, err = me.PlumaMusicGetHistory(&mtproto.TLPlumaMusicGetHistory{}); err != nil || h.GetCount() != 0 || len(h.GetTracks()) != 0 {
		t.Errorf("a cleared history: %v %v", h, err)
	}

	if err := measureLibraries(context.Background(), f.svc.Library); err != nil {
		t.Errorf("the statistics: %v", err)
	}
}
