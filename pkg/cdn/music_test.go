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

package cdn

import (
	"bytes"
	"net/http"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
)

func TestHotFiles(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	h := newHotFiles(2, 2, time.Hour)
	for i, c := range []struct {
		id, user int64
		after    time.Duration
		hot      bool
	}{
		{1, 10, 0, false},
		{1, 10, time.Minute, false}, // the same listener again
		{1, 11, 0, true},
		{1, 12, 0, true},
		{2, 10, 0, false}, // another file
		{1, 10, 2 * time.Hour, false},
		{1, 11, 30 * time.Minute, true},
		{3, 10, 0, false}, // the file 2 is forgotten for it
		{2, 11, 0, false},
	} {
		now = now.Add(c.after)
		if got := h.heard(c.id, c.user, now); got != c.hot {
			t.Errorf("%d: file %d, user %d: %v, want %v", i, c.id, c.user, got, c.hot)
		}
	}
	if len(h.byID) != 2 || h.order.Len() != 2 {
		t.Errorf("%d files remembered, want 2", len(h.byID))
	}
}

// TestRedirectMusic: a music file is prepared and redirected once several
// people listened to it, apart from a document, and only while music is
// within its share of the budget.
func TestRedirectMusic(t *testing.T) {
	e := newHomeEnv(t)
	const id = 77
	key := FileKey{Kind: KindMusic, Id: id}
	// The files are found by the location, a document's.
	e.files.add(docKey(id), refFile())
	e.files.add(key, refFile())
	ask := func(user int64, want string) *mtproto.Upload_File {
		t.Helper()
		f, result := e.home.RedirectMusic(e.ctx, testKey, user, testAddr, id, 0)
		if result != want || (f != nil) != (want == ResultRedirect) {
			t.Fatalf("user %d: %s, %v; want %s", user, result, f, want)
		}
		return f
	}
	ask(1, ResultCold)
	if f, err := e.store.Get(e.ctx, key); f != nil || err != nil {
		t.Fatalf("a file heard once has a row: %+v, %v", f, err)
	}
	ask(2, ResultNotReady)
	f, err := e.store.Get(e.ctx, key)
	if err != nil || f == nil {
		t.Fatalf("no row: %v", err)
	}
	if r, err := e.store.Replica(e.ctx, f.RowId, TargetHomeOrigin); err != nil || r == nil || r.Priority != PriorityMusic {
		t.Fatalf("the preparation: %+v, %v", r, err)
	}
	e.prepareAll()
	if r := ask(1, ResultRedirect); r.GetDcId() != testDc || len(r.GetFileHashes()) == 0 {
		t.Errorf("the redirect: %+v", r)
	}
	if doc, err := e.store.Get(e.ctx, docKey(id)); doc != nil || err != nil {
		t.Errorf("a row of a document: %+v, %v", doc, err)
	}

	// Its client falls back: the key goes home.
	if !e.home.ServedHomeMusic(testKey, id) {
		t.Error("no fallback seen")
	}
	ask(1, ResultAvoided)
	e.clock.add(e.set.AvoidTTL)
	e.healthy(true)
	ask(1, ResultRedirect)

	over := false
	e.home.musicOver = func(dc int32) bool { return over && dc == testDc }
	ask(1, ResultRedirect)
	over = true
	ask(1, ResultBudget)
	// A document is not held to the share of music.
	e.files.add(docKey(5), refFile())
	if _, result := e.home.Redirect(e.ctx, testKey, testAddr, docLoc(5), 0); result != ResultNotReady {
		t.Errorf("a document: %s", result)
	}

	set := testSettings(t)
	set.Kinds = []FileKind{KindDocument}
	off := newHomeEnvWith(t, set)
	for user := range int64(3) {
		if f, result := off.home.RedirectMusic(off.ctx, testKey, user, testAddr, id, 0); f != nil || result != "" {
			t.Errorf("music off: %s, %v", result, f)
		}
	}
}

