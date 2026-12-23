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
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	dfsclient "github.com/teamgram/teamgram-server/app/service/dfs/client"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/search"
	"github.com/teamgram/teamgram-server/app/service/music/internal/transfer"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// outer is another service with one list.
type outer struct{}

func (outer) List(_ context.Context, link string) (*clips.List, error) {
	if link != "https://open.spotify.com/playlist/1" {
		return nil, clips.ErrGone
	}
	l := &clips.List{Title: "Road", Total: 150}
	for _, n := range []string{"Two", "Nowhere", "One", "Two"} {
		l.Tracks = append(l.Tracks, struct {
			Title   string `json:"title"`
			Artist  string `json:"artist"`
			Seconds int32  `json:"seconds"`
		}{n, "Band", 100})
	}
	return l, nil
}

// shelf is a catalog of the tracks One, Two and Three of a band; away makes it
// not answer.
type shelf struct{ away atomic.Bool }

var shelfTitles = []string{"One", "Two", "Three"}

func (s *shelf) Whole(_ context.Context, q string) (*search.Answer, error) {
	if s.away.Load() {
		return nil, search.ErrUnavailable
	}
	a := &search.Answer{}
	for i, t := range shelfTitles {
		if strings.Contains(q, t) {
			a.Tracks = append(a.Tracks, search.Row{ID: int64(i + 1)})
		}
	}
	return a, nil
}

func (s *shelf) Tracks(_ context.Context, ids []int64) ([]*registry.Track, error) {
	var out []*registry.Track
	for _, id := range ids {
		out = append(out, &registry.Track{ID: id, Title: shelfTitles[id-1], Performer: "Band", Duration: 100})
	}
	return out, nil
}

// uploaded gives data as the one file that was uploaded.
type uploaded struct {
	dfsclient.DfsClient
	data []byte
}

func (u uploaded) DfsReadUploadedFile(_ context.Context, in *dfs.TLDfsReadUploadedFile) (*mtproto.Upload_File, error) {
	if in.GetFile().GetId_INT64() != 7 {
		return nil, mtproto.ErrFilePartsInvalid
	}
	from := min(int(in.GetOffset()), len(u.data))
	return &mtproto.Upload_File{Bytes: u.data[from:min(len(u.data), from+int(in.GetLimit()))]}, nil
}

func TestTransfer(t *testing.T) {
	f := setup(t)
	for i, title := range shelfTitles {
		_, err := f.db.Exec("INSERT INTO music_tracks (id, title, performer, duration, album_id, identity_key, key_hash, search_key, created_at, updated_at) VALUES (?, ?, 'Band', 100, 0, 'k', UNHEX(SHA2(?, 256)), 's', 1, 1)", i+1, title, title)
		f.must(err)
	}
	catalog := &shelf{}
	f.svc.Lists = outer{}
	f.svc.Dfs = uploaded{data: []byte("Track name,Artist name,Album,Playlist name,Type,ISRC\nThree,Band,,,Favorite,\nOne,Band,,,Favorite,\n")}
	f.svc.Transfers = transfer.New(f.svc.Library, catalog, catalog)
	const me, other = int64(101), int64(102)

	start := func(link string, file *mtproto.InputFile) (*mtproto.Vector_PlumaMusicTransfer, error) {
		in := &mtproto.TLPlumaMusicStartTransfer{File: file}
		if link != "" {
			in.Link = wrapperspb.String(link)
		}
		return f.as(me).PlumaMusicStartTransfer(in)
	}
	if _, err := start("https://open.spotify.com/playlist/none", nil); !errors.Is(err, mtproto.ErrMusicLinkInvalid) {
		t.Fatal("a link to nothing:", err)
	}
	if _, err := start("", &mtproto.InputFile{Id_INT64: 8, Parts: 1, Name: "a.csv"}); !errors.Is(err, mtproto.ErrMusicFileInvalid) {
		t.Fatal("a file that is not there:", err)
	}
	r, err := start("https://open.spotify.com/playlist/1", nil)
	f.must(err)
	if len(r.Datas) != 1 || r.Datas[0].GetTitle() != "Road" || r.Datas[0].GetListed() != 150 || r.Datas[0].GetTotal() != 4 || r.Datas[0].GetDone() || r.Datas[0].GetPlaylist() == nil {
		t.Fatal("the new transfer:", r)
	}
	road := r.Datas[0]
	r, err = start("", &mtproto.InputFile{Id_INT64: 7, Parts: 1, Name: "My music.csv"})
	f.must(err)
	if len(r.Datas) != 2 || !r.Datas[0].GetFavorites() || r.Datas[0].GetPlaylist() != nil {
		t.Fatal("the liked ones of a file:", r)
	}

	// The worker moves both, and the names it finds stay in their order.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.svc.Transfers.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	var list []*mtproto.PlumaMusicTransfer
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		r, err := f.as(me).PlumaMusicGetTransfers(&mtproto.TLPlumaMusicGetTransfers{})
		f.must(err)
		if list = r.Datas; list[0].GetDone() && list[1].GetDone() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the lists do not end:", list)
		}
	}
	if m := list[1]; m.GetMoved() != 3 || m.GetMissing() != 1 || m.GetPlaylist().GetTracksCount() != 2 {
		t.Error("the moved list:", m)
	}
	ids, err := f.svc.Library.PlaylistTracks(ctx, road.GetPlaylist().GetId(), 0, 10)
	f.must(err)
	if !slices.Equal(ids, []int64{2, 1}) {
		t.Error("the playlist has", ids)
	}
	liked, _, _, err := f.svc.Library.IDs(ctx, me)
	f.must(err)
	if !slices.Equal(liked, []int64{3, 1}) {
		t.Error("the liked tracks, the last first:", liked)
	}
	missing, err := f.as(me).PlumaMusicGetTransferMissing(&mtproto.TLPlumaMusicGetTransferMissing{Id: road.GetId()})
	f.must(err)
	if !slices.Equal(missing.Datas, []string{"Band — Nowhere"}) {
		t.Error("missing:", missing.Datas)
	}

	// Another user has none of it.
	if _, err := f.as(other).PlumaMusicGetTransferMissing(&mtproto.TLPlumaMusicGetTransferMissing{Id: road.GetId()}); err == nil {
		t.Error("another user reads it")
	}
	if _, err := f.as(other).PlumaMusicDeleteTransfer(&mtproto.TLPlumaMusicDeleteTransfer{Id: road.GetId()}); err == nil {
		t.Error("another user deletes it")
	}
	_, err = f.as(me).PlumaMusicDeleteTransfer(&mtproto.TLPlumaMusicDeleteTransfer{Id: road.GetId()})
	f.must(err)

	// A catalog that is away loses nothing: the list waits.
	catalog.away.Store(true)
	_, err = start("https://open.spotify.com/playlist/1", nil)
	f.must(err)
	time.Sleep(300 * time.Millisecond)
	r, err = f.as(me).PlumaMusicGetTransfers(&mtproto.TLPlumaMusicGetTransfers{})
	f.must(err)
	if m := r.Datas[0]; m.GetDone() || m.GetMissing() != 0 || m.GetMoved() != 0 {
		t.Error("a catalog that is away:", m)
	}
}
