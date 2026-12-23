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
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/search"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

const listener = 101

// searchStand is the methods over MySQL, a Redis of its own and the double
// of the engine, which knows the songs of Кино.
type searchStand struct {
	*fixture
	engine *enginetest.Engine
	redis  *miniredis.Miniredis
}

func song(id, artist, title, album string, duration int32) engine.Song {
	return engine.Song{ID: id, Title: title, Artist: artist, ArtistID: "ar-" + artist, Album: album, AlbumID: "al-" + album, Duration: duration}
}

func newSearchStand(t *testing.T, wait time.Duration) *searchStand {
	t.Helper()
	f := setup(t)
	e := enginetest.New()
	t.Cleanup(e.Close)
	c := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef0123456789abcdef", Slots: 4, Queue: 16, Timeout: 5 * time.Second}
	e.User, e.Password = c.User, c.Password
	client, err := engine.New(c)
	f.must(err)
	mr := miniredis.RunT(t)
	reg := registry.New(f.db, client, noPhotos{})
	f.svc.Registry = reg
	f.svc.Search = search.New(client, reg, kv.NewStore(kv.KvConf{cache.NodeConf{
		RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType, DisableIdentity: true},
		Weight:    100,
	}}), wait)
	// The engine finds nothing by Latin letters, as the real one did
	// (music-prototype eval, class "translit").
	e.Search["кино группа крови"] = engine.SearchResult{
		Songs: []engine.Song{
			song("s1", "Кино", "Группа крови (Live)", "Концерт", 300),
			song("s2", "Кино", "Группа крови", "Группа крови", 286),
			song("s3", "Кино", "Кукушка", "Чёрный альбом", 399),
			song("s4", "Кавер Бэнд", "Группа крови (Cover)", "", 280),
		},
		Albums:  []engine.Album{{ID: "al-Группа крови", Name: "Группа крови", Artist: "Кино", ArtistID: "ar-Кино", SongCount: 11, Year: 1988}},
		Artists: []engine.Artist{{ID: "ar-Кино", Name: "Кино"}},
	}
	return &searchStand{fixture: f, engine: e, redis: mr}
}

// find is a page of a search of the listener.
func (s *searchStand) find(q string, filter *mtproto.PlumaMusicFilter, offset string, limit int32) (*mtproto.PlumaMusic_Items, error) {
	return s.as(listener).PlumaMusicSearch(&mtproto.TLPlumaMusicSearch{Q: q, Filter: filter, Offset: offset, Limit: limit})
}

func (s *searchStand) found(q string, filter *mtproto.PlumaMusicFilter, offset string, limit int32) *mtproto.PlumaMusic_Items {
	s.t.Helper()
	r, err := s.find(q, filter, offset, limit)
	if err != nil {
		s.t.Fatalf("%q: %v", q, err)
	}
	for _, t := range r.GetTracks() {
		if t.GetId() == 0 {
			s.t.Errorf("%q: a track without an id: %v", q, t)
		}
	}
	return r
}

func titles(r *mtproto.PlumaMusic_Items) []string {
	var out []string
	for _, t := range r.GetTracks() {
		out = append(out, t.GetTitle())
	}
	return out
}

func (s *searchStand) fault(f enginetest.Fault) {
	s.engine.Lock()
	defer s.engine.Unlock()
	s.engine.Faults["search3"] = f
}

var (
	allKinds      = mtproto.MakeTLPlumaMusicFilterAll(nil).To_PlumaMusicFilter()
	onlyTracks    = mtproto.MakeTLPlumaMusicFilterTracks(nil).To_PlumaMusicFilter()
	onlyAlbums    = mtproto.MakeTLPlumaMusicFilterAlbums(nil).To_PlumaMusicFilter()
	onlyArtists   = mtproto.MakeTLPlumaMusicFilterArtists(nil).To_PlumaMusicFilter()
	onlyPlaylists = mtproto.MakeTLPlumaMusicFilterPlaylists(nil).To_PlumaMusicFilter()
)

