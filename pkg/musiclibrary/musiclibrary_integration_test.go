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

package musiclibrary

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/pkg/testinfra"

	_ "github.com/go-sql-driver/mysql"
)

const migration = "migrate-20261222-music-137.sql"

var testMySQL *testinfra.MySQL

// TestMain starts one MySQL for the package; each test resets it.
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

const (
	alice = int64(101)
	bob   = int64(102)
)

type fixture struct {
	*Store
	t  *testing.T
	at time.Time
}

// setup is a registry of 12 tracks of 100 s each, the albums 1 (tracks 1-3,
// with a cover) and 2 (never read from the engine) and the artist 1.
func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	if err := testMySQL.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", testMySQL.DSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	f := &fixture{Store: New(db), t: t, at: time.UnixMilli(1_800_000_000_000)}
	f.now = func() time.Time { return f.at }
	for i := 1; i <= 12; i++ {
		album := 0
		if i <= 3 {
			album = 1
		}
		f.exec("INSERT INTO music_tracks (id, title, performer, duration, album_id, identity_key, key_hash, search_key, created_at, updated_at) VALUES (?, 't', 'p', 100, ?, 'k', UNHEX(SHA2(?, 256)), 's', 1, 1)", i, album, i)
	}
	for i, loaded := range []int{1, 0} {
		f.exec("INSERT INTO music_albums (id, title, performer, key_hash, search_key, cover_state, loaded_at, created_at, updated_at) VALUES (?, 'a', 'p', UNHEX(SHA2(?, 256)), 's', ?, ?, 1, 1)", i+1, i, loaded, loaded)
	}
	f.exec("INSERT INTO music_album_tracks (album_id, position, track_id) VALUES (1, 0, 1), (1, 1, 2), (1, 2, 3)")
	f.exec("INSERT INTO music_artists (id, name, key_hash, search_key, created_at, updated_at) VALUES (1, 'p', UNHEX(SHA2('p', 256)), 's', 1, 1)")
	return f
}

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(query, args...); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
}

