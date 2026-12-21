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
	"slices"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
	media_client "github.com/teamgram/teamgram-server/app/service/media/client"
	"github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/testinfra"
)

// savedMusic is the music of the profile of the user u in a test.
type savedMusic struct {
	t *testing.T
	c *UserCore
	u int64
}

func newSavedMusic(t *testing.T, first string) savedMusic {
	t.Helper()
	u, _ := newUser(t, first)
	return savedMusic{t: t, c: userCore(t), u: u}
}

// call sends user.saveMusic and returns its answer; after 0 is no after_id.
func (m savedMusic) call(id, after int64, unsave bool) bool {
	m.t.Helper()
	r, err := m.c.UserSaveMusic(&user.TLUserSaveMusic{UserId: m.u, Id: id, AfterId: mtproto.MakeFlagsInt64(after), Unsave: unsave})
	if err != nil {
		m.t.Fatalf("saveMusic %d after %d (unsave %v): %v", id, after, unsave, err)
	}
	return mtproto.FromBool(r)
}

func (m savedMusic) save(id, after int64) {
	m.t.Helper()
	if !m.call(id, after, false) {
		m.t.Fatalf("save %d after %d answered false", id, after)
	}
}

func (m savedMusic) unsave(id int64) {
	m.t.Helper()
	if !m.call(id, 0, true) {
		m.t.Fatalf("unsave %d answered false", id)
	}
}

// want checks the list, the top first, and that the first track of the
// account is its first, 0 for an empty list.
func (m savedMusic) want(what string, ids ...int64) {
	m.t.Helper()
	r, err := m.c.UserGetSavedMusicIdList(&user.TLUserGetSavedMusicIdList{UserId: m.u})
	if err != nil {
		m.t.Fatal(err)
	}
	if got := r.GetDatas(); got == nil || !slices.Equal(got, ids) {
		m.t.Fatalf("%s: saved music %v, want %v", what, got, ids)
	}
	var first, want int64
	if err = itRaw.QueryRow("SELECT saved_music_id FROM users WHERE id = ?", m.u).Scan(&first); err != nil {
		m.t.Fatal(err)
	}
	if len(ids) > 0 {
		want = ids[0]
	}
	if first != want {
		m.t.Fatalf("%s: users.saved_music_id %d, want %d", what, first, want)
	}
}

// pushes counts the updateUser about the account that its devices got.
func (m savedMusic) pushes() int {
	m.t.Helper()
	n := 0
	for _, p := range seqPushes(m.t, m.u) {
		if p.update.GetPredicateName() == mtproto.Predicate_updateUser {
			if p.update.GetUserId() != m.u || p.users != 1 {
				m.t.Fatalf("updateUser about %d with %d users", p.update.GetUserId(), p.users)
			}
			n++
		}
	}
	return n
}

// The music of a profile (task 131): a saved track goes to the top, also
// one that was saved before or was taken off; a track taken off leaves the
// list; the first track of the account follows the list. Each change is one
// updateUser with seq for every device, and a call that changes nothing
// pushes nothing.
func TestSavedMusic(t *testing.T) {
	m := newSavedMusic(t, "Anna")
	other := newSavedMusic(t, "Boris")
	other.save(11, 0)
	other.save(77, 0)

	m.want("a new account")
	for _, id := range []int64{11, 12, 13} {
		m.save(id, 0)
	}
	m.want("three saved", 13, 12, 11)
	if n := m.pushes(); n != 3 {
		t.Fatalf("%d pushes of updateUser, want 3", n)
	}

	m.unsave(12)
	m.want("the middle one taken off", 13, 11)
	m.unsave(13)
	m.want("the first one taken off", 11)
	m.unsave(11)
	m.want("the last one taken off")
	if n := m.pushes(); n != 6 {
		t.Fatalf("%d pushes of updateUser, want 6", n)
	}

	// Taken off and saved again: at the top, not where it was.
	m.save(12, 0)
	m.save(11, 0)
	m.save(13, 0)
	m.want("saved again", 13, 11, 12)
	// A saved track that is saved again moves to the top.
	m.save(12, 0)
	m.want("moved to the top", 12, 13, 11)

	// What changes nothing: the top track saved, a track that is not saved
	// taken off, twice each.
	before := m.pushes()
	for range 2 {
		m.save(12, 0)
		m.unsave(99)
	}
	m.want("nothing changed", 12, 13, 11)
	if n := m.pushes(); n != before {
		t.Fatalf("%d pushes for calls that change nothing", n-before)
	}

	other.want("the other account", 77, 11)
	if n := other.pushes(); n != 2 {
		t.Fatalf("%d pushes of updateUser for the other account, want 2", n)
	}
	if _, err := m.c.UserSaveMusic(&user.TLUserSaveMusic{UserId: m.u}); err == nil {
		t.Fatal("user.saveMusic took the document 0")
	}
}

