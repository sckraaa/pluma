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
	"slices"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/pkg/testinfra"
)

// play adds listens of a track by a user that began ago.
func (f *fixture) play(user, track int64, ago ...time.Duration) {
	f.t.Helper()
	for _, a := range ago {
		if ok, err := f.RecordPlay(context.Background(), Play{UserID: user, TrackID: track, StartedAt: f.at.Add(-a), Played: time.Minute}); err != nil || !ok {
			f.t.Fatal(ok, err)
		}
	}
}

func (f *fixture) personal(user int64) map[string][]int64 {
	f.t.Helper()
	lists, err := f.Lists(context.Background(), Personal, user)
	f.must(err)
	out := map[string][]int64{}
	for name, l := range lists {
		out[name] = l.Items
	}
	return out
}

func TestCharts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	long := make([]int64, 2500)
	for i := range long {
		long[i] = int64(len(long) - i)
	}
	f.must(f.SaveList(ctx, Chart, "cis", long))
	f.at = f.at.Add(time.Hour)
	f.must(f.SaveList(ctx, Chart, "cis", long[:2100]))
	f.must(f.SaveList(ctx, Chart, "pluma", nil))
	f.must(f.SaveList(ctx, CountryChart, "kz", []int64{3, 1}))
	lists, err := f.Lists(ctx, Chart, 0)
	f.must(err)
	if len(lists) != 2 || !slices.Equal(lists["cis"].Items, long[:2100]) || !lists["cis"].UpdatedAt.Equal(f.at) || len(lists["pluma"].Items) != 0 {
		t.Errorf("the charts: %d lists, cis of %d at %v", len(lists), len(lists["cis"].Items), lists["cis"].UpdatedAt)
	}
	if n := f.count("SELECT COUNT(*) FROM music_list_items"); n != 2102 {
		t.Errorf("%d places are kept, want 2102", n)
	}
}

// The lists of a user are due when they have none or old ones, and only of
// one who is active; those made of what was removed since are not written.
func TestPersonalLists(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.play(alice, 1, time.Hour, 2*time.Hour)
	f.play(bob, 1, 100*24*time.Hour)
	active := f.at.Add(-30 * 24 * time.Hour)
	due := func(want ...int64) {
		t.Helper()
		if got, err := f.DueLists(ctx, f.at, active, 10); err != nil || !slices.Equal(got, want) {
			t.Errorf("due: %v %v, want %v", got, err, want)
		}
	}
	due(alice)
	f.must(f.Save(ctx, bob, Track, 2))
	due(alice, bob)

	next := f.at.Add(24 * time.Hour)
	f.must(f.SavePersonalLists(ctx, alice, PersonalLists{ReadAt: f.at, Next: next, Lists: []List{{Name: "a", Items: []int64{1, 2}}, {Name: "b", Items: []int64{3}}, {Name: "c", Items: []int64{4}}}}))
	due(bob)
	f.must(f.SavePersonalLists(ctx, alice, PersonalLists{ReadAt: f.at, Next: next, Lists: []List{{Name: "a", Items: []int64{5}}}, Keep: []string{"b", "z"}}))
	if got := f.personal(alice); len(got) != 2 || !slices.Equal(got["a"], []int64{5}) || !slices.Equal(got["b"], []int64{3}) {
		t.Errorf("one written, one kept, one gone: %v", got)
	}
	if n := f.count("SELECT COUNT(*) FROM music_list_items"); n != 2 {
		t.Errorf("%d items are kept, want 2", n)
	}
	f.at = next
	active = f.at.Add(-30 * 24 * time.Hour)
	due(bob, alice)

	// Cleared while the lists were being made.
	read := f.at
	f.at = f.at.Add(time.Second)
	f.must(f.Save(ctx, alice, Track, 3))
	f.must(f.ClearHistory(ctx, alice))
	if got := f.personal(alice); len(got) != 0 {
		t.Errorf("after the history was cleared: %v", got)
	}
	f.must(f.SavePersonalLists(ctx, alice, PersonalLists{ReadAt: read, Next: f.at, Lists: []List{{Name: "a", Items: []int64{1}}}}))
	if got := f.personal(alice); len(got) != 0 {
		t.Errorf("made of the cleared history: %v", got)
	}
	due(alice, bob)

	// Deleted while they were being made.
	f.at = f.at.Add(time.Second)
	f.must(f.SavePersonalLists(ctx, bob, PersonalLists{ReadAt: f.at, Next: f.at, Lists: []List{{Name: "a", Items: []int64{1}}}}))
	f.must(f.DeleteUser(ctx, bob))
	f.must(f.SavePersonalLists(ctx, bob, PersonalLists{ReadAt: f.at, Next: f.at, Lists: []List{{Name: "a", Items: []int64{1}}}}))
	for _, table := range []string{"music_lists", "music_list_items", "music_list_builds"} {
		if n := f.count("SELECT COUNT(*) FROM " + table); n != 0 {
			t.Errorf("%d rows of %s are left", n, table)
		}
	}
}