func (f *fixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.db.QueryRow(query, args...).Scan(&n); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
	return n
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// create makes a playlist and returns it.
func (f *fixture) create(user int64, title string, tracks ...int64) *PlaylistInfo {
	f.t.Helper()
	id, err := f.CreatePlaylist(context.Background(), user, title, "", tracks)
	f.must(err)
	list, err := f.Playlists(context.Background(), []int64{id})
	if err != nil || len(list) != 1 {
		f.t.Fatalf("the new playlist: %v %v", list, err)
	}
	return list[0]
}

func (f *fixture) wantTracks(what string, id int64, want ...int64) {
	f.t.Helper()
	got, err := f.PlaylistTracks(context.Background(), id, 0, 100)
	if err != nil || !slices.Equal(got, want) {
		f.t.Errorf("%s: tracks %v (%v), want %v", what, got, err, want)
	}
}

// The file runs again on a database that has the tables and their rows, as
// the migrate service runs every file on each start.
func TestMigrationAgain(t *testing.T) {
	f := setup(t)
	f.must(f.Save(context.Background(), alice, Track, 1))
	path, err := testinfra.SchemaFile(migration)
	f.must(err)
	for range 2 {
		f.must(testMySQL.ApplySQLFile(context.Background(), path))
	}
	if n := f.count("SELECT COUNT(*) FROM music_library"); n != 1 {
		t.Errorf("%d rows after the migration ran again", n)
	}
}

func TestLibrary(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for id := int64(1); id <= 5; id++ {
		f.must(f.Save(ctx, alice, Track, id))
	}
	f.must(f.Save(ctx, alice, Album, 1))
	f.must(f.Save(ctx, alice, Artist, 1))
	f.must(f.Save(ctx, alice, Track, 2)) // again: it stays where it is
	f.must(f.Save(ctx, bob, Track, 9))
	for _, k := range []Kind{Track, Album, Artist} {
		if err := f.Save(ctx, alice, k, 999); !errors.Is(err, ErrNotFound) {
			t.Errorf("an unknown item of kind %d: %v", k, err)
		}
	}

	tracks, albums, artists, err := f.IDs(ctx, alice)
	if err != nil || !slices.Equal(tracks, []int64{5, 4, 3, 2, 1}) || !slices.Equal(albums, []int64{1}) || !slices.Equal(artists, []int64{1}) {
		t.Fatalf("ids: %v %v %v %v", tracks, albums, artists, err)
	}

	// Pages of two; what is saved and removed between them moves nothing.
	p, err := f.Page(ctx, alice, Track, 0, 2)
	if err != nil || p.Count != 5 || p.Next == 0 || !slices.Equal(p.Entries, []Entry{{Track, 5}, {Track, 4}}) {
		t.Fatalf("the first page: %+v %v", p, err)
	}
	f.must(f.Save(ctx, alice, Track, 6))
	f.must(f.Unsave(ctx, alice, Track, 4))
	p, err = f.Page(ctx, alice, Track, p.Next, 2)
	if err != nil || p.Next == 0 || !slices.Equal(p.Entries, []Entry{{Track, 3}, {Track, 2}}) {
		t.Fatalf("the second page: %+v %v", p, err)
	}
	p, err = f.Page(ctx, alice, Track, p.Next, 2)
	if err != nil || p.Next != 0 || !slices.Equal(p.Entries, []Entry{{Track, 1}}) {
		t.Fatalf("the last page: %+v %v", p, err)
	}
	p, err = f.Page(ctx, alice, 0, 0, 3)
	if err != nil || p.Count != 7 || !slices.Equal(p.Entries, []Entry{{Track, 6}, {Artist, 1}, {Album, 1}}) {
		t.Fatalf("every kind: %+v %v", p, err)
	}
	// A page that ends with the list has no next one.
	if p, err = f.Page(ctx, bob, Track, 0, 1); err != nil || p.Next != 0 || len(p.Entries) != 1 {
		t.Fatalf("one of one: %+v %v", p, err)
	}

	f.must(f.Unsave(ctx, alice, Track, 4))
	f.must(f.Unsave(ctx, alice, Album, 1))
	if n := f.count("SELECT COUNT(*) FROM music_library WHERE user_id = ?", alice); n != 6 {
		t.Errorf("%d items left", n)
	}
}

func TestPlaylists(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	p := f.create(alice, " Road ", 7, 2, 7, 3)
	if p.Title != "Road" || p.OwnerID != alice || p.AccessHash <= 0 || p.TracksCount != 3 || p.Duration != 300 || p.CoverTrack != 2 || p.CreatedAt != f.at.UnixMilli() {
		t.Fatalf("the playlist: %+v", p)
	}
	f.wantTracks("new", p.ID, 7, 2, 3)
	if _, err := f.CreatePlaylist(ctx, alice, "x", "", []int64{1, 999}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown track: %v", err)
	}
	if n := f.count("SELECT COUNT(*) FROM music_playlists"); n != 1 {
		t.Errorf("%d playlists: a refused one was kept", n)
	}

	text := func(s string) *string { return &s }
	edit := func(what string, e Edit, want ...int64) {
		t.Helper()
		if err := f.EditPlaylist(ctx, alice, p.ID, p.AccessHash, e); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		f.wantTracks(what, p.ID, want...)
	}
	edit("add", Edit{Add: []int64{5, 2, 6}}, 7, 2, 3, 5, 6)
	edit("remove", Edit{Remove: []int64{2, 11}}, 7, 3, 5, 6)
	edit("add after a removal", Edit{Add: []int64{8}}, 7, 3, 5, 6, 8)
	edit("order", Edit{Order: []int64{8, 7}}, 8, 7, 3, 5, 6)
	edit("all at once", Edit{Title: text("Way"), About: text("home"), Remove: []int64{3}, Add: []int64{1}, Order: []int64{1, 8}}, 1, 8, 7, 5, 6)
	edit("texts", Edit{About: text("")}, 1, 8, 7, 5, 6)
	got, err := f.Playlist(ctx, p.ID, p.AccessHash)
	if err != nil || got.Title != "Way" || got.About != "" || got.CoverTrack != 1 {
		t.Fatalf("after the edits: %+v %v", got, err)
	}
	if ids, err := f.PlaylistTracks(ctx, p.ID, 1, 2); err != nil || !slices.Equal(ids, []int64{8, 7}) {
		t.Errorf("a page of the tracks: %v %v", ids, err)
	}
	if err := f.EditPlaylist(ctx, alice, p.ID, p.AccessHash, Edit{Remove: []int64{1}, Add: []int64{999}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown track added: %v", err)
	}
	f.wantTracks("after a refused edit", p.ID, 1, 8, 7, 5, 6)

	// Another user opens and saves it by its access hash, and changes
	// nothing.
	for name, err := range map[string]error{
		"a wrong hash":          func() error { _, err := f.Playlist(ctx, p.ID, p.AccessHash+1); return err }(),
		"saved by a wrong hash": f.SavePlaylist(ctx, bob, p.ID, p.AccessHash+1),
		"edited by another":     f.EditPlaylist(ctx, bob, p.ID, p.AccessHash, Edit{Title: text("mine")}),
		"deleted by another":    f.DeletePlaylist(ctx, bob, p.ID, p.AccessHash),
		"the owner's unsaved":   f.Unsave(ctx, alice, Playlist, p.ID),
		"the owner's wrong one": f.DeletePlaylist(ctx, alice, p.ID, p.AccessHash+1),
	} {
		if !errors.Is(err, ErrPlaylist) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.must(f.SavePlaylist(ctx, bob, p.ID, p.AccessHash))
	f.must(f.SavePlaylist(ctx, bob, p.ID, p.AccessHash))
	f.must(f.SavePlaylist(ctx, alice, p.ID, p.AccessHash))
	if page, err := f.Page(ctx, bob, Playlist, 0, 10); err != nil || !slices.Equal(page.Entries, []Entry{{Playlist, p.ID}}) {
		t.Errorf("bob's playlists: %+v %v", page, err)
	}

	f.must(f.DeletePlaylist(ctx, alice, p.ID, p.AccessHash))
	for _, table := range []string{"music_playlists", "music_playlist_tracks", "music_library"} {
		if n := f.count("SELECT COUNT(*) FROM " + table); n != 0 {
			t.Errorf("%s: %d rows of the deleted playlist", table, n)
		}
	}
}

// Many devices add tracks to one playlist at once: every track is in it
// once.
func TestConcurrentEdits(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	p := f.create(alice, "Road")
	var wg sync.WaitGroup
	errs := make([]error, 12)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f.EditPlaylist(ctx, alice, p.ID, p.AccessHash, Edit{Add: []int64{int64(i + 1), int64((i+1)%12 + 1)}})
		}()
	}
	wg.Wait()
	f.must(errors.Join(errs...))
	ids, err := f.PlaylistTracks(ctx, p.ID, 0, 100)
	f.must(err)
	slices.Sort(ids)
	if !slices.Equal(ids, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}) {
		t.Errorf("tracks %v", ids)
	}
	if n := f.count("SELECT COUNT(DISTINCT position) FROM music_playlist_tracks"); n != 12 {
		t.Errorf("%d positions of 12 tracks", n)
	}
}

