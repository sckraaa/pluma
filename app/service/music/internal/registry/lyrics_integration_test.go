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
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
)

// TestLyrics: the words are asked for once and then answered from MySQL, the
// engine up or not; "none" is asked again after a day, words without times
// after a month, and a "none" the engine had no time for is not kept.
func TestLyrics(t *testing.T) {
	const budget = 200 * time.Millisecond
	f := setup(t, func(c *engine.Config) { c.LyricsBudget = budget })
	f.r.lyricsAgain = time.Millisecond
	at := time.UnixMilli(1_800_000_000_000)
	f.r.now = func() time.Time { return at }
	ctx := context.Background()
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{
		song("synced", "Кино", "Группа крови", 236, "", ""),
		song("plain", "Кино", "Кукушка", 399, "", ""),
		song("none", "Кино", "Звезда", 200, "", ""),
		song("late", "Кино", "Пачка сигарет", 200, "", ""),
		song("down", "Кино", "Муравейник", 200, "", ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	synced, plain, none, late, down := ids[0], ids[1], ids[2], ids[3], ids[4]
	f.engine.Lyrics["synced"] = &engine.Lyrics{Synced: true, Lines: []engine.LyricsLine{{Text: " "}, {StartMS: 1000, Text: "one "}, {StartMS: 2000}, {StartMS: 3000, Text: "two"}, {StartMS: 4000}}}
	f.engine.Lyrics["plain"] = &engine.Lyrics{Lines: []engine.LyricsLine{{Text: "one"}}}
	get := func(name string, id int64, want *Lyrics) {
		t.Helper()
		got, found, err := f.r.Lyrics(ctx, id)
		if err != nil || !found || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v %v %v, want %+v", name, got, found, err, want)
		}
	}
	wantSynced := &Lyrics{Synced: true, Lines: []LyricsLine{{1000, "one"}, {2000, ""}, {3000, "two"}}}
	wantPlain := &Lyrics{Lines: []LyricsLine{{0, "one"}}}
	calls := func() int { return f.engine.CallsOf("getLyricsBySongId") }

	for range 2 {
		get("synced", synced, wantSynced)
		get("plain", plain, wantPlain)
		get("none", none, &Lyrics{})
	}
	if n := calls(); n != 3 {
		t.Errorf("%d asks of three tracks", n)
	}
	if _, found, err := f.r.Lyrics(ctx, 1<<60); found || err != nil {
		t.Errorf("an unknown track: %v %v", found, err)
	}

	// The track says that its words are known.
	tracks, err := f.r.Tracks(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, true, false, false, false} {
		if tracks[i].HasLyrics != want {
			t.Errorf("track %d: has lyrics %v, want %v", i, tracks[i].HasLyrics, want)
		}
	}

	// Undecided: asked twice, answered "none", not kept.
	f.engine.Lock()
	f.engine.Delay["getLyricsBySongId"] = budget
	f.engine.Unlock()
	before := calls()
	get("late", late, &Lyrics{})
	if n := calls() - before; n != 2 {
		t.Errorf("%d asks of an undecided track, want 2", n)
	}
	f.engine.Lock()
	f.engine.Delay["getLyricsBySongId"] = 0
	f.engine.Lyrics["late"] = &engine.Lyrics{Lines: []engine.LyricsLine{{Text: "found"}}}
	f.engine.Lyrics["none"] = f.engine.Lyrics["late"]
	delete(f.engine.Lyrics, "plain")
	f.engine.Unlock()
	get("late, asked again", late, &Lyrics{Lines: []LyricsLine{{0, "found"}}})
	get("none within the day", none, &Lyrics{})
	at = at.Add(lyricsNoneTTL)
	get("none a day later", none, &Lyrics{Lines: []LyricsLine{{0, "found"}}})

	// The words known are not given up for a "none", nor for an engine that
	// is down.
	at = at.Add(lyricsPlainTTL)
	get("plain, the source has it no more", plain, wantPlain)
	at = at.Add(lyricsPlainTTL)
	f.engine.Lock()
	f.engine.Faults["getLyricsBySongId"] = enginetest.FaultHTTP
	f.engine.Unlock()
	get("synced, the engine down", synced, wantSynced)
	get("plain, the engine down", plain, wantPlain)
	if _, found, err := f.r.Lyrics(ctx, down); !found || !errors.Is(err, ErrUnavailable) {
		t.Errorf("never asked, the engine down: %v %v", found, err)
	}
}

// TestNames: the genre of a track is that of its album, known once the
// album was read.
func TestNames(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	s := song("s1", "Кино", "Группа крови", 236, "Группа крови", "al1")
	ids, err := f.r.RegisterSongs(ctx, []engine.Song{s})
	if err != nil {
		t.Fatal(err)
	}
	f.engine.Albums["al1"] = &engine.Album{ID: "al1", Name: "Группа крови", Artist: "Кино", Genre: "Rock", Songs: []engine.Song{s}}
	n, err := f.r.Names(ctx, append(ids, 1<<60))
	if err != nil || len(n) != 1 || n[ids[0]].Genre != "" || n[ids[0]].AlbumRead || n[ids[0]].Performer != "Кино" {
		t.Fatalf("before the album was read: %+v %v", n[ids[0]], err)
	}
	if _, _, err := f.r.AlbumFull(ctx, n[ids[0]].AlbumID); err != nil {
		t.Fatal(err)
	}
	if n, err = f.r.Names(ctx, ids); err != nil || n[ids[0]].Genre != "Rock" || !n[ids[0]].AlbumRead {
		t.Errorf("after: %+v %v", n[ids[0]], err)
	}
}