// TestSearch: a query in Latin letters is found in Cyrillic, ranked, every
// row in the registry; the tabs and the pages of one answer ask the engine
// once.
func TestSearch(t *testing.T) {
	s := newSearchStand(t, 5*time.Second)
	r := s.found("kino gruppa krovi", allKinds, "", 0)
	if got, want := fmt.Sprint(titles(r)), "[Группа крови Группа крови (Live) Кукушка Группа крови (Cover)]"; got != want {
		t.Errorf("tracks %s, want %s", got, want)
	}
	if len(r.GetAlbums()) != 1 || r.GetAlbums()[0].GetTracksCount() != 11 || r.GetAlbums()[0].GetYear().GetValue() != 1988 ||
		len(r.GetArtists()) != 1 || r.GetArtists()[0].GetName() != "Кино" || r.GetCount() != 6 || r.GetNextOffset() != nil {
		t.Errorf("the rest: %v", r)
	}
	if t0 := r.GetTracks()[0]; t0.GetAlbumId().GetValue() != r.GetAlbums()[0].GetId() || t0.GetArtistId().GetValue() != r.GetArtists()[0].GetId() {
		t.Errorf("the track is of another album or artist: %v", t0)
	}
	calls := s.engine.CallsOf("search3")
	if calls != 2 {
		t.Errorf("%d searches of the engine, want 2 (as typed, in Cyrillic)", calls)
	}

	first := s.found("Kino,  GRUPPA krovi!", onlyTracks, "", 3)
	last := s.found("kino gruppa krovi", onlyTracks, first.GetNextOffset().GetValue(), 3)
	if len(first.GetTracks()) != 3 || first.GetCount() != 4 || len(first.GetAlbums()) != 0 ||
		!slices.Equal(trackIDs(last.GetTracks()), trackIDs(r.GetTracks())[3:]) || last.GetNextOffset() != nil {
		t.Errorf("pages: %v, then %v", first, last)
	}
	if beyond := s.found("kino gruppa krovi", onlyTracks, "100", 3); len(beyond.GetTracks()) != 0 || beyond.GetNextOffset() != nil {
		t.Errorf("past the end: %v", beyond)
	}
	if r := s.found("kino gruppa krovi", onlyAlbums, "", 0); len(r.GetAlbums()) != 1 || r.GetCount() != 1 {
		t.Errorf("albums: %v", r)
	}
	if r := s.found("kino gruppa krovi", onlyArtists, "", 0); len(r.GetArtists()) != 1 || r.GetCount() != 1 {
		t.Errorf("artists: %v", r)
	}
	// The other query of the same text shares the rows of the engine, not
	// the answer.
	s.found("кино группа крови", allKinds, "", 0)
	if n := s.engine.CallsOf("search3"); n != calls {
		t.Errorf("%d more searches of the engine for the tabs and the pages", n-calls)
	}
	for _, key := range s.redis.Keys() {
		if ttl := s.redis.TTL(key); ttl <= 0 || ttl > musicquery.CacheTTL {
			t.Errorf("%s is kept %v", key, ttl)
		}
	}

	if r := s.found("?!", allKinds, "", 0); r.GetCount() != 0 {
		t.Errorf("a query without a word: %v", r)
	}
	for name, c := range map[string]struct {
		filter *mtproto.PlumaMusicFilter
		offset string
		want   error
	}{
		"no filter":         {nil, "", mtproto.ErrInputRequestInvalid},
		"a broken offset":   {allKinds, "x", mtproto.ErrOffsetInvalid},
		"a negative offset": {allKinds, "-3", mtproto.ErrOffsetInvalid},
		"a huge offset":     {allKinds, "2147483647", mtproto.ErrOffsetInvalid},
	} {
		if _, err := s.find("кино", c.filter, c.offset, 0); !mtproto.StatusErrEqual(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

// TestSearchOwnFirst: what the caller saved goes first when it is what was
// asked for, not when it only came along; it is found though the engine did
// not name it; another user's order is not changed.
func TestSearchOwnFirst(t *testing.T) {
	s := newSearchStand(t, 5*time.Second)
	ids := map[string]int64{}
	for _, track := range s.found("кино группа крови", onlyTracks, "", 0).GetTracks() {
		ids[track.GetTitle()] = track.GetId()
	}
	more, err := s.svc.Registry.RegisterSongs(context.Background(), []engine.Song{song("s9", "Кино", "Группа крови (Remix)", "", 250)})
	s.must(err)
	me := s.as(listener)
	for _, id := range []int64{ids["Кукушка"], ids["Группа крови (Live)"], more[0]} {
		_, err := me.PlumaMusicSaveToLibrary(&mtproto.TLPlumaMusicSaveToLibrary{Item: item("track", id)})
		s.must(err)
	}
	r := s.found("кино группа крови", onlyTracks, "", 0)
	got := titles(r)
	if len(got) != 5 || !slices.Contains(got[:2], "Группа крови (Live)") || !slices.Contains(got[:2], "Группа крови (Remix)") ||
		got[2] != "Группа крови" || got[3] != "Кукушка" {
		t.Errorf("tracks %q", got)
	}
	he, err := s.as(listener + 1).PlumaMusicSearch(&mtproto.TLPlumaMusicSearch{Q: "кино группа крови", Filter: onlyTracks})
	s.must(err)
	if titles(he)[0] != "Группа крови" {
		t.Errorf("another user: %q", titles(he))
	}

	// Playlists: the caller's alone, without the engine.
	for _, title := range []string{"Лучшее: Кино", "Кино и дорога", "Сон"} {
		_, err := me.PlumaMusicCreatePlaylist(&mtproto.TLPlumaMusicCreatePlaylist{Title: title})
		s.must(err)
	}
	calls := s.engine.CallsOf("search3")
	lists := s.found("kino", onlyPlaylists, "", 0).GetPlaylists()
	if len(lists) != 2 || lists[0].GetTitle() != "Кино и дорога" || lists[1].GetTitle() != "Лучшее: Кино" || s.engine.CallsOf("search3") != calls {
		t.Errorf("playlists: %v", lists)
	}
	if he, err = s.as(listener + 1).PlumaMusicSearch(&mtproto.TLPlumaMusicSearch{Q: "kino", Filter: onlyPlaylists}); err != nil || he.GetCount() != 0 {
		t.Errorf("playlists of another user: %v, %v", he, err)
	}
}

// uploads is YouTube finding uploads of a song by a line of its words, which
// are written down when lines is not empty.
type uploads struct {
	titles []string
	lines  []string
}

func (u uploads) Uploads(context.Context, string) ([]clips.Video, error) {
	var list []clips.Video
	for i, title := range u.titles {
		list = append(list, clips.Video{ID: "upload" + strconv.Itoa(i), Title: title, Seconds: 180})
	}
	return list, nil
}

func (uploads) Videos(context.Context, string) ([]clips.Video, error) { return nil, nil }

func (u uploads) Written(context.Context, string) ([]clips.Words, error) {
	var w clips.Words
	for _, l := range u.lines {
		w.Lines = append(w.Lines, clips.Line{MS: -1, Text: l})
	}
	return []clips.Words{w}, nil
}

// TestSearchTitledByLine: a line of a song brings that song though somebody
// has called an upload by the line; an upload alone, whose words nobody
// wrote down, does not move the song that is called so.
func TestSearchTitledByLine(t *testing.T) {
	const line = "ночь темна дорога длинна"
	for name, c := range map[string]struct {
		lines []string
		want  string
	}{
		"written down": {[]string{"Ночь темна, дорога длинна,", "а я иду"}, "Династия"},
		"not written":  {nil, "Ночь темна дорога длинна"},
	} {
		s := newSearchStand(t, 5*time.Second)
		s.engine.Search[line] = engine.SearchResult{Songs: []engine.Song{song("u1", "Кто-то", "Ночь темна дорога длинна", "", 180)}}
		s.engine.Search["Дуэт Династия"] = engine.SearchResult{Songs: []engine.Song{song("d1", "Дуэт", "Династия", "Династия", 180)}}
		s.svc.Search.UseOutside(uploads{titles: []string{"Дуэт - Династия", "Дуэт - Династия (текст)", "Дуэт — Династия (lyrics)"}, lines: c.lines})
		if got := titles(s.found(line, onlyTracks, "", 0)); len(got) == 0 || got[0] != c.want {
			t.Errorf("%s: %q, want %q first", name, got, c.want)
		}
	}
}

// TestSearchWithoutEngine: a failing engine leaves what is known, whatever
// the script it is asked in, and nothing of it is kept for later; Redis down
// changes nothing.
func TestSearchWithoutEngine(t *testing.T) {
	s := newSearchStand(t, 5*time.Second)
	s.fault(enginetest.FaultHTTP)
	if _, err := s.find("кино группа крови", allKinds, "", 0); !mtproto.StatusErrEqual(err, mtproto.ErrMusicUnavailable) {
		t.Errorf("nothing known: %v", err)
	}
	if n := s.engine.CallsOf("search3"); n != 2 {
		t.Errorf("%d calls of a failing engine for the two spellings of a search, want 2", n)
	}
	_, err := s.svc.Registry.RegisterSongs(context.Background(), []engine.Song{song("s2", "Кино", "Группа крови", "Группа крови", 286)})
	s.must(err)
	r := s.found("gruppa krovi", allKinds, "", 0)
	if len(r.GetTracks()) != 1 || len(r.GetAlbums()) != 1 {
		t.Errorf("known: %v", r)
	}
	if keys := s.redis.Keys(); len(keys) != 0 {
		t.Errorf("kept without the engine: %v", keys)
	}
	_, err = s.as(listener).PlumaMusicCreatePlaylist(&mtproto.TLPlumaMusicCreatePlaylist{Title: "Утро"})
	s.must(err)
	if r := s.found("утро", allKinds, "", 0); len(r.GetPlaylists()) != 1 || r.GetCount() != 1 {
		t.Errorf("a playlist: %v", r)
	}

	s.fault(enginetest.FaultNone)
	s.redis.Close()
	start := time.Now()
	if r := s.found("кино группа крови", onlyTracks, "", 0); r.GetCount() != 4 || time.Since(start) > 3*time.Second {
		t.Errorf("the engine back, Redis down: %v in %v", r, time.Since(start))
	}
}

// TestSearchSlowEngine: the wait ends with what is known; the search goes
// on, and the next one has its rows.
func TestSearchSlowEngine(t *testing.T) {
	s := newSearchStand(t, 200*time.Millisecond)
	_, err := s.svc.Registry.RegisterSongs(context.Background(), []engine.Song{song("s2", "Кино", "Группа крови", "Группа крови", 286)})
	s.must(err)
	s.engine.Lock()
	s.engine.Delay["search3"] = 700 * time.Millisecond
	s.engine.Unlock()
	start := time.Now()
	if r := s.found("кино группа крови", onlyTracks, "", 0); r.GetCount() != 1 {
		t.Errorf("while the engine is slow: %v", r)
	}
	if d := time.Since(start); d > 600*time.Millisecond {
		t.Errorf("waited %v", d)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(s.redis.Keys()) < 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if r := s.found("кино группа крови", onlyTracks, "", 0); r.GetCount() != 4 {
		t.Errorf("after the engine answered: %v", r)
	}
	if n := s.engine.CallsOf("search3"); n != 2 {
		t.Errorf("%d searches of the engine for the two spellings, want 2", n)
	}
}

// TestUnavailableEverywhere: a track the source has no recording of is
// marked in every list a client gets it in (task 135).
func TestUnavailableEverywhere(t *testing.T) {
	s := newSearchStand(t, 5*time.Second)
	r := s.found("кино группа крови", allKinds, "", 0)
	track, album, artist := r.GetTracks()[0], r.GetAlbums()[0], r.GetArtists()[0]
	s.engine.Lock()
	s.engine.Albums["al-Группа крови"] = &engine.Album{ID: "al-Группа крови", Name: "Группа крови", Artist: "Кино",
		Songs: []engine.Song{song("s2", "Кино", "Группа крови", "Группа крови", 286)}}
	s.engine.Artists["ar-Кино"] = &engine.Artist{ID: "ar-Кино", Name: "Кино"}
	s.engine.TopSongs["Кино"] = []engine.Song{song("s2", "Кино", "Группа крови", "Группа крови", 286)}
	s.engine.Unlock()
	me := s.as(listener)
	_, err := me.PlumaMusicSaveToLibrary(&mtproto.TLPlumaMusicSaveToLibrary{Item: item("track", track.GetId())})
	s.must(err)
	p, err := me.PlumaMusicCreatePlaylist(&mtproto.TLPlumaMusicCreatePlaylist{Title: "x", Tracks: []int64{track.GetId()}})
	s.must(err)
	s.play(track.GetId())
	if _, err := s.db.Exec("INSERT INTO music_unavailable_tracks (track_id, since, checked_at) VALUES (?, 1, 1)", track.GetId()); err != nil {
		t.Fatal(err)
	}

	lists := map[string][]*mtproto.PlumaMusicTrack{"search": s.found("кино группа крови", onlyTracks, "", 0).GetTracks()}
	tracks, err := me.PlumaMusicGetTracks(&mtproto.TLPlumaMusicGetTracks{Id: []int64{track.GetId()}})
	s.must(err)
	lists["getTracks"] = tracks.GetDatas()
	library, err := me.PlumaMusicGetLibrary(&mtproto.TLPlumaMusicGetLibrary{Filter: onlyTracks})
	s.must(err)
	lists["the library"] = library.GetTracks()
	playlist, err := me.PlumaMusicGetPlaylist(&mtproto.TLPlumaMusicGetPlaylist{
		Playlist: mtproto.MakeTLInputPlumaMusicPlaylist(&mtproto.InputPlumaMusicPlaylist{Id: p.GetId(), AccessHash: p.GetAccessHash()}).To_InputPlumaMusicPlaylist()})
	s.must(err)
	lists["a playlist"] = playlist.GetTracks()
	history, err := me.PlumaMusicGetHistory(&mtproto.TLPlumaMusicGetHistory{})
	s.must(err)
	lists["the history"] = history.GetTracks()
	full, err := me.PlumaMusicGetAlbum(&mtproto.TLPlumaMusicGetAlbum{Id: album.GetId()})
	s.must(err)
	lists["the album"] = full.GetTracks()
	top, err := me.PlumaMusicGetArtist(&mtproto.TLPlumaMusicGetArtist{Id: artist.GetId()})
	s.must(err)
	lists["the artist"] = top.GetTopTracks()
	for name, list := range lists {
		i := slices.IndexFunc(list, func(t *mtproto.PlumaMusicTrack) bool { return t.GetId() == track.GetId() })
		if i < 0 {
			t.Errorf("%s has no track %d", name, track.GetId())
			continue
		}
		if !list[i].GetUnavailable() {
			t.Errorf("%s does not mark the track", name)
		}
		for j, other := range list {
			if j != i && other.GetUnavailable() {
				t.Errorf("%s marks %q", name, other.GetTitle())
			}
		}
	}
}