// A playlist longer than one statement writes.
func TestLongPlaylist(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.db.SetMaxOpenConns(1) // the setting below is of one connection
	f.exec("SET SESSION cte_max_recursion_depth = 20000")
	f.exec("INSERT INTO music_tracks (id, title, performer, duration, identity_key, key_hash, search_key, created_at, updated_at)" +
		" WITH RECURSIVE n AS (SELECT 1001 AS i UNION ALL SELECT i + 1 FROM n WHERE i < 11001) SELECT i, 't', 'p', 1, 'k', UNHEX(SHA2(i, 256)), 's', 1, 1 FROM n")
	ids := make([]int64, 0, MaxPlaylistTracks+1)
	for i := range int64(MaxPlaylistTracks + 1) {
		ids = append(ids, 1001+i)
	}
	if _, err := f.CreatePlaylist(ctx, alice, "Long", "", ids); !errors.Is(err, ErrTooMany) {
		t.Fatalf("too many: %v", err)
	}
	p := f.create(alice, "Long", ids[:MaxPlaylistTracks]...)
	if p.TracksCount != MaxPlaylistTracks {
		t.Fatalf("%d tracks", p.TracksCount)
	}
	if err := f.EditPlaylist(ctx, alice, p.ID, p.AccessHash, Edit{Add: ids[MaxPlaylistTracks:]}); !errors.Is(err, ErrTooMany) {
		t.Errorf("one more: %v", err)
	}
	slices.Reverse(ids)
	f.must(f.EditPlaylist(ctx, alice, p.ID, p.AccessHash, Edit{Order: ids[1:]}))
	if got, err := f.PlaylistTracks(ctx, p.ID, MaxPlaylistTracks-1, 100); err != nil || !slices.Equal(got, []int64{1001}) {
		t.Errorf("the end of the turned list: %v %v", got, err)
	}
}

