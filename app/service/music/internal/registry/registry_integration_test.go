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

package registry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/pkg/testinfra"

	_ "github.com/go-sql-driver/mysql"
)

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

// photos stores covers in memory, as media would: a photo for each.
type photos struct {
	n    atomic.Int64
	fail atomic.Bool
}

func (p *photos) UploadPhoto(_ context.Context, jpeg []byte) ([]byte, error) {
	if p.fail.Load() {
		return nil, errors.New("media is down")
	}
	if len(jpeg) < 2 || jpeg[0] != 0xff || jpeg[1] != 0xd8 {
		return nil, errors.New("not a JPEG")
	}
	return []byte(fmt.Sprintf("photo %d", p.n.Add(1))), nil
}

type fixture struct {
	db     *sql.DB
	engine *enginetest.Engine
	photos *photos
	r      *Registry
}

func setup(t *testing.T, mod func(*engine.Config)) *fixture {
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
	e := enginetest.New()
	t.Cleanup(e.Close)
	c := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef0123456789abcdef", Slots: 4, Queue: 16, Timeout: 5 * time.Second}
	if mod != nil {
		mod(&c)
	}
	// The account exists, so that the calls counted are the registry's
	// (its creation is the engine client's test).
	e.User, e.Password = c.User, c.Password
	client, err := engine.New(c)
	if err != nil {
		t.Fatal(err)
	}
	p := &photos{}
	return &fixture{db: db, engine: e, photos: p, r: New(db, client, p)}
}

func (f *fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func song(id, artist, title string, duration int32, album, albumID string, isrc ...string) engine.Song {
	return engine.Song{ID: id, Title: title, Artist: artist, ArtistID: "ar-" + artist, Album: album, AlbumID: albumID, Duration: duration, ISRC: isrc}
}

// TestTrackIdentity registers the records of one song the engine gives
// under different ids, and those of other songs (ADR 0077 §4).
func TestTrackIdentity(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	register := func(s engine.Song) int64 {
		t.Helper()
		ids, err := f.r.RegisterSongs(ctx, []engine.Song{s})
		if err != nil {
			t.Fatal(err)
		}
		return ids[0]
	}

	search := register(song("s1", "Кино", "Группа крови", 236, "Последний герой", "al1"))
	if search == 0 {
		t.Fatal("no track")
	}
	for _, c := range []struct {
		name string
		s    engine.Song
		same bool
	}{
		{"the same engine id", song("s1", "Кино", "Группа крови", 236, "Последний герой", "al1"), true},
		{"the album's record with an ISRC", song("a1", "Кино", "Группа крови", 237, "Последний герой", "al1", "RUB421401394"), true},
		{"Latin letters", song("x1", "Kino", "Gruppa krovi", 235, "", ""), true},
		{"the same ISRC under another name", song("x2", "Kino (band)", "Blood Type", 236, "", "", "RUB421401394"), true},
		{"a concert take", song("x3", "Кино", "Группа крови (Live)", 236, "", ""), false},
		{"a length too far off", song("x4", "Кино", "Группа крови", 260, "", ""), false},
		{"another ISRC of the same key", song("x5", "Кино", "Группа крови", 236, "", "", "RUB421999999"), false},
	} {
		id := register(c.s)
		if (id == search) != c.same {
			t.Errorf("%s: track %d, the search's %d, same %v", c.name, id, search, c.same)
		}
	}
	var isrc sql.NullString
	if err := f.db.QueryRow("SELECT isrc FROM music_tracks WHERE id = ?", search).Scan(&isrc); err != nil || isrc.String != "RUB421401394" {
		t.Errorf("the ISRC of the album's record was not kept: %v %v", isrc, err)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_tracks"); n != 4 {
		t.Errorf("%d tracks, want 4", n)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_engine_refs WHERE kind = 1 AND item_id = ?", search); n != 4 {
		t.Errorf("%d engine ids of the track, want 4", n)
	}
	// One artist "Кино" for its Cyrillic and Latin records; one album.
	if n := f.count(t, "SELECT COUNT(*) FROM music_artists WHERE name IN ('Кино', 'Kino')"); n != 1 {
		t.Errorf("%d artists of Кино", n)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_albums"); n != 1 {
		t.Errorf("%d albums", n)
	}

	// The registry answers them in the order asked, the unknown left out.
	list, err := f.r.Tracks(ctx, []int64{search, 999999, search})
	if err != nil || len(list) != 1 || list[0].ID != search || list[0].Album != "Последний герой" || list[0].Duration != 236 {
		t.Fatalf("tracks: %+v, %v", list, err)
	}
}

// TestConcurrentRegistration: one song registered at once by many
// requests is one track.
func TestConcurrentRegistration(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	var wg sync.WaitGroup
	ids := make([]int64, 12)
	errs := make([]error, 12)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := f.r.RegisterSongs(ctx, []engine.Song{song(fmt.Sprintf("c%d", i), "Земфира", "Искала", 214+int32(i%3), "Вендетта", "alz")})
			if err == nil {
				ids[i] = got[0]
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("registration %d: %v", i, err)
		}
		if ids[i] != ids[0] {
			t.Errorf("registration %d made track %d, not %d", i, ids[i], ids[0])
		}
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_tracks"); n != 1 {
		t.Errorf("%d tracks, want 1", n)
	}
}

