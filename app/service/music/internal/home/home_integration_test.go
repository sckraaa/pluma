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

package home

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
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

type noPhotos struct{}

func (noPhotos) UploadPhoto(context.Context, []byte) ([]byte, error) {
	return nil, errors.New("no photos here")
}

type fixture struct {
	*Home
	t      *testing.T
	db     *sql.DB
	double *enginetest.Engine
	at     time.Time
}

// setup is an empty registry over a double of the engine; the clock of the
// lists is f.at.
func setup(t *testing.T, c Charts) *fixture {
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
	conf := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef0123456789abcdef", Slots: 4, Queue: 16, Timeout: 5 * time.Second}
	e.User, e.Password = conf.User, conf.Password
	client, err := engine.New(conf)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(c, registry.New(db, client, noPhotos{}), musiclibrary.New(db), client)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{Home: h, t: t, db: db, double: e, at: time.UnixMilli(time.Now().UnixMilli())}
	h.now = func() time.Time { return f.at }
	h.again = time.Millisecond
	return f
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) add(songs ...engine.Song) []int64 {
	f.t.Helper()
	ids, err := f.registry.RegisterSongs(context.Background(), songs)
	f.must(err)
	return ids
}

func (f *fixture) play(user, track int64, ago ...time.Duration) {
	f.t.Helper()
	for _, a := range ago {
		_, err := f.db.Exec("INSERT INTO music_plays (user_id, track_id, started_at, played_ms) VALUES (?, ?, ?, 60000)", user, track, f.at.Add(-a).UnixMilli())
		f.must(err)
	}
}

func (f *fixture) down(down bool) {
	f.double.Lock()
	defer f.double.Unlock()
	fault := enginetest.FaultNone
	if down {
		fault = enginetest.FaultHTTP
	}
	for _, m := range []string{"ping", "getTopChart", "getSimilarSongs2", "getAlbum", "getArtist", "getTopSongs", "getCoverArt"} {
		f.double.Faults[m] = fault
	}
}

// titles of a chart, as the clients get it.
func (f *fixture) chart(name string) []string {
	f.t.Helper()
	tracks, count, err := f.Chart(context.Background(), name, 0, 100)
	f.must(err)
	if count != len(tracks) {
		f.t.Errorf("%s: %d tracks of %d", name, len(tracks), count)
	}
	return titles(tracks)
}

func titles(tracks []*registry.Track) []string {
	out := make([]string, 0, len(tracks))
	for _, t := range tracks {
		out = append(out, t.Title)
	}
	return out
}

func one(artist, title string) engine.Song {
	return engine.Song{ID: "s-" + artist + title, Title: title, Artist: artist, ArtistID: "ar-" + artist, Duration: 200}
}

// TestCharts: the charts are merged from those of the countries once a day;
// a country that does not answer keeps its last one, one that has none
// leaves the others, and with the engine down everything is served as it
// was.
func TestCharts(t *testing.T) {
	f := setup(t, Charts{CIS: "kz", World: "us:2,gb,ru", MinListeners: 2})
	ctx := context.Background()
	f.double.Charts["kz"] = []engine.Song{one("A", "a"), one("B", "b")}
	f.double.Charts["us"] = []engine.Song{one("C", "c"), one("D", "d")}
	f.double.Charts["gb"] = []engine.Song{one("D", "d"), one("E", "e")}

	f.must(f.makeCharts(ctx))
	want := func(cis, world []string) {
		t.Helper()
		if got := f.chart(ChartCIS); !slices.Equal(got, cis) {
			t.Errorf("cis: %v, want %v", got, cis)
		}
		if got := f.chart(ChartWorld); !slices.Equal(got, world) {
			t.Errorf("world: %v, want %v", got, world)
		}
	}
	// us gives c 2, d 1; gb gives d 1, e 1/2.
	want([]string{"a", "b"}, []string{"c", "d", "e"})
	if got := f.chart(ChartPluma); len(got) != 0 {
		t.Errorf("the chart of Pluma without plays: %v", got)
	}

	calls := f.double.CallsOf("getTopChart")
	f.must(f.makeCharts(ctx))
	if n := f.double.CallsOf("getTopChart") - calls; n != 0 {
		t.Errorf("%d charts were read again within the day", n)
	}

	f.at = f.at.Add(chartEvery + time.Minute)
	f.double.Lock()
	f.double.Charts["kz"] = []engine.Song{one("B", "b"), one("F", "f")}
	f.double.Unlock()
	f.must(f.makeCharts(ctx))
	want([]string{"b", "f"}, []string{"c", "d", "e"})

	f.at = f.at.Add(chartEvery + time.Minute)
	f.down(true)
	f.must(f.makeCharts(ctx))
	want([]string{"b", "f"}, []string{"c", "d", "e"})
	tracks, count, err := f.Chart(ctx, ChartWorld, 1, 1)
	if err != nil || count != 3 || !slices.Equal(titles(tracks), []string{"d"}) {
		t.Errorf("a page: %v of %d, %v", titles(tracks), count, err)
	}
	if tracks, count, err = f.Chart(ctx, ChartWorld, 3, 10); err != nil || count != 3 || len(tracks) != 0 {
		t.Errorf("past the end: %v of %d, %v", titles(tracks), count, err)
	}

	// Another process with other settings merges at once, without a new
	// chart of a country.
	h, err := New(Charts{CIS: "kz,gb:5", World: "us"}, f.registry, f.library, f.engine)
	f.must(err)
	h.now, h.again = f.now, time.Millisecond
	f.must(h.makeCharts(ctx))
	want([]string{"d", "e", "b", "f"}, []string{"c", "d"})
}