// after_id puts a track right after another one of the list, whether the
// track was saved or not, and the first track of the account changes only
// when the first of the list does. after_id that is not in the list, or is
// the track itself, is answered with false and changes nothing.
func TestSavedMusicAfter(t *testing.T) {
	m := newSavedMusic(t, "Anna")
	for _, id := range []int64{1, 2, 3, 4} {
		m.save(id, 0)
	}
	m.want("saved", 4, 3, 2, 1)

	m.save(1, 3)
	m.want("up", 4, 3, 1, 2)
	m.save(4, 2)
	m.want("the first one to the end", 3, 1, 2, 4)
	m.save(5, 3)
	m.want("a new one after the first", 3, 5, 1, 2, 4)
	m.unsave(5)
	m.save(5, 4)
	m.want("one taken off, back at the end", 3, 1, 2, 4, 5)
	m.save(2, 0)
	m.want("to the top after a renumbering", 2, 3, 1, 4, 5)

	before := m.pushes()
	m.save(3, 2) // where it is
	if m.call(1, 99, false) || m.call(6, 99, false) || m.call(1, 1, false) || m.call(1, 6, false) {
		t.Fatal("after_id that is not a track of the list was taken")
	}
	m.want("nothing changed", 2, 3, 1, 4, 5)
	if n := m.pushes(); n != before {
		t.Fatalf("%d pushes for calls that change nothing", n-before)
	}
	// after_id means nothing when a track is taken off.
	if !m.call(4, 99, true) {
		t.Fatal("unsave with after_id answered false")
	}
	m.want("taken off", 2, 3, 1, 5)

	// Many tracks put between the same two.
	for id := int64(100); id < 180; id++ {
		m.save(id, 2)
	}
	r, err := m.c.UserGetSavedMusicIdList(&user.TLUserGetSavedMusicIdList{UserId: m.u})
	if err != nil {
		t.Fatal(err)
	}
	got := r.GetDatas()
	if len(got) != 84 || got[0] != 2 || got[1] != 179 || got[80] != 100 || !slices.Equal(got[81:], []int64{3, 1, 5}) {
		t.Fatalf("after 80 tracks put after the first: %v", got)
	}
	var live, distinct int
	if err = itRaw.QueryRow("SELECT COUNT(*), COUNT(DISTINCT order2) FROM user_saved_music WHERE user_id = ? AND deleted = 0", m.u).Scan(&live, &distinct); err != nil {
		t.Fatal(err)
	}
	if live != 84 || distinct != 84 {
		t.Fatalf("%d rows with %d orders", live, distinct)
	}
}

// musicMedia answers media.getDocument with a document of the id asked
// for: there is no media server.
type musicMedia struct {
	media_client.MediaClient
}

func (musicMedia) MediaGetDocument(_ context.Context, in *media.TLMediaGetDocument) (*mtproto.Document, error) {
	return mtproto.MakeTLDocument(&mtproto.Document{Id: in.GetId()}).To_Document(), nil
}