func albumOfKino() *engine.Album {
	return &engine.Album{ID: "al1", Name: "Последний герой", Artist: "Кино", ArtistID: "ar-Кино", Year: 1989, CoverArt: "al1",
		Songs: []engine.Song{
			song("a1", "Кино", "Хочу перемен", 292, "Последний герой", "al1", "RUB421401393"),
			song("a2", "Кино", "Группа крови", 237, "Последний герой", "al1", "RUB421401394"),
			song("a3", "Кино", "Электричка", 284, "Последний герой", "al1"),
		}}
}

// TestAlbumFull: the track list comes from the engine once, then from the
// registry, the engine down or not.
func TestAlbumFull(t *testing.T) {
	f := setup(t, func(c *engine.Config) { c.Timeout = time.Second })
	ctx := context.Background()
	f.engine.Albums["al1"] = albumOfKino()
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Кино", "Группа крови", 236, "Последний герой", "al1")})
	if err != nil {
		t.Fatal(err)
	}
	searched := ids[0]
	var albumID int64
	if err := f.db.QueryRow("SELECT album_id FROM music_tracks WHERE id = ?", searched).Scan(&albumID); err != nil || albumID == 0 {
		t.Fatalf("album of the track: %d %v", albumID, err)
	}

	album, tracks, err := f.r.AlbumFull(ctx, albumID)
	if err != nil {
		t.Fatal(err)
	}
	if album.Title != "Последний герой" || album.Year != 1989 || album.TracksCount != 3 || album.Duration != 292+237+284 {
		t.Errorf("album %+v", album)
	}
	if len(tracks) != 3 || tracks[0].Title != "Хочу перемен" || tracks[1].ID != searched || tracks[2].Title != "Электричка" {
		t.Fatalf("tracks %+v", tracks)
	}
	if _, _, err := f.r.AlbumFull(ctx, albumID); err != nil || f.engine.CallsOf("getAlbum") != 1 {
		t.Errorf("again: %v, %d calls of the engine, want 1", err, f.engine.CallsOf("getAlbum"))
	}

	// Read long ago and the engine failing: the album as it was.
	if _, err := f.db.Exec("UPDATE music_albums SET loaded_at = 1 WHERE id = ?", albumID); err != nil {
		t.Fatal(err)
	}
	f.engine.Lock()
	f.engine.Faults["getAlbum"] = enginetest.FaultHTTP
	f.engine.Unlock()
	if _, tracks, err := f.r.AlbumFull(ctx, albumID); err != nil || len(tracks) != 3 {
		t.Errorf("stale with a failing engine: %d tracks, %v", len(tracks), err)
	}

	// Never read and the engine failing: unavailable.
	if _, err := f.db.Exec("UPDATE music_albums SET loaded_at = 0 WHERE id = ?", albumID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.r.AlbumFull(ctx, albumID); !errors.Is(err, ErrUnavailable) {
		t.Errorf("never read, the engine failing: %v", err)
	}

	// A slow engine: the request gives up, the reading goes on and the
	// next request finds the album.
	f.engine.Lock()
	f.engine.Faults["getAlbum"] = enginetest.FaultNone
	f.engine.Delay["getAlbum"] = 600 * time.Millisecond
	f.engine.Unlock()
	calls := f.engine.CallsOf("getAlbum")
	short, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	_, _, err = f.r.AlbumFull(short, albumID)
	cancel()
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("slow: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for f.count(t, "SELECT COUNT(*) FROM music_albums WHERE id = ? AND loaded_at > 0", albumID) == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if _, tracks, err := f.r.AlbumFull(ctx, albumID); err != nil || len(tracks) != 3 {
		t.Errorf("after the slow reading: %d tracks, %v", len(tracks), err)
	}
	if n := f.engine.CallsOf("getAlbum") - calls; n != 1 {
		t.Errorf("%d calls of the engine for the slow reading, want 1", n)
	}

	// An unknown album.
	if a, _, err := f.r.AlbumFull(ctx, albumID+1000); a != nil || err != nil {
		t.Errorf("unknown album: %v %v", a, err)
	}
}

// TestArtistFull: the albums newest first and the top tracks; an engine
// that forgot the first id it gave the artist is asked by another.
func TestArtistFull(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	f.engine.Artists["ar-new"] = &engine.Artist{ID: "ar-new", Name: "Кино", Albums: []engine.Album{
		{ID: "al1", Name: "Последний герой", Artist: "Кино", Year: 1989, SongCount: 10},
		{ID: "al2", Name: "Звезда по имени Солнце", Artist: "Кино", Year: 1989, SongCount: 10},
		{ID: "al3", Name: "Это не любовь (Remake 2024)", Artist: "Кино", Year: 2024, SongCount: 11},
	}}
	f.engine.TopSongs["Кино"] = []engine.Song{
		song("t1", "Кино", "Спокойная ночь", 385, "Легенда", "al9"),
		song("t2", "Кино", "Пачка сигарет", 269, "Легенда", "al9"),
	}
	// The artist was seen under "ar-Кино" (forgotten by the engine) and
	// "ar-new".
	if _, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Кино", "Группа крови", 236, "", "")}); err != nil {
		t.Fatal(err)
	}
	var artistID int64
	if err := f.db.QueryRow("SELECT id FROM music_artists WHERE name = 'Кино'").Scan(&artistID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("INSERT INTO music_engine_refs (kind, engine_id, item_id) VALUES (3, 'ar-new', ?)", artistID); err != nil {
		t.Fatal(err)
	}

	artist, top, albums, err := f.r.ArtistFull(ctx, artistID)
	if err != nil {
		t.Fatal(err)
	}
	if artist.Name != "Кино" || len(top) != 2 || top[0].Title != "Спокойная ночь" || top[0].Album != "Легенда" {
		t.Errorf("artist %+v, top %+v", artist, top)
	}
	if len(albums) != 4 || albums[0].Title != "Это не любовь (Remake 2024)" || albums[0].TracksCount != 11 {
		for _, a := range albums {
			t.Logf("album %+v", a)
		}
		t.Errorf("%d albums, the first %q", len(albums), albums[0].Title)
	}
	if n := f.engine.CallsOf("getArtist"); n != 2 {
		t.Errorf("%d calls of getArtist, want 2 (the forgotten id, then the other)", n)
	}

	// The engine down: the artist as read.
	f.engine.Lock()
	f.engine.Faults["getArtist"] = enginetest.FaultSubsonic
	f.engine.Unlock()
	if _, top, _, err := f.r.ArtistFull(ctx, artistID); err != nil || len(top) != 2 {
		t.Errorf("read before, the engine failing: %v", err)
	}
}

// TestCovers: a cover is fetched once and stored as a photo; the engine's
// placeholder is no cover; a failed store is tried again later.
func TestCovers(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	f.engine.Albums["al1"] = albumOfKino()
	f.engine.Covers["al1"] = jpegOf(t, 64)
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{
		song("s1", "Кино", "Группа крови", 236, "Последний герой", "al1"),
		song("s2", "Кино", "Хочу перемен", 292, "Последний герой", "al1"),
		song("s3", "Кино", "Кукушка", 400, "Звезда по имени Солнце", "al-none"),
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.r.Tracks(ctx, ids)
	if err != nil || len(list) != 3 {
		t.Fatalf("tracks %v %v", list, err)
	}
	if list[0].Cover != list[1].Cover {
		t.Error("two tracks of one album have two covers")
	}
	f.r.EnsureCovers(ctx, []*Cover{list[0].Cover, list[1].Cover, list[2].Cover}, 5*time.Second)
	if string(list[0].Cover.Photo) != "photo 1" || string(list[1].Cover.Photo) != "photo 1" {
		t.Errorf("cover of the album: %q", list[0].Cover.Photo)
	}
	if list[2].Cover.Photo != nil {
		t.Errorf("the placeholder became a cover: %q", list[2].Cover.Photo)
	}
	if n := f.engine.CallsOf("getCoverArt"); n != 4 {
		t.Errorf("%d calls of getCoverArt, want 4 (two covers, two placeholders)", n)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_albums WHERE cover_state = 2"); n != 1 {
		t.Errorf("%d albums without a cover, want 1", n)
	}

	// Read again: the stored photo, no call.
	list, err = f.r.Tracks(ctx, []int64{ids[0], ids[2]})
	if err != nil {
		t.Fatal(err)
	}
	f.r.EnsureCovers(ctx, []*Cover{list[0].Cover, list[1].Cover}, time.Second)
	if string(list[0].Cover.Photo) != "photo 1" || f.engine.CallsOf("getCoverArt") != 4 {
		t.Errorf("again: %q, %d calls", list[0].Cover.Photo, f.engine.CallsOf("getCoverArt"))
	}

	// media down: the cover is failed, and tried again some minutes later.
	f.r.UseCatalogs(&catalogs{
		tracks:   []clips.Track{{ID: 9, Title: "Группа крови", Artist: "Кино", ArtistID: 90, Seconds: 236}},
		pictures: map[int64][]byte{90: jpegOf(t, 48)},
	})
	f.photos.fail.Store(true)
	artist, err := f.r.artist(ctx, list[0].ArtistID)
	if err != nil || artist == nil {
		t.Fatal(err)
	}
	f.r.EnsureCovers(ctx, []*Cover{artist.Cover}, 5*time.Second)
	if artist.Cover.Photo != nil || f.count(t, "SELECT cover_state FROM music_artists WHERE id = ?", artist.ID) != coverFailed {
		t.Errorf("a failed store: %q", artist.Cover.Photo)
	}
	f.photos.fail.Store(false)
	artist, _ = f.r.artist(ctx, artist.ID)
	f.r.EnsureCovers(ctx, []*Cover{artist.Cover}, 5*time.Second)
	if artist.Cover.Photo != nil {
		t.Error("a failed cover was tried again at once")
	}
	f.r.now = func() time.Time { return time.Now().Add(2 * coverRetry) }
	artist, _ = f.r.artist(ctx, artist.ID)
	f.r.EnsureCovers(ctx, []*Cover{artist.Cover}, 5*time.Second)
	if string(artist.Cover.Photo) != "photo 2" {
		t.Errorf("later: %q", artist.Cover.Photo)
	}
}

// TestCoverWait: a cover the engine is slow with is not waited for past
// the wait, and is stored for the next answer.
func TestCoverWait(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	f.engine.Covers["al1"] = jpegOf(t, 64)
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Кино", "Группа крови", 236, "Последний герой", "al1")})
	if err != nil {
		t.Fatal(err)
	}
	// The account is made first, without the delay.
	if err := f.r.engine.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	f.engine.Lock()
	f.engine.Delay["getCoverArt"] = 700 * time.Millisecond
	f.engine.Unlock()
	list, _ := f.r.Tracks(ctx, ids)
	start := time.Now()
	f.r.EnsureCovers(ctx, []*Cover{list[0].Cover}, 100*time.Millisecond)
	if d := time.Since(start); d > 500*time.Millisecond || list[0].Cover.Photo != nil {
		t.Errorf("waited %v, photo %q", d, list[0].Cover.Photo)
	}
	deadline := time.Now().Add(5 * time.Second)
	for f.count(t, "SELECT COUNT(*) FROM music_albums WHERE cover_state = 1") == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	list, _ = f.r.Tracks(ctx, ids)
	if string(list[0].Cover.Photo) != "photo 1" {
		t.Errorf("the slow cover was not stored: %q", list[0].Cover.Photo)
	}
}

// TestCoverAfterFault: an engine that fails once does not leave an album
// without its cover until the list is shown again.
func TestCoverAfterFault(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	f.engine.Covers["al1"] = jpegOf(t, 64)
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Кино", "Группа крови", 236, "Последний герой", "al1")})
	if err != nil {
		t.Fatal(err)
	}
	f.engine.Lock()
	f.engine.Faults["getCoverArt"] = enginetest.FaultHTTP
	f.engine.Unlock()
	go func() {
		for f.engine.CallsOf("getCoverArt") == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		f.engine.Lock()
		f.engine.Faults["getCoverArt"] = enginetest.FaultNone
		f.engine.Unlock()
	}()
	list, _ := f.r.Tracks(ctx, ids)
	f.r.EnsureCovers(ctx, []*Cover{list[0].Cover}, 10*time.Second)
	if string(list[0].Cover.Photo) != "photo 1" {
		t.Errorf("the cover after a fault: %q", list[0].Cover.Photo)
	}
}

// TestCoversOfLongList: every cover of an answer is fetched, however many;
// one the busy engine was not asked for keeps its state and waits.
func TestCoversOfLongList(t *testing.T) {
	// Two slots: the covers may take one of them.
	f := setup(t, func(c *engine.Config) { c.Slots, c.Queue = 2, 4 })
	ctx := context.Background()
	const albums = 40
	var songs []engine.Song
	for i := range albums {
		id := fmt.Sprintf("al%d", i)
		f.engine.Covers[id] = jpegOf(t, 32)
		songs = append(songs, song(fmt.Sprintf("s%d", i), "Кино", fmt.Sprintf("Песня %d", i), 200, fmt.Sprintf("Альбом %d", i), id))
	}
	ids, err := f.r.RegisterSongs(ctx, songs)
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.r.Tracks(ctx, ids)
	if err != nil || len(list) != albums {
		t.Fatalf("tracks %d, %v", len(list), err)
	}
	covers := make([]*Cover, 0, albums)
	for _, tr := range list {
		covers = append(covers, tr.Cover)
	}

	// Both slots taken by calls of users.
	f.engine.Lock()
	f.engine.Delay["getAlbum"] = 1500 * time.Millisecond
	f.engine.Unlock()
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = f.r.engine.Album(ctx, "missing")
		}()
	}
	deadline := time.Now().Add(2 * time.Second)
	for f.engine.CallsOf("getAlbum") < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	f.r.EnsureCovers(ctx, covers, time.Second)
	if n := f.engine.CallsOf("getCoverArt"); n != 0 {
		t.Errorf("%d calls of getCoverArt with the engine busy, want 0", n)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_albums WHERE cover_state <> 0"); n != 0 {
		t.Errorf("%d covers changed state without the engine asked", n)
	}
	wg.Wait()

	// The engine free: all of them, and the two placeholders once.
	list, _ = f.r.Tracks(ctx, ids)
	covers = covers[:0]
	for _, tr := range list {
		covers = append(covers, tr.Cover)
	}
	f.r.EnsureCovers(ctx, covers, 20*time.Second)
	if n := f.engine.CallsOf("getCoverArt"); n != albums+2 {
		t.Errorf("%d calls of getCoverArt, want %d", n, albums+2)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_albums WHERE cover_state = 1"); n != albums {
		t.Errorf("%d covers stored, want %d", n, albums)
	}
	for i, c := range covers {
		if len(c.Photo) == 0 {
			t.Errorf("cover %d: photo %q", i, c.Photo)
		}
	}
}