// TestPlumaChart: the chart of Pluma has the tracks enough users listened to
// and is there once it is long enough.
func TestPlumaChart(t *testing.T) {
	f := setup(t, Charts{CIS: "kz,pluma", MinListeners: 2})
	ctx := context.Background()
	var songs []engine.Song
	for i := range plumaMin + 1 {
		songs = append(songs, one(fmt.Sprintf("Act %d", i), fmt.Sprintf("Song %d", i)))
	}
	ids := f.add(songs...)
	for _, id := range ids[:plumaMin-1] {
		f.play(101, id, time.Hour)
		f.play(102, id, time.Hour)
	}
	f.play(101, ids[plumaMin-1], time.Hour, 2*time.Hour, 3*time.Hour)
	f.must(f.makeCharts(ctx))
	if got := f.chart(ChartPluma); len(got) != 0 {
		t.Errorf("too short a chart: %v", got)
	}
	f.play(102, ids[plumaMin-1], time.Hour)
	f.at = f.at.Add(chartEvery + time.Minute)
	f.must(f.makeCharts(ctx))
	got := f.chart(ChartPluma)
	if len(got) != plumaMin || got[0] != fmt.Sprintf("Song %d", plumaMin-1) || slices.Contains(got, fmt.Sprintf("Song %d", plumaMin)) {
		t.Errorf("the chart: %v", got)
	}
	if cis := f.chart(ChartCIS); !slices.Equal(cis, got) {
		t.Errorf("a chart with the plays of Pluma: %v", cis)
	}
}

// listener gives user a taste: rock songs of Кино heard lately, songs of
// Сплин not heard for long, and what the engine knows around them.
func (f *fixture) listener(user int64) {
	f.t.Helper()
	var kino, splin []engine.Song
	for i := range 10 {
		s := one("Кино", fmt.Sprintf("К%d", i))
		s.Album, s.AlbumID = "Группа крови", "al-kino"
		kino = append(kino, s)
	}
	for i := range 6 {
		splin = append(splin, one("Сплин", fmt.Sprintf("С%d", i)), one("Чайф", fmt.Sprintf("Ч%d", i)))
	}
	for _, id := range f.add(kino...) {
		f.play(user, id, time.Hour, 48*time.Hour)
	}
	for i, id := range f.add(splin...) {
		f.play(user, id, recallAfter+time.Duration(i)*time.Hour, recallAfter+100*time.Hour)
	}
	f.double.Lock()
	defer f.double.Unlock()
	f.double.Albums["al-kino"] = &engine.Album{ID: "al-kino", Name: "Группа крови", Artist: "Кино", Genre: "Rock", Songs: kino}
	year := int32(f.at.Year())
	news := engine.Album{ID: "al-new", Name: "Новый альбом", Artist: "Кино", ArtistID: "ar-Кино", Year: year, SongCount: 2}
	f.double.Artists["ar-Кино"] = &engine.Artist{ID: "ar-Кино", Name: "Кино", Albums: []engine.Album{
		news,
		{ID: "al-re", Name: "Группа крови (Remastered)", Artist: "Кино", ArtistID: "ar-Кино", Year: year},
		{ID: "al-old", Name: "Ночь", Artist: "Кино", ArtistID: "ar-Кино", Year: 1986},
	}}
	news.Songs = []engine.Song{one("Кино", "Новая 1"), one("Кино", "Новая 2")}
	f.double.Albums["al-new"] = &news
	for _, s := range append(slices.Clone(kino), splin...) {
		radio := []engine.Song{one("Кино", "К1")} // one the user has
		for i := range 40 {
			radio = append(radio, one(fmt.Sprintf("Новый %d", i%20), fmt.Sprintf("Песня %d", i)))
		}
		f.double.Similar[s.ID] = radio
	}
}