// A change of the music drops the cached account: the next read has the
// new first track, which userFull.saved_music shows.
func TestSavedMusicCache(t *testing.T) {
	d := *itSvc.Dao
	d.MediaClient = musicMedia{}
	s := *itSvc
	s.Dao = &d
	m := newSavedMusic(t, "Anna")
	m.c = New(context.Background(), &s)
	first := func() int64 {
		t.Helper()
		me, err := m.c.UserGetImmutableUser(&user.TLUserGetImmutableUser{Id: m.u})
		if err != nil {
			t.Fatal(err)
		}
		return me.GetUser().GetSavedMusic().GetId()
	}
	for _, step := range []struct {
		what string
		do   func()
		want int64
	}{
		{"nothing saved", func() {}, 0},
		{"one saved", func() { m.save(21, 0) }, 21},
		{"another saved", func() { m.save(22, 0) }, 22},
		{"the first moved down", func() { m.save(22, 21) }, 21},
		{"the second taken off", func() { m.unsave(22) }, 21},
		{"the list emptied", func() { m.unsave(21) }, 0},
	} {
		step.do()
		if got := first(); got != step.want {
			t.Fatalf("%s: the first track of the cached account is %d, want %d", step.what, got, step.want)
		}
	}
}

const savedMusicMigration = "migrate-20261221-saved-music-order.sql"

// TestSavedMusicMigration: a track of the list with the order 0 gets the
// order of its last change, the first track of an account becomes the first
// of its list, and running the migration again changes nothing.
func TestSavedMusicMigration(t *testing.T) {
	ctx := t.Context()
	a, _ := newUser(t, "Anna")   // a track saved again kept the order 0
	b, _ := newUser(t, "Boris")  // the first track is not the first of the list
	c, _ := newUser(t, "Clara")  // the first track was taken off, the list is empty
	d, _ := newUser(t, "Dmitri") // nothing to repair
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := itRaw.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	const row = "INSERT INTO user_saved_music (user_id, saved_music_id, order2, deleted, updated_at) VALUES (?, ?, ?, ?, FROM_UNIXTIME(?))"
	const day = int64(1700000000)
	exec(row, a, 1, (day+1000)<<32, 0, day+1000)
	exec(row, a, 2, (day+2000)<<32, 0, day+2000)
	exec(row, a, 3, 0, 0, day+3000)
	exec(row, a, 4, 0, 1, day+4000)
	exec("UPDATE users SET saved_music_id = 3 WHERE id = ?", a)
	exec(row, b, 1, 5, 0, day)
	exec(row, b, 2, 9, 0, day)
	exec("UPDATE users SET saved_music_id = 1 WHERE id = ?", b)
	exec(row, c, 1, 0, 1, day)
	exec("UPDATE users SET saved_music_id = 1 WHERE id = ?", c)
	exec(row, d, 1, 7, 0, day)
	exec("UPDATE users SET saved_music_id = 1 WHERE id = ?", d)

	path, err := testinfra.SchemaFile(savedMusicMigration)
	if err != nil {
		t.Fatal(err)
	}
	for run := range 2 {
		if err = itDB.ApplySQLFile(ctx, path); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		for _, w := range []struct {
			user int64
			ids  []int64
		}{{a, []int64{3, 2, 1}}, {b, []int64{2, 1}}, {c, nil}, {d, []int64{1}}} {
			got, err := itSvc.Dao.SavedMusicIdList(ctx, w.user)
			if err != nil {
				t.Fatal(err)
			}
			var first, want int64
			if err = itRaw.QueryRow("SELECT saved_music_id FROM users WHERE id = ?", w.user).Scan(&first); err != nil {
				t.Fatal(err)
			}
			if len(w.ids) > 0 {
				want = w.ids[0]
			}
			if !slices.Equal(got, w.ids) || first != want {
				t.Errorf("run %d, user %d: list %v, first %d; want %v", run, w.user, got, first, w.ids)
			}
		}
		if n := count(t, "SELECT COUNT(*) FROM user_saved_music WHERE user_id = ? AND saved_music_id = 3 AND order2 = ?", a, (day+3000)<<32); n != 1 {
			t.Errorf("run %d: the track saved again has another order", run)
		}
		if n := count(t, "SELECT COUNT(*) FROM user_saved_music WHERE user_id = ? AND saved_music_id = 4 AND deleted = 1 AND order2 = 0", a); n != 1 {
			t.Errorf("run %d: the track taken off was changed", run)
		}
	}
}