func TestSuggestions(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	if _, err := f.r.RegisterSongs(ctx, []engine.Song{
		song("s1", "Кино", "Группа крови", 236, "Последний герой", "al1"),
		song("s2", "Кино Фильм", "Кукушка", 127, "Группа крови", "al2"),
		song("s3", "Земфира", "Искала", 214, "Вендетта", "al3"),
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		q    string
		want []string
	}{
		{"кин", []string{"Кино", "Кино Фильм", "Кино — Группа крови", "Кино Фильм — Кукушка", "Кино — Последний герой", "Кино Фильм — Группа крови"}},
		{"Gruppa", []string{"Кино — Группа крови", "Кино Фильм — Группа крови"}},
		{"зем", []string{"Земфира", "Земфира — Искала", "Земфира — Вендетта"}},
		// The normalization of the search: other spellings, other scripts.
		{"zemfira iskala", []string{"Земфира — Искала"}},
		{"Kino Film", []string{"Кино Фильм", "Кино Фильм — Кукушка", "Кино Фильм — Группа крови"}},
		{"  ", nil},
		{"ничего такого", nil},
	} {
		got, err := f.r.Suggestions(ctx, c.q, 10)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%q: %q, want %q", c.q, got, c.want)
		}
	}
	if got, _ := f.r.Suggestions(ctx, "кин", 2); len(got) != 2 {
		t.Errorf("limit 2: %q", got)
	}
}