// TestPreparerMusicGone: the preparation of a music file that left its cache
// is dropped, no failure for the operator.
func TestPreparerMusicGone(t *testing.T) {
	e := newPrepEnv(t)
	key := FileKey{Kind: KindMusic, Id: 8}
	f := e.queue(key, refFile(), TargetHomeOrigin)
	e.reader.gone = map[FileKey]bool{docKey(8): true}
	if !e.preparer(HomeOrigin{}).Next(e.ctx) {
		t.Fatal("nothing claimed")
	}
	if r, err := e.store.Replica(e.ctx, f.RowId, TargetHomeOrigin); r != nil || err != nil {
		t.Fatalf("the preparation: %+v, %v; want none", r, err)
	}
	if len(e.ready) != 1 || e.ready[0] != key {
		t.Errorf("the cached state is not dropped: %v", e.ready)
	}
}

// TestOriginMusic: the origin serves a prepared music file and counts its
// bytes as music too; one that left its cache is a 404, not a cut
// connection.
func TestOriginMusic(t *testing.T) {
	e := newOriginEnv(t, testSettings(t))
	music := &usageCounts{}
	e.origin.music = music
	data := refFile()
	e.reader.add(docKey(3), data)
	song := prepared(t, e.store, FileKey{Kind: KindMusic, Id: 3}, data)
	doc := e.file(docKey(4), data)

	a, body := e.do(http.MethodGet, ObjectPath(doc.Secrets.Token), nil)
	if a.StatusCode != http.StatusOK || len(body) != len(data) {
		t.Fatalf("the document: %d, %d bytes", a.StatusCode, len(body))
	}
	a, body = e.do(http.MethodGet, ObjectPath(song.Secrets.Token), nil)
	if a.StatusCode != http.StatusOK {
		t.Fatalf("the song: %d", a.StatusCode)
	}
	if err := DecryptAt(song.Secrets.Key, song.Secrets.IV, 0, body); err != nil || !bytes.Equal(body, data) {
		t.Fatalf("not the bytes of the song: %v", err)
	}
	n := int64(len(data))
	if got := e.usage.settled(testDc, 2*n); got != 2*n {
		t.Errorf("%d bytes in all, want %d", got, 2*n)
	}
	if got := music.settled(testDc, n); got != n {
		t.Errorf("%d bytes of music, want %d", got, n)
	}
	e.reader.mu.Lock()
	e.reader.gone = map[FileKey]bool{docKey(3): true}
	e.reader.mu.Unlock()
	if a, _ = e.do(http.MethodGet, ObjectPath(song.Secrets.Token), nil); a.StatusCode != http.StatusNotFound {
		t.Errorf("a song that is gone: %d", a.StatusCode)
	}
}

// TestMusicUsage: music has its share of the budget of a delivery, and its
// redirects count in both.
func TestMusicUsage(t *testing.T) {
	set := testSettings(t)
	set.MusicShare = 40
	set.Deliveries[0].MonthlyBytes = 1000
	store := NewMemStore()
	c := redirectCounts{all: NewUsage(store, set.Deliveries), music: NewMusicUsage(store, set)}
	now := time.Now()
	c.Redirected(1, &File{RowId: 1, Key: docKey(1), Size: 500}, testDc, now)
	c.Redirected(1, &File{RowId: 2, Key: FileKey{Kind: KindMusic, Id: 2}, Size: 399}, testDc, now)
	if c.music.OverBudget(testDc) || c.all.OverBudget(testDc) {
		t.Error("over the budget early")
	}
	c.music.CountOrigin(testDc, 1)
	if !c.music.OverBudget(testDc) || c.all.OverBudget(testDc) {
		t.Errorf("music %v, all %v; want only music over", c.music.OverBudget(testDc), c.all.OverBudget(testDc))
	}
	if err := c.music.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if u, err := store.MusicUsage(t.Context(), testDc, UsageMonth(now)); err != nil || u.OriginBytes != 1 || u.EdgeBytesEst != 399 {
		t.Errorf("stored: %+v, %v", u, err)
	}
	if u, err := store.Usage(t.Context(), testDc, UsageMonth(now)); err != nil || u.EdgeBytesEst != 0 {
		t.Errorf("music written into the whole: %+v, %v", u, err)
	}
}
