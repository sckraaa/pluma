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

package musicfiles

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/pkg/musicquery"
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

// TestRemove: a removed track loses its sound and its video at once and is
// found as removed; the others keep theirs; Restore undoes it; and a wrong
// id changes nothing.
func TestRemove(t *testing.T) {
	ctx := t.Context()
	if err := testMySQL.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", testMySQL.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	for id, title := range map[int64]string{1: "Звезда по имени Солнце", 2: "Группа крови"} {
		exec("INSERT INTO music_tracks (id, title, performer, duration, search_key, created_at, updated_at, identity_key, key_hash) VALUES (?, ?, 'Кино', 225, ?, 1, 1, ?, UNHEX(SHA2(?, 256)))",
			id, title, musicquery.SearchKey("Кино "+title), title, title)
		for kind, document := range map[string]int64{"yt": 100 * id, "clip": 100*id + 1} {
			path := Path(document)
			if kind == "clip" {
				path = ClipPath(document)
			}
			exec("INSERT INTO music_renditions (document_id, access_hash, track_id, kind, codec, path, size, state, ready_track_id, created_at, handed_at) VALUES (?, 1, ?, ?, 'x', ?, 10, 1, ?, 1, 1)",
				document, id, kind, path, id)
		}
		exec("INSERT INTO music_clips (track_id, state, video_id, checked_at) VALUES (?, 1, 'v', 1)", id)
	}
	find := func(words string) []Track {
		t.Helper()
		list, err := Find(ctx, db, words, 10)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	if list := find("kino zvezda"); len(list) != 1 || list[0].ID != 1 || list[0].Files != 2 || !list[0].RemovedAt.IsZero() || list[0].Seconds != 225 {
		t.Fatalf("found %+v", list)
	}
	if list := find("кино"); len(list) != 2 {
		t.Errorf("found %+v", list)
	}

	if _, err := Remove(ctx, db, []int64{1, 77}, time.Now()); err == nil {
		t.Fatal("a track that is not there is removed")
	}
	if list := find("звезда"); list[0].Files != 2 || !list[0].RemovedAt.IsZero() {
		t.Errorf("half of a removal that failed stayed: %+v", list)
	}

	paths, err := Remove(ctx, db, []int64{1}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(paths)
	if want := []string{ClipPath(101), Path(100)}; !slices.Equal(paths, want) {
		t.Errorf("the files %v, want %v", paths, want)
	}
	if list := find("звезда"); list[0].Files != 0 || list[0].RemovedAt.IsZero() {
		t.Errorf("after the removal: %+v", list)
	}
	if list := find("группа"); list[0].Files != 2 || !list[0].RemovedAt.IsZero() {
		t.Errorf("the other track: %+v", list)
	}
	store, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, document := range []int64{100, 101} {
		if f, err := store.File(ctx, document); err != nil || f == nil || f.Ready() {
			t.Errorf("document %d of the removed track: %+v, %v", document, f, err)
		}
	}
	if _, err := Remove(ctx, db, []int64{1}, time.Now()); err != nil {
		t.Errorf("removed twice: %v", err)
	}

	if err := Restore(ctx, db, []int64{1, 2}); err == nil {
		t.Error("a track that was not removed is restored")
	}
	if err := Restore(ctx, db, []int64{1}); err != nil {
		t.Fatal(err)
	}
	if list := find("звезда"); !list[0].RemovedAt.IsZero() {
		t.Errorf("after the restoration: %+v", list)
	}
}