func TestWhatWasHeard(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.exec("UPDATE music_tracks SET artist_id = id DIV 4 + 1 WHERE id < 12") // 1-3: 1, 4-7: 2, 8-11: 3, 12: none
	f.play(alice, 1, time.Hour)
	f.play(alice, 5, 2*time.Hour, 3*time.Hour)
	f.play(alice, 12, 30*time.Minute)
	f.play(alice, 9, 50*24*time.Hour)
	played, err := f.PlayedTracks(ctx, alice, 3)
	f.must(err)
	if len(played) != 3 || played[0].TrackID != 12 || played[1].TrackID != 1 || played[2].TrackID != 5 || played[2].Plays != 2 || !played[2].LastAt.Equal(f.at.Add(-2*time.Hour)) {
		t.Errorf("played: %+v", played)
	}
	if ids, err := f.TopArtists(ctx, alice, f.at.Add(-24*time.Hour), 10); err != nil || !slices.Equal(ids, []int64{2, 1}) {
		t.Errorf("artists: %v %v", ids, err)
	}

	// The chart of Pluma: different users, not plays.
	f.play(alice, 2, 4*time.Hour, 5*time.Hour, 6*time.Hour)
	f.play(bob, 1, time.Hour)
	f.play(bob, 5, time.Hour)
	f.play(bob, 9, time.Hour)
	f.play(103, 1, time.Hour)
	since := f.at.Add(-30 * 24 * time.Hour)
	for listeners, want := range map[int][]int64{2: {1, 5}, 3: {1}, 4: nil} {
		if ids, err := f.MostHeard(ctx, since, listeners, 10); err != nil || !slices.Equal(ids, want) {
			t.Errorf("heard by %d: %v %v, want %v", listeners, ids, err, want)
		}
	}

	hers := f.create(alice, "Hers", 3, 4)
	if ids, err := f.OwnPlaylistTracks(ctx, alice, 10); err != nil || len(ids) != 2 {
		t.Errorf("the tracks of her playlists: %v %v", ids, err)
	}
	for user, want := range map[int64]bool{alice: true, bob: false} {
		if has, err := f.HasPlaylist(ctx, user, hers.ID); err != nil || has != want {
			t.Errorf("the playlist of alice in the library of %d: %v %v", user, has, err)
		}
	}
}

// The migration of the lists runs again without a change: the migrate
// service runs every file on each start.
func TestListsMigrationRunsAgain(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.must(f.SaveList(ctx, Chart, "cis", []int64{1, 2}))
	f.exec("UPDATE music_albums SET genre = 'Rock' WHERE id = 1")
	path, err := testinfra.SchemaFile("migrate-20261222-music-138.sql")
	f.must(err)
	f.must(testMySQL.ApplySQLFile(ctx, path))
	if n := f.count("SELECT COUNT(*) FROM music_list_items") + f.count("SELECT COUNT(*) FROM music_albums WHERE genre = 'Rock'"); n != 3 {
		t.Errorf("%d rows are left, want 3", n)
	}
}
