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
	"reflect"
	"strings"
	"testing"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
)

// catalogs are open catalogs of a few things; every search finds all of them,
// as a real one finds what is only like it.
type catalogs struct {
	songs    []clips.Video
	words    map[string][]clips.Line
	written  []clips.Words
	artists  []clips.Artist
	tracks   []clips.Track
	by       map[int64][]string
	pictures map[int64][]byte
	covers   map[int64][]byte
	preview  []byte
}

func (c *catalogs) Songs(context.Context, string) ([]clips.Video, error) { return c.songs, nil }

func (c *catalogs) SongWords(_ context.Context, id string) ([]clips.Line, error) {
	if l, ok := c.words[id]; ok {
		return l, nil
	}
	return nil, clips.ErrGone
}

func (c *catalogs) Written(context.Context, string) ([]clips.Words, error)  { return c.written, nil }
func (c *catalogs) Artists(context.Context, string) ([]clips.Artist, error) { return c.artists, nil }
func (c *catalogs) Tracks(context.Context, string) ([]clips.Track, error)   { return c.tracks, nil }

func (c *catalogs) Performers(_ context.Context, id int64) ([]string, error) { return c.by[id], nil }

func (c *catalogs) ArtistPicture(_ context.Context, id int64) ([]byte, error) {
	if p, ok := c.pictures[id]; ok {
		return p, nil
	}
	return nil, clips.ErrGone
}

func (c *catalogs) TrackPicture(_ context.Context, id int64) ([]byte, error) {
	if p, ok := c.covers[id]; ok {
		return p, nil
	}
	return nil, clips.ErrGone
}

func (c *catalogs) Preview(context.Context, string) ([]byte, error) { return c.preview, nil }

func timed(ms int32, texts ...string) []clips.Line {
	out := make([]clips.Line, len(texts))
	for i, t := range texts {
		out[i] = clips.Line{MS: ms + int32(i)*4000, Text: t}
	}
	return out
}

func texts(l *Lyrics) string {
	var out []string
	for _, line := range l.Lines {
		out = append(out, line.Text)
	}
	return strings.Join(out, "|")
}

