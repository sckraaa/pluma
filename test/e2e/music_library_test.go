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

//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// The library, the playlists and the history of the Music section (task
// 137): what one device changes the other reads, told by
// updatePlumaMusicLibrary; an answer that did not change is notModified; a
// playlist opens for another user by its access hash and is changed by its
// owner only. A session of the account without the capability pluma_music
// gets no such update. The tracks are put into the registry directly: the
// stand has no engine.
func TestMusicLibrary(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	phones := testPhones(t, 2)
	music := func(phone, name string) *user {
		t.Helper()
		cfg := config(t, "e2e Music")
		cfg.Params = musicParams()
		return loginWith(ctx, t, phone, name, cfg)
	}
	phone, laptop := music(phones[0], "Alice"), music(phones[0], "Alice")
	old := login(ctx, t, phones[0], "Alice")
	bob := music(phones[1], "Bob")
	getState(ctx, t, laptop)
	getState(ctx, t, old)

	first := time.Now().UnixNano() / 1000
	ids := []int64{first, first + 1, first + 2}
	rows := make([]string, len(ids))
	for i, id := range ids {
		rows[i] = fmt.Sprintf("(%d, 'Song %d', 'Band', 180, 'e2e', UNHEX(SHA2('%d', 256)), 'e2e', 1, 1)", id, i+1, id)
	}
	storiesSQL(t, "INSERT INTO music_tracks (id, title, performer, duration, identity_key, key_hash, search_key, created_at, updated_at) VALUES "+strings.Join(rows, ", "))

	invoke := func(u *user, in mtproto.TLObject) mtproto.TLObject {
		t.Helper()
		o, err := u.c.Invoke(ctx, in)
		if err != nil {
			t.Fatalf("%T: %v", in, err)
		}
		return o
	}
	told := func(what string) {
		t.Helper()
		wctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		t.Log(what)
		waitUpdate(wctx, t, laptop, mtproto.Predicate_updatePlumaMusicLibrary, func(*mtproto.Update) bool { return true })
	}
	trackIDs := func(list []*mtproto.PlumaMusicTrack) []int64 {
		out := make([]int64, 0, len(list))
		for _, x := range list {
			out = append(out, x.GetId())
		}
		return out
	}
	savePlaylist := func(u *user, p *mtproto.InputPlumaMusicPlaylist) {
		t.Helper()
		invoke(u, &mtproto.TLPlumaMusicSaveToLibrary{
			Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_saveToLibrary),
			Item:        mtproto.MakeTLInputPlumaMusicItemPlaylist(&mtproto.InputPlumaMusicItem{Playlist: p}).To_InputPlumaMusicItem(),
		})
	}

	for _, id := range ids {
		invoke(phone, &mtproto.TLPlumaMusicSaveToLibrary{
			Constructor: phone.c.Constructor(mtproto.Predicate_plumaMusic_saveToLibrary),
			Item:        mtproto.MakeTLInputPlumaMusicTrack(&mtproto.InputPlumaMusicItem{Id: id}).To_InputPlumaMusicItem(),
		})
		told("a track saved")
	}
	_, err := phone.c.Invoke(ctx, &mtproto.TLPlumaMusicSaveToLibrary{
		Constructor: phone.c.Constructor(mtproto.Predicate_plumaMusic_saveToLibrary),
		Item:        mtproto.MakeTLInputPlumaMusicTrack(&mtproto.InputPlumaMusicItem{Id: 1 << 60}).To_InputPlumaMusicItem(),
	})
	if !mtclient.IsRPCError(err, "MUSIC_TRACK_INVALID") {
		t.Errorf("an unknown track: %v", err)
	}

	library := func(u *user, offset string, limit int32, hash int64) *mtproto.PlumaMusic_Items {
		t.Helper()
		return invoke(u, &mtproto.TLPlumaMusicGetLibrary{
			Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_getLibrary),
			Filter:      mtproto.MakeTLPlumaMusicFilterAll(nil).To_PlumaMusicFilter(),
			Offset:      offset,
			Limit:       limit,
			Hash:        hash,
		}).(interface {
			To_PlumaMusic_Items() *mtproto.PlumaMusic_Items
		}).To_PlumaMusic_Items()
	}
	page := library(laptop, "", 2, 0)
	if page.GetCount() != 3 || !slices.Equal(trackIDs(page.GetTracks()), []int64{ids[2], ids[1]}) || page.GetNextOffset() == nil {
		t.Fatalf("the first page: %v", page)
	}
	if last := library(laptop, page.GetNextOffset().GetValue(), 2, 0); !slices.Equal(trackIDs(last.GetTracks()), ids[:1]) || last.GetNextOffset() != nil {
		t.Errorf("the last page: %v", last)
	}
	if same := library(laptop, "", 2, page.GetHash()); same.GetPredicateName() != mtproto.Predicate_plumaMusic_itemsNotModified {
		t.Errorf("the same page: %s", same.GetPredicateName())
	}
	idsOf := func(hash int64) *mtproto.PlumaMusic_LibraryIds {
		t.Helper()
		return invoke(laptop, &mtproto.TLPlumaMusicGetLibraryIds{
			Constructor: laptop.c.Constructor(mtproto.Predicate_plumaMusic_getLibraryIds),
			Hash:        hash,
		}).(interface {
			To_PlumaMusic_LibraryIds() *mtproto.PlumaMusic_LibraryIds
		}).To_PlumaMusic_LibraryIds()
	}
	saved := idsOf(0)
	if !slices.Equal(saved.GetTracks(), []int64{ids[2], ids[1], ids[0]}) {
		t.Errorf("the ids: %v", saved)
	}
	if same := idsOf(saved.GetHash()); same.GetPredicateName() != mtproto.Predicate_plumaMusic_libraryIdsNotModified {
		t.Errorf("the same ids: %s", same.GetPredicateName())
	}

	// A playlist, shared with Bob by its access hash.
	playlist := invoke(phone, &mtproto.TLPlumaMusicCreatePlaylist{
		Constructor: phone.c.Constructor(mtproto.Predicate_plumaMusic_createPlaylist),
		Title:       "Road",
		Tracks:      ids[:2],
	}).(interface {
		To_PlumaMusicPlaylist() *mtproto.PlumaMusicPlaylist
	}).To_PlumaMusicPlaylist()
	told("a playlist made")
	in := mtproto.MakeTLInputPlumaMusicPlaylist(&mtproto.InputPlumaMusicPlaylist{Id: playlist.GetId(), AccessHash: playlist.GetAccessHash()}).To_InputPlumaMusicPlaylist()
	open := func(p *mtproto.InputPlumaMusicPlaylist, hash int64) (*mtproto.PlumaMusic_PlaylistFull, error) {
		o, err := bob.c.Invoke(ctx, &mtproto.TLPlumaMusicGetPlaylist{
			Constructor: bob.c.Constructor(mtproto.Predicate_plumaMusic_getPlaylist),
			Playlist:    p,
			Limit:       100,
			Hash:        hash,
		})
		if err != nil {
			return nil, err
		}
		return o.(interface {
			To_PlumaMusic_PlaylistFull() *mtproto.PlumaMusic_PlaylistFull
		}).To_PlumaMusic_PlaylistFull(), nil
	}
	full, err := open(in, 0)
	if err != nil {
		t.Fatalf("the shared playlist: %v", err)
	}
	if full.GetPlaylist().GetCreator() || !slices.Equal(trackIDs(full.GetTracks()), ids[:2]) ||
		len(full.GetUsers()) != 1 || full.GetUsers()[0].GetId() != phone.self.GetId() {
		t.Errorf("the shared playlist: %v", full)
	}
	if same, err := open(in, full.GetHash()); err != nil || same.GetPredicateName() != mtproto.Predicate_plumaMusic_playlistFullNotModified {
		t.Errorf("the same playlist: %v %v", same, err)
	}
	wrong := mtproto.MakeTLInputPlumaMusicPlaylist(&mtproto.InputPlumaMusicPlaylist{Id: playlist.GetId(), AccessHash: playlist.GetAccessHash() ^ 1}).To_InputPlumaMusicPlaylist()
	if _, err := open(wrong, 0); !mtclient.IsRPCError(err, "MUSIC_PLAYLIST_INVALID") {
		t.Errorf("a wrong access hash: %v", err)
	}
	savePlaylist(bob, in)
	edit := func(u *user) error {
		_, err := u.c.Invoke(ctx, &mtproto.TLPlumaMusicEditPlaylist{
			Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_editPlaylist),
			Playlist:    in,
			Title:       mtproto.MakeFlagsString("Way"),
			Add:         ids[2:],
			Remove:      ids[:1],
			Order:       ids[2:],
		})
		return err
	}
	if err := edit(bob); !mtclient.IsRPCError(err, "MUSIC_PLAYLIST_INVALID") {
		t.Errorf("edited by another: %v", err)
	}
	if err := edit(phone); err != nil {
		t.Fatalf("plumaMusic.editPlaylist: %v", err)
	}
	told("a playlist edited")
	if full, err = open(in, full.GetHash()); err != nil || full.GetPlaylist().GetTitle() != "Way" || !slices.Equal(trackIDs(full.GetTracks()), []int64{ids[2], ids[1]}) {
		t.Errorf("the edited playlist: %v %v", full, err)
	}
	if got := library(bob, "", 10, 0); len(got.GetPlaylists()) != 1 || got.GetPlaylists()[0].GetTitle() != "Way" {
		t.Errorf("Bob's library: %v", got)
	}
	invoke(phone, &mtproto.TLPlumaMusicDeletePlaylist{Constructor: phone.c.Constructor(mtproto.Predicate_plumaMusic_deletePlaylist), Playlist: in})
	told("a playlist deleted")
	if got := library(bob, "", 10, 0); got.GetCount() != 0 {
		t.Errorf("Bob's library after the deletion: %v", got)
	}

	// The history.
	storiesSQL(t, fmt.Sprintf("INSERT INTO music_plays (user_id, track_id, started_at, played_ms) VALUES (%d, %d, 1000, 60000), (%d, %d, 2000, 60000)",
		phone.self.GetId(), ids[0], phone.self.GetId(), ids[1]))
	history := func() *mtproto.PlumaMusic_Items {
		t.Helper()
		return invoke(laptop, &mtproto.TLPlumaMusicGetHistory{
			Constructor: laptop.c.Constructor(mtproto.Predicate_plumaMusic_getHistory),
			Limit:       10,
		}).(interface {
			To_PlumaMusic_Items() *mtproto.PlumaMusic_Items
		}).To_PlumaMusic_Items()
	}
	if got := trackIDs(history().GetTracks()); !slices.Equal(got, []int64{ids[1], ids[0]}) {
		t.Errorf("the history: %v", got)
	}
	invoke(phone, &mtproto.TLPlumaMusicClearHistory{Constructor: phone.c.Constructor(mtproto.Predicate_plumaMusic_clearHistory)})
	told("the history cleared")
	if got := history(); got.GetCount() != 0 {
		t.Errorf("the cleared history: %v", got)
	}

	if out := admin(t, "music", "library-stats"); !strings.Contains(out, fmt.Sprint(phone.self.GetId())) {
		t.Errorf("pluma-admin music library-stats:\n%s", out)
	}

	// A message sent after all that has reached the session without the
	// capability, and none of the updates before it did.
	sendMessageID(ctx, t, phone, &mtproto.InputPeer{Constructor: phone.c.Constructor(mtproto.Predicate_inputPeerSelf)}, "after the music", first)
	waitUpdate(ctx, t, old, mtproto.Predicate_updateNewMessage, func(u *mtproto.Update) bool {
		return u.GetMessage_MESSAGE().GetMessage() == "after the music"
	})
	now, stop := context.WithCancel(ctx)
	stop()
	if us, err := old.c.WaitUpdate(now, func(us *mtproto.Updates) bool {
		return strings.Contains(us.String(), mtproto.Predicate_updatePlumaMusicLibrary)
	}); err == nil {
		t.Errorf("the session without the capability got %v", us)
	}
}