func TestHistory(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	start := f.at
	play := func(user, track int64, after, played time.Duration) bool {
		t.Helper()
		ok, err := f.RecordPlay(ctx, Play{UserID: user, TrackID: track, StartedAt: start.Add(after), Played: played})
		f.must(err)
		return ok
	}
	if play(alice, 1, 0, 29*time.Second) {
		t.Error("29 seconds counted")
	}
	if n := f.count("SELECT COUNT(*) FROM music_plays"); n != 0 {
		t.Errorf("%d plays before one counts", n)
	}
	// The reports of one play are one row, with the longest.
	if !play(alice, 1, 0, 60*time.Second) || !play(alice, 1, 0, 95*time.Second) || !play(alice, 1, 0, 60*time.Second) {
		t.Error("a listen did not count")
	}
	if n := f.count("SELECT played_ms FROM music_plays"); n != 95000 {
		t.Errorf("played %d ms", n)
	}
	play(alice, 2, time.Minute, time.Minute)
	play(alice, 3, 2*time.Minute, time.Minute)
	play(alice, 1, 3*time.Minute, time.Minute)
	play(alice, 4, 3*time.Minute, time.Minute)
	play(bob, 5, time.Minute, time.Minute)
	if _, err := f.RecordPlay(ctx, Play{UserID: alice, TrackID: 999, StartedAt: start, Played: time.Hour}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown track: %v", err)
	}

	var got []int64
	var at HistoryOffset
	for pages := 1; ; pages++ {
		ids, count, next, err := f.History(ctx, alice, at, 2)
		if err != nil || count != 4 {
			t.Fatalf("history: count %d, %v", count, err)
		}
		got = append(got, ids...)
		if at = next; at == (HistoryOffset{}) {
			if pages != 2 {
				t.Errorf("%d pages", pages)
			}
			break
		}
	}
	if !slices.Equal(got, []int64{4, 1, 3, 2}) {
		t.Errorf("history %v", got)
	}

	// A late report of a play from before the clearing does not bring it
	// back; the next play is kept.
	f.at = start.Add(4 * time.Minute)
	f.must(f.ClearHistory(ctx, alice))
	if play(alice, 4, 3*time.Minute, 90*time.Second) {
		t.Error("a play from before the clearing was written")
	}
	if ids, count, _, err := f.History(ctx, alice, HistoryOffset{}, 10); err != nil || count != 0 || len(ids) != 0 {
		t.Errorf("a cleared history: %v %d %v", ids, count, err)
	}
	if !play(alice, 4, 5*time.Minute, time.Minute) {
		t.Error("a play after the clearing was not written")
	}
	if _, count, _, err := f.History(ctx, bob, HistoryOffset{}, 10); err != nil || count != 1 {
		t.Errorf("bob's history: %d %v", count, err)
	}
}