func (f *fixture) sections(user int64) map[string]Section {
	f.t.Helper()
	list, err := f.Sections(context.Background(), user)
	f.must(err)
	out := map[string]Section{}
	for _, s := range list {
		if len(s.Tracks)+len(s.Albums)+len(s.Artists) == 0 {
			f.t.Errorf("%s is empty", s.Kind)
		}
		out[s.Kind] = s
	}
	return out
}

// TestHome: a user who has nothing has the charts alone; the lists of one
// who listens are made of what they listen to, and stay with the engine
// down.
func TestHome(t *testing.T) {
	const newcomer, user = 100, 101
	f := setup(t, Charts{World: "us"})
	ctx := context.Background()
	f.double.Charts["kz"] = []engine.Song{one("A", "a")}
	f.listener(user)
	f.tick(ctx)

	if got := f.sections(newcomer); len(got) != 1 || len(got["chart_cis"].Tracks) != 1 {
		t.Errorf("the home of a newcomer: %v", got)
	}
	got := f.sections(user)
	has := map[string]bool{}
	for i := range 10 {
		has[fmt.Sprintf("К%d", i)] = true
	}
	deeper := got[KindMixDeeper].Tracks
	if len(deeper) != mixSize {
		t.Errorf("deeper has %d tracks", len(deeper))
	}
	for _, tr := range deeper {
		if has[tr.Title] {
			t.Errorf("deeper has %s, which the user knows", tr.Title)
		}
	}
	recall := got[KindMixRecall].Tracks
	if len(recall) != 8 { // 6 of each, 4 of an act at most
		t.Errorf("recall: %v", titles(recall))
	}
	for i, tr := range recall {
		if tr.Performer == "Кино" || i > 0 && tr.Performer == recall[i-1].Performer {
			t.Errorf("recall at %d: %s — %s", i, tr.Performer, tr.Title)
		}
	}
	rock := got[KindMixGenre+"rock"].Tracks
	own := 0
	for _, tr := range rock {
		if has[tr.Title] {
			own++
		}
	}
	if len(rock) != genreSize || own != 3 {
		t.Errorf("the mix of rock has %d tracks, %d of the user's", len(rock), own)
	}
	if a := got[KindNewAlbums].Albums; len(a) != 1 || a[0].Title != "Новый альбом" {
		t.Errorf("new albums: %v", a)
	}
	if _, ok := got[KindMixNew]; ok {
		t.Error("two songs made a mix of new releases")
	}
	if r := got[KindRecent]; len(r.Albums) != 1 || r.Albums[0].Title != "Группа крови" || len(r.Tracks) != 12 {
		t.Errorf("recent: %d albums, %d tracks", len(r.Albums), len(r.Tracks))
	}
	for _, kind := range []string{KindArtists, KindStations} {
		if a := got[kind].Artists; len(a) != 3 || a[0].Name != "Кино" {
			t.Errorf("%s: %d artists", kind, len(a))
		}
	}

	// The same day again: nothing is due. A day later the engine is down:
	// the lists stay, and are due again soon.
	calls := f.double.CallsOf("getSimilarSongs2")
	f.tick(ctx)
	if n := f.double.CallsOf("getSimilarSongs2") - calls; n != 0 {
		t.Errorf("%d radios were asked for again within the day", n)
	}
	f.at = f.at.Add(chartEvery + time.Minute)
	f.down(true)
	f.tick(ctx)
	again := f.sections(user)
	if len(again) != len(got) || !slices.Equal(titles(again[KindMixDeeper].Tracks), titles(deeper)) || !slices.Equal(titles(again[KindMixGenre+"rock"].Tracks), titles(rock)) {
		t.Errorf("with the engine down: %d sections of %d", len(again), len(got))
	}
	var next int64
	f.must(f.db.QueryRow("SELECT next_at FROM music_list_builds WHERE user_id = ?", user).Scan(&next))
	if next != f.at.Add(retryAfter).UnixMilli() {
		t.Errorf("due again at %v, now is %v", time.UnixMilli(next), f.at)
	}

	// The history is cleared: what was made of it goes at once.
	f.must(f.library.ClearHistory(ctx, user))
	if got := f.sections(user); len(got) != 1 {
		t.Errorf("after the history was cleared: %d sections", len(got))
	}
}

