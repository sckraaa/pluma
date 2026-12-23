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
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"

	"google.golang.org/protobuf/proto"
)

// drawn stores the pictures it is given under numbers.
type drawn struct {
	mu    sync.Mutex
	jpegs [][]byte
}

func (d *drawn) all() [][]byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.jpegs)
}

func (d *drawn) UploadPhoto(_ context.Context, jpeg []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.jpegs = append(d.jpegs, jpeg)
	return proto.Marshal(mtproto.MakeTLPhotoEmpty(&mtproto.Photo{Id: int64(len(d.jpegs))}).To_Photo())
}

// TestPlaylistCover: a playlist has a cover drawn of its tracks, another one
// with every track added, and the same while nothing changes.
func TestPlaylistCover(t *testing.T) {
	f := setup(t)
	photos := &drawn{}
	f.svc.Photos = photos
	const alice = 101
	var songs []engine.Song
	for i := range 3 {
		songs = append(songs, engine.Song{ID: fmt.Sprint("s", i), Title: fmt.Sprint("Песня ", i), Artist: "Кино", ArtistID: "ar1", Duration: 200})
	}
	ids, err := f.svc.Registry.RegisterSongs(context.Background(), songs)
	f.must(err)
	p, err := f.as(alice).PlumaMusicCreatePlaylist(&mtproto.TLPlumaMusicCreatePlaylist{Title: "Утро"})
	f.must(err)
	if p.GetCover() != nil || len(photos.all()) != 0 {
		t.Errorf("an empty playlist has a cover: %v", p.GetCover())
	}
	in := mtproto.MakeTLInputPlumaMusicPlaylist(&mtproto.InputPlumaMusicPlaylist{Id: p.GetId(), AccessHash: p.GetAccessHash()}).To_InputPlumaMusicPlaylist()
	// A slow machine draws longer than an answer waits: the cover is in a
	// later one then.
	late := func(p *mtproto.PlumaMusicPlaylist, want int64) *mtproto.PlumaMusicPlaylist {
		t.Helper()
		for deadline := time.Now().Add(30 * time.Second); p.GetCover().GetId() != want && time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
			full, err := f.as(alice).PlumaMusicGetPlaylist(&mtproto.TLPlumaMusicGetPlaylist{Playlist: in, Limit: 10})
			f.must(err)
			p = full.GetPlaylist()
		}
		return p
	}
	for i, id := range ids {
		p, err = f.as(alice).PlumaMusicEditPlaylist(&mtproto.TLPlumaMusicEditPlaylist{Playlist: in, Add: []int64{id}})
		f.must(err)
		p = late(p, int64(i+1))
		if p.GetCover().GetId() != int64(i+1) || p.GetOwnCover() {
			t.Fatalf("%d tracks: cover %v", i+1, p.GetCover())
		}
		if i > 0 && bytes.Equal(photos.all()[i], photos.all()[i-1]) {
			t.Errorf("track %d did not change the cover", i+1)
		}
	}
	full, err := f.as(alice).PlumaMusicGetPlaylist(&mtproto.TLPlumaMusicGetPlaylist{Playlist: in, Limit: 10})
	f.must(err)
	if full.GetPlaylist().GetCover().GetId() != 3 || len(photos.all()) != 3 {
		t.Errorf("nothing changed: cover %v, %d drawn", full.GetPlaylist().GetCover(), len(photos.all()))
	}

	// The owner's own stays when tracks are added, and goes with a word.
	own, err := proto.Marshal(mtproto.MakeTLPhotoEmpty(&mtproto.Photo{Id: 77}).To_Photo())
	f.must(err)
	f.must(f.svc.Library.SetPlaylistCover(context.Background(), alice, p.GetId(), p.GetAccessHash(), own))
	p, err = f.as(alice).PlumaMusicEditPlaylist(&mtproto.TLPlumaMusicEditPlaylist{Playlist: in, Remove: ids[:1]})
	f.must(err)
	if p.GetCover().GetId() != 77 || !p.GetOwnCover() {
		t.Errorf("the owner's cover: %v", p)
	}
	if _, err := f.as(alice + 1).PlumaMusicSetPlaylistCover(&mtproto.TLPlumaMusicSetPlaylistCover{Playlist: in}); err == nil {
		t.Error("another user changed the cover")
	}
	p, err = f.as(alice).PlumaMusicSetPlaylistCover(&mtproto.TLPlumaMusicSetPlaylistCover{Playlist: in})
	f.must(err)
	p = late(p, 4)
	if p.GetCover().GetId() != 4 || p.GetOwnCover() {
		t.Errorf("the drawn one back: %v", p)
	}
}

// TestPlayer: where somebody stopped is answered on all their devices, and is
// nobody else's.
func TestPlayer(t *testing.T) {
	f := setup(t)
	const alice = 101
	ids, err := f.svc.Registry.RegisterSongs(context.Background(), []engine.Song{
		{ID: "s1", Title: "Один", Artist: "Кино", Duration: 200}, {ID: "s2", Title: "Два", Artist: "Кино", Duration: 210},
	})
	f.must(err)
	none, err := f.as(alice).PlumaMusicGetPlayer(&mtproto.TLPlumaMusicGetPlayer{})
	f.must(err)
	if len(none.GetQueue()) != 0 || none.GetDate() != 0 {
		t.Errorf("before anything was played: %v", none)
	}
	for _, at := range []int32{10, 93} {
		_, err = f.as(alice).PlumaMusicSavePlayer(&mtproto.TLPlumaMusicSavePlayer{Queue: ids, Index: 1, Position: at})
		f.must(err)
	}
	p, err := f.as(alice).PlumaMusicGetPlayer(&mtproto.TLPlumaMusicGetPlayer{})
	f.must(err)
	if !slices.Equal(trackIDs(p.GetQueue()), ids) || p.GetIndex() != 1 || p.GetPosition() != 93 || p.GetDate() == 0 {
		t.Errorf("%v", p)
	}
	if p, err := f.as(alice + 1).PlumaMusicGetPlayer(&mtproto.TLPlumaMusicGetPlayer{}); err != nil || len(p.GetQueue()) != 0 {
		t.Errorf("of another user: %v %v", p, err)
	}
	hints, err := f.as(alice).PlumaMusicGetHints(&mtproto.TLPlumaMusicGetHints{Q: "оди"})
	f.must(err)
	if got := trackIDs(hints.GetTracks()); !slices.Equal(got, ids[:1]) {
		t.Errorf("hints of what is typed: %v", hints)
	}
}