func TestStats(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	// Alice: track 1 by itself, in the album and in the playlist, 2 and 3
	// by the album, 4 by the playlist; the album 2 was never read.
	f.must(f.Save(ctx, alice, Track, 1))
	f.must(f.Save(ctx, alice, Album, 1))
	f.must(f.Save(ctx, alice, Album, 2))
	f.must(f.Save(ctx, alice, Artist, 1))
	p := f.create(alice, "Road", 1, 4)
	// Bob: alice's playlist and one track of his own.
	f.must(f.SavePlaylist(ctx, bob, p.ID, p.AccessHash))
	f.must(f.Save(ctx, bob, Track, 10))
	play := func(user, track int64, ago time.Duration) {
		t.Helper()
		if ok, err := f.RecordPlay(ctx, Play{UserID: user, TrackID: track, StartedAt: f.at.Add(-ago), Played: time.Minute}); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	const day = 24 * time.Hour
	play(alice, 1, day)
	play(alice, 1, 2*day)
	play(alice, 4, day)
	play(alice, 10, day)   // not in her library
	play(alice, 5, 31*day) // too long ago
	play(bob, 4, day)      // by the shared playlist
	play(bob+1, 10, 3*day) // no library at all

	st, err := f.Stats(ctx)
	f.must(err)
	want := []UserFigures{
		{alice, Figures{Tracks: 4, Seconds: 400, Plays: 4, PlayedTracks: 3, SavedPlays: 3}},
		{bob, Figures{Tracks: 3, Seconds: 300, Plays: 1, PlayedTracks: 1, SavedPlays: 1}},
		{bob + 1, Figures{Plays: 1, PlayedTracks: 1}},
	}
	if !slices.Equal(st.Users, want) {
		t.Errorf("users %+v, want %+v", st.Users, want)
	}
	if want := (Figures{Tracks: 5, Seconds: 500, Plays: 6, PlayedTracks: 3, SavedPlays: 4}); st.All != want {
		t.Errorf("all %+v, want %+v", st.All, want)
	}
	if st.UnreadAlbums != 1 {
		t.Errorf("%d unread albums", st.UnreadAlbums)
	}
}

// The music of a deleted account goes with it, and its playlists leave the
// libraries of the others.
func TestDeleteUser(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	hers, his := f.create(alice, "Hers", 1, 2), f.create(bob, "His", 3)
	f.must(f.SavePlaylist(ctx, bob, hers.ID, hers.AccessHash))
	f.must(f.SavePlaylist(ctx, alice, his.ID, his.AccessHash))
	for _, u := range []int64{alice, bob} {
		f.must(f.Save(ctx, u, Track, 1))
		f.must(f.ClearHistory(ctx, u))
		if ok, err := f.RecordPlay(ctx, Play{UserID: u, TrackID: 1, StartedAt: f.at.Add(time.Second), Played: time.Minute}); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	for _, u := range []int64{alice, bob} {
		f.must(f.AddTransfers(ctx, u, []NewTransfer{{Title: "Liked", Favorites: true, Names: []TransferName{{Title: "t", Artist: "p"}}}}))
	}
	for range 2 {
		f.must(f.DeleteUser(ctx, alice))
	}
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM music_playlists":       1,
		"SELECT COUNT(*) FROM music_playlist_tracks": 1,
		"SELECT COUNT(*) FROM music_library":         2, // bob's playlist and track
		"SELECT COUNT(*) FROM music_plays":           1,
		"SELECT COUNT(*) FROM music_history_clears":  1,
		"SELECT COUNT(*) FROM music_transfers":       1,
		"SELECT COUNT(*) FROM music_transfer_tracks": 1,
	} {
		if n := f.count(query); n != want {
			t.Errorf("%s: %d, want %d", query, n, want)
		}
	}
	f.wantTracks("bob's playlist", his.ID, 3)
}

// The names of a list wait with all that is known of them.
func TestTransferNames(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	want := []TransferName{{Position: 0, Title: "One", Artist: "Band", Seconds: 185, Video: "abc-_1234XY"}, {Position: 1, Title: "Two", Artist: "Band"}}
	f.must(f.AddTransfers(ctx, alice, []NewTransfer{{Title: "Road", Names: want}}))
	waiting, err := f.WaitingTransfers(ctx)
	if err != nil || len(waiting) != 1 {
		t.Fatal(waiting, err)
	}
	if got, err := f.NextNames(ctx, waiting[0].ID, 10); err != nil || !slices.Equal(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
}

// Moved again, a list puts what was missing between the same neighbours as in
// the other service, in a playlist and among the liked ones.
func TestTransferAgain(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	move := func(favorites bool, tracks ...int64) *Transfer {
		t.Helper()
		names := make([]TransferName, len(tracks))
		for i := range names {
			names[i] = TransferName{Title: "t", Artist: "p"}
		}
		f.must(f.AddTransfers(ctx, alice, []NewTransfer{{Title: "Road", Favorites: favorites, Source: "youtube:x", Names: names}}))
		waiting, err := f.WaitingTransfers(ctx)
		if err != nil || len(waiting) != 1 {
			t.Fatal(waiting, err)
		}
		// By two, as the worker does it by twelve.
		for from := 0; from < len(tracks); from += 2 {
			var found []TransferFound
			for i := from; i < min(from+2, len(tracks)); i++ {
				found = append(found, TransferFound{Position: int32(i), Track: tracks[i]})
			}
			f.must(f.MoveFound(ctx, waiting[0], found))
		}
		return waiting[0]
	}

	first := move(false, 1, 0, 3, 4, 0, 6)
	if again := move(false, 1, 2, 3, 4, 5, 6, 7); again.PlaylistID != first.PlaylistID {
		t.Fatal("another playlist")
	}
	if got, err := f.PlaylistTracks(ctx, first.PlaylistID, 0, 20); err != nil || !slices.Equal(got, []int64{1, 2, 3, 4, 5, 6, 7}) {
		t.Errorf("the playlist: %v, %v", got, err)
	}

	// The other service lists what was liked last first, so the names wait
	// from the first liked on.
	f.must(f.Save(ctx, alice, Track, 12))
	move(true, 1, 0, 3, 4, 0, 6)
	f.must(f.Save(ctx, alice, Track, 11))
	f.must(f.Save(ctx, alice, Album, 1))
	move(true, 1, 2, 3, 4, 5, 6, 7)
	liked, _, _, err := f.IDs(ctx, alice)
	if err != nil || !slices.Equal(liked, []int64{7, 11, 6, 5, 4, 3, 2, 1, 12}) {
		t.Errorf("the liked ones, the last first: %v, %v", liked, err)
	}
	page, err := f.Page(ctx, alice, 0, 0, 3)
	if err != nil || len(page.Entries) != 3 {
		t.Fatal(page, err)
	}
	if n := slices.Index(page.Entries, Entry{Kind: Album, ID: 1}); n != 1 {
		t.Errorf("the album is at %d of %v", n, page.Entries)
	}
}