// TestRegisterSearch: every row of a search gets the id of a record, the
// same one however often it is found, and a known row is not written again.
func TestRegisterSearch(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	res := &engine.SearchResult{
		Songs: []engine.Song{
			song("s1", "Кино", "Группа крови", 286, "Группа крови", "al1"),
			song("s2", "Kino", "Gruppa krovi", 287, "", ""), // the same track
			{ID: "s3"}, // without a name
		},
		Albums:  []engine.Album{{ID: "al1", Name: "Группа крови", Artist: "Кино", ArtistID: "ar-Кино", Year: 1988, SongCount: 11}},
		Artists: []engine.Artist{{ID: "ar-Кино", Name: "Кино"}, {ID: "long", Name: strings.Repeat("Ж", 400)}},
	}
	tracks, albums, artists, err := f.r.RegisterSearch(ctx, res)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 3 || tracks[0] == 0 || tracks[1] != tracks[0] || tracks[2] != 0 || len(albums) != 1 || albums[0] == 0 || len(artists) != 2 || artists[0] == 0 || artists[1] == 0 {
		t.Fatalf("ids %v %v %v", tracks, albums, artists)
	}
	list, err := f.r.Tracks(ctx, tracks[:1])
	if err != nil || list[0].AlbumID != albums[0] || list[0].ArtistID != artists[0] {
		t.Errorf("the track %+v, %v", list, err)
	}
	if _, err := f.db.Exec("UPDATE music_tracks SET updated_at = 1"); err != nil {
		t.Fatal(err)
	}
	t2, al2, ar2, err := f.r.RegisterSearch(ctx, res)
	if err != nil || !slices.Equal(t2, tracks) || !slices.Equal(al2, albums) || !slices.Equal(ar2, artists) {
		t.Errorf("again: %v %v %v, %v", t2, al2, ar2, err)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_tracks WHERE updated_at <> 1"); n != 0 {
		t.Errorf("%d known tracks written again", n)
	}
}