func TestRadio(t *testing.T) {
	const user, other = 101, 102
	f := setup(t, Charts{})
	ctx := context.Background()
	ids := f.add(one("Кино", "Кукушка"), one("Кино", "Звезда"), one("Би-2", "Варвара"), one("Никто", "Ничего"))
	var radio []engine.Song
	radio = append(radio, one("Земфира", "Кукушка"), one("Земфира", "Искала"), one("Земфира", "Хочешь"), one("Земфира", "ИСКАЛА (Live)"))
	for i := range 40 {
		radio = append(radio, one(fmt.Sprintf("Act %d", i), fmt.Sprintf("Song %d", i)))
	}
	f.double.Similar["s-КиноКукушка"] = radio
	f.double.Similar["ar-Би-2"] = radio
	get := func(user int64, kind SeedKind, id int64, limit int) ([]string, error) {
		t.Helper()
		tracks, err := f.Radio(ctx, user, kind, id, limit)
		return titles(tracks), err
	}

	got, err := get(user, SeedTrack, ids[0], 0)
	if err != nil || len(got) != RadioTracks || slices.Contains(got, "Кукушка") || got[0] != "Искала" || got[1] != "Song 0" || slices.Contains(got, "ИСКАЛА (Live)") {
		t.Errorf("a track: %v %v", got, err)
	}
	if got, err := get(user, SeedTrack, ids[0], 1000); err != nil || len(got) != 42 {
		t.Errorf("all there is: %d %v", len(got), err)
	}
	// The engine has nothing like the track, but like its artist.
	if got, err := get(user, SeedTrack, ids[2], 5); err != nil || len(got) != 5 {
		t.Errorf("a track by its artist: %v %v", got, err)
	}
	if got, err := get(user, SeedTrack, ids[3], 5); err != nil || len(got) != 0 {
		t.Errorf("nothing like it: %v %v", got, err)
	}
	artist := func(track int64) int64 {
		names, err := f.registry.Names(ctx, []int64{track})
		f.must(err)
		return names[track].ArtistID
	}
	if got, err := get(user, SeedArtist, artist(ids[2]), 5); err != nil || len(got) != 5 {
		t.Errorf("an artist: %v %v", got, err)
	}
	playlist, err := f.library.CreatePlaylist(ctx, user, "Mine", "", ids[:2])
	f.must(err)
	if got, err := get(user, SeedPlaylist, playlist, 5); err != nil || len(got) != 5 || slices.Contains(got, "Кукушка") {
		t.Errorf("a playlist: %v %v", got, err)
	}
	for name, seed := range map[string]struct {
		user int64
		kind SeedKind
		id   int64
	}{
		"an unknown track":      {user, SeedTrack, 1 << 40},
		"an unknown artist":     {user, SeedArtist, 1 << 40},
		"an unknown playlist":   {user, SeedPlaylist, 1 << 40},
		"a playlist of another": {other, SeedPlaylist, playlist},
	} {
		if _, err := get(seed.user, seed.kind, seed.id, 5); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.down(true)
	if _, err := get(user, SeedTrack, ids[0], 5); !errors.Is(err, registry.ErrUnavailable) {
		t.Errorf("the engine down: %v", err)
	}
}