// TestLyricsOfTheRecording: of a song released twice, with a guest and
// without, each has its own words; those of the other are never given, and
// words the engine found by the names come without times.
func TestLyricsOfTheRecording(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{
		song("with", "Группа", "Пиши", 262, "", ""),
		song("alone", "Группа", "Пиши", 235, "", ""),
		song("live", "Группа", "Пиши (Live)", 300, "", ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	if ids[0] == ids[1] {
		t.Fatal("two recordings are one track")
	}
	f.engine.Lyrics["live"] = &engine.Lyrics{Synced: true, Lines: []engine.LyricsLine{{StartMS: 1000, Text: "слова по названию"}}}
	f.r.UseCatalogs(&catalogs{
		songs: []clips.Video{
			{ID: "alone", Title: "Пиши", Artists: []string{"Группа"}, Seconds: 235},
			{ID: "with", Title: "Пиши (feat. Гость)", Artists: []string{"Группа"}, Seconds: 262},
		},
		words: map[string][]clips.Line{
			"alone": timed(10000, "первый куплет сольной", "второй куплет сольной"),
			"with":  timed(20000, "первый куплет общий", "куплет гостя на бите"),
		},
	})
	want := []struct {
		text   string
		start  int32
		synced bool
	}{
		{"первый куплет общий|куплет гостя на бите", 20000, true},
		{"первый куплет сольной|второй куплет сольной", 10000, true},
		{"слова по названию", 0, false},
	}
	for i, w := range want {
		l, _, err := f.r.Lyrics(ctx, ids[i])
		if err != nil || texts(l) != w.text || l.Synced != w.synced || l.Lines[0].TimeMS != w.start {
			t.Errorf("recording %d: %+v %v, want %+v", i, l, err, w)
		}
	}
	// What was kept before by the names alone is not given again.
	if _, err := f.db.Exec("UPDATE music_lyrics SET source = 0, words = '[{\"t\":1,\"s\":\"чужое\"}]' WHERE track_id = ?", ids[0]); err != nil {
		t.Fatal(err)
	}
	if l, _, err := f.r.Lyrics(ctx, ids[0]); err != nil || texts(l) != want[0].text {
		t.Errorf("words kept before: %+v %v", l, err)
	}
}

// TestCredits: everybody a track is by, and the picture of an artist who is
// one of several of the name.
func TestCredits(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Macan", "Дуэт", 200, "", ""), song("s2", "Тёзка", "Одна", 180, "", "")})
	if err != nil {
		t.Fatal(err)
	}
	c := &catalogs{
		tracks:   []clips.Track{{ID: 7, Title: "Дуэт", Artist: "Macan", ArtistID: 70, Seconds: 201}},
		by:       map[int64][]string{7: {"MACAN", "Полка", "ПОЛКА"}},
		artists:  []clips.Artist{{ID: 1, Name: "Тёзка", Fans: 90}, {ID: 2, Name: "Тёзка", Fans: 80}, {ID: 3, Name: "Похожий", Fans: 1 << 20}},
		pictures: map[int64][]byte{70: jpegOf(t, 48), 1: jpegOf(t, 48), 3: jpegOf(t, 48)},
	}
	f.r.UseCatalogs(c)
	for _, id := range ids {
		if asked, err := f.r.learnCredits(ctx, id); !asked || err != nil {
			t.Fatalf("track %d: %v %v", id, asked, err)
		}
	}
	list, err := f.r.Tracks(ctx, ids)
	if err != nil || list[0].Performer != "Macan, Полка" || list[1].Performer != "Тёзка" {
		t.Fatalf("performers %q, %q, %v", list[0].Performer, list[1].Performer, err)
	}
	if again, err := f.r.learnCredits(ctx, ids[0]); again || err != nil {
		t.Errorf("asked again: %v %v", again, err)
	}
	if img, err := f.r.artistPicture(ctx, list[0].ArtistID); err != nil || !reflect.DeepEqual(img, c.pictures[70]) {
		t.Errorf("the picture of an artist with the track: %d bytes, %v", len(img), err)
	}
	if img, err := f.r.artistPicture(ctx, list[1].ArtistID); err == nil {
		t.Errorf("a picture of one of two of the name: %d bytes", len(img))
	}
}

// TestUpload: a remix somebody uploaded is a track with the middle of the
// picture of its video for a cover.
func TestUpload(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	f.r.UseCatalogs(&catalogs{preview: jpegOf(t, 64)})
	v := clips.Video{ID: "abcdefghijk", Title: "Группа крови (remix)", Artists: []string{"DJ"}, Seconds: 190}
	id, err := f.r.RegisterUpload(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := f.r.RegisterUpload(ctx, v); err != nil || again != id {
		t.Errorf("again: %d %v, want %d", again, err, id)
	}
	list, err := f.r.Tracks(ctx, []int64{id})
	if err != nil || len(list) != 1 || list[0].Performer != "DJ" || list[0].ArtistID != 0 {
		t.Fatalf("%+v %v", list, err)
	}
	f.r.EnsureCovers(ctx, []*Cover{list[0].Cover}, coverTimeout)
	if len(list[0].Cover.Photo) == 0 {
		t.Error("no cover")
	}
	if eids, err := f.r.TrackEngineIDs(ctx, id); err != nil || len(eids) != 1 || eids[0] != UploadPrefix+v.ID {
		t.Errorf("ids %v %v", eids, err)
	}
}

// TestAlbumPicture: an album the engine has no picture of gets that of the
// same recording in the open catalog, and none of another one.
func TestAlbumPicture(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{song("s1", "Тест", "Одна", 180, "Альбом", "a1"), song("s2", "Тест", "Другая", 200, "Второй", "a2")})
	if err != nil {
		t.Fatal(err)
	}
	c := &catalogs{
		tracks: []clips.Track{{ID: 7, Title: "Одна", Artist: "Тест", Seconds: 181}, {ID: 8, Title: "Другая (Live)", Artist: "Тест", Seconds: 200}},
		covers: map[int64][]byte{7: jpegOf(t, 48), 8: jpegOf(t, 48)},
	}
	f.r.UseCatalogs(c)
	list, err := f.r.Tracks(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	if img, err := f.r.albumPicture(ctx, list[0].AlbumID); err != nil || !reflect.DeepEqual(img, c.covers[7]) {
		t.Errorf("the same recording: %d bytes, %v", len(img), err)
	}
	if img, err := f.r.albumPicture(ctx, list[1].AlbumID); err == nil {
		t.Errorf("a picture of another recording: %d bytes", len(img))
	}
}

// TestListed: a track of a moved list costs the engine nothing until it is
// played, and is the one the engine then finds; its album has the picture of
// the open catalog.
func TestListed(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	c := &catalogs{
		tracks: []clips.Track{{ID: 7, Title: "Одна", Artist: "Тест", Seconds: 181, Album: "Альбом"}},
		covers: map[int64][]byte{7: jpegOf(t, 48)},
	}
	f.r.UseCatalogs(c)
	id, err := f.r.RegisterListed(ctx, c.tracks[0])
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	if again, err := f.r.RegisterListed(ctx, c.tracks[0]); err != nil || again != id {
		t.Errorf("again: %d %v, want %d", again, err, id)
	}
	list, err := f.r.Tracks(ctx, []int64{id})
	if err != nil || len(list) != 1 || list[0].AlbumID == 0 || list[0].ArtistID == 0 || list[0].Duration != 181 {
		t.Fatalf("%+v %v", list, err)
	}
	f.r.EnsureCovers(ctx, []*Cover{list[0].Cover}, coverTimeout)
	if len(list[0].Cover.Photo) == 0 {
		t.Error("no cover")
	}
	if n := f.engine.CallsOf("search3") + f.engine.CallsOf("getCoverArt"); n != 0 {
		t.Errorf("the engine was asked %d times", n)
	}
	s := song("s1", "Тест", "Одна", 180, "Альбом", "a1")
	f.engine.Lock()
	f.engine.Search["Тест Одна"] = engine.SearchResult{Songs: []engine.Song{s}}
	f.engine.Unlock()
	if ids, err := f.r.TrackEngineIDs(ctx, id); err != nil || len(ids) != 1 || ids[0] != "s1" {
		t.Errorf("ids %v %v", ids, err)
	}
	if n := f.engine.CallsOf("search3"); n != 1 {
		t.Errorf("%d searches", n)
	}
	if _, err := f.r.TrackEngineIDs(ctx, id); err != nil || f.engine.CallsOf("search3") != 1 {
		t.Errorf("searched again: %v", err)
	}
}