// TestSearchKeysWrittenAnew: the keys of an older service are replaced, the
// right ones are left.
func TestSearchKeysWrittenAnew(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	if _, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Виктор Цой", "Перемен", 300, "Последний герой", "al1")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("UPDATE music_artists SET search_key = 'viktor tsoy'"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("UPDATE music_tracks SET search_key = 'viktor tsoy peremen'"); err != nil {
		t.Fatal(err)
	}
	if n, err := f.r.UpdateSearchKeys(ctx); err != nil || n != 2 {
		t.Errorf("%d keys written, %v; want 2", n, err)
	}
	if n, err := f.r.UpdateSearchKeys(ctx); err != nil || n != 0 {
		t.Errorf("again: %d keys written, %v", n, err)
	}
	for _, q := range []string{"tsoi", "tsoy", "цой"} {
		if got, err := f.r.Suggestions(ctx, q, 1); err != nil || len(got) != 1 || got[0] != "Виктор Цой" {
			t.Errorf("%q: %q, %v", q, got, err)
		}
	}
}

// TestForgottenIDs: an album and an artist whose every id the engine forgot
// (its data was reset) are found again by their names and keep the new id;
// a namesake is not taken for them.
func TestForgottenIDs(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	if _, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Кино", "Группа крови", 286, "Группа крови", "old-al")}); err != nil {
		t.Fatal(err)
	}
	albumID := int64(f.count(t, "SELECT id FROM music_albums"))
	artistID := int64(f.count(t, "SELECT id FROM music_artists"))
	if _, _, err := f.r.AlbumFull(ctx, albumID); !errors.Is(err, ErrUnavailable) {
		t.Errorf("an album the engine has not: %v", err)
	}

	f.engine.Lock()
	f.engine.Search["Кино Группа крови"] = engine.SearchResult{Albums: []engine.Album{
		{ID: "tribute", Name: "Группа крови", Artist: "Кино Фильм"},
		{ID: "new-al", Name: "Группа крови", Artist: "Кино"},
	}}
	f.engine.Search["Кино"] = engine.SearchResult{Artists: []engine.Artist{{ID: "film", Name: "Кино Фильм"}, {ID: "new-ar", Name: "Кино"}}}
	f.engine.Albums["new-al"] = &engine.Album{ID: "new-al", Name: "Группа крови", Artist: "Кино", Songs: []engine.Song{
		song("n1", "Кино", "Группа крови", 286, "Группа крови", "new-al"),
	}}
	f.engine.Artists["new-ar"] = &engine.Artist{ID: "new-ar", Name: "Кино", Albums: []engine.Album{{ID: "new-al", Name: "Группа крови", Artist: "Кино"}}}
	f.engine.Unlock()
	if a, tracks, err := f.r.AlbumFull(ctx, albumID); err != nil || a.ID != albumID || len(tracks) != 1 {
		t.Errorf("the album: %+v, %d tracks, %v", a, len(tracks), err)
	}
	if a, _, albums, err := f.r.ArtistFull(ctx, artistID); err != nil || a.ID != artistID || len(albums) != 1 || albums[0].ID != albumID {
		t.Errorf("the artist: %+v, %d albums, %v", a, len(albums), err)
	}
	searches := f.engine.CallsOf("search3")
	if _, err := f.db.Exec("UPDATE music_albums SET loaded_at = 0"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.r.AlbumFull(ctx, albumID); err != nil || f.engine.CallsOf("search3") != searches {
		t.Errorf("the new id was not kept: %v, %d more searches", err, f.engine.CallsOf("search3")-searches)
	}
}
