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

package renditions

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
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

// ids gives ids of documents as idgen does: never the same twice, not even
// to two processes.
var nextID atomic.Int64

type ids struct{}

func (ids) NextId(context.Context) (int64, error) { return 1<<60 + nextID.Add(1), nil }

// noPhotos stores no covers.
type noPhotos struct{}

func (noPhotos) UploadPhoto(context.Context, []byte) ([]byte, error) {
	return nil, errors.New("no covers here")
}

// clock is a time the tests move by hand.
type clock struct{ ahead atomic.Int64 }

func (c *clock) now() time.Time      { return time.Now().Add(time.Duration(c.ahead.Load())) }
func (c *clock) add(d time.Duration) { c.ahead.Add(int64(d)) }

type env struct {
	t      *testing.T
	db     *sql.DB
	engine *enginetest.Engine
	reg    *registry.Registry
	clock  *clock
	dir    string
	client *engine.Client
}

const fileSize = 6000 // of the recordings' "sound"; the file is a little larger

func newEnv(t *testing.T, mod func(*engine.Config)) *env {
	t.Helper()
	if err := testMySQL.Reset(t.Context()); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", testMySQL.DSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := enginetest.New()
	t.Cleanup(e.Close)
	c := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef0123456789abcdef", Slots: 4, Queue: 16, StreamQueue: 64, Timeout: 5 * time.Second}
	if mod != nil {
		mod(&c)
	}
	e.User, e.Password = c.User, c.Password
	client, err := engine.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, db: db, engine: e, reg: registry.New(db, client, noPhotos{}), clock: &clock{}, dir: t.TempDir(), client: client}
}

// files opens the cache as a process of the service does, stopped at the
// end of the test.
func (e *env) files(mod func(*Config)) *Files {
	e.t.Helper()
	c := Config{Dir: e.dir, MaxBytes: 1 << 30, MinFreeBytes: 0, MaxFileBytes: 1 << 20, Wait: 10 * time.Second}
	if mod != nil {
		mod(&c)
	}
	f, err := New(c, e.db, e.client, e.reg, ids{})
	if err != nil {
		e.t.Fatal(err)
	}
	f.now = e.clock.now
	f.timing.lease, f.timing.renew, f.timing.poll = 3*time.Second, 300*time.Millisecond, 20*time.Millisecond
	f.timing.secondLook = 20 * time.Millisecond
	e.t.Cleanup(f.Stop)
	return f
}

// track registers the song of the engine's id s<n>, with a recording when
// rec is true.
func (e *env) track(n int, rec bool) int64 {
	e.t.Helper()
	song := engine.Song{ID: fmt.Sprintf("s%d", n), Title: fmt.Sprintf("Song %d", n), Artist: "Artist", Duration: 200}
	got, err := e.reg.RegisterSongs(e.t.Context(), []engine.Song{song})
	if err != nil {
		e.t.Fatal(err)
	}
	if rec {
		e.record(n, &enginetest.Recording{Data: recording(n)})
	}
	return got[0]
}

func recording(n int) []byte { return enginetest.M4A(200, fileSize, byte(n)) }

func (e *env) record(n int, r *enginetest.Recording) {
	e.engine.Lock()
	defer e.engine.Unlock()
	if r == nil {
		delete(e.engine.Recordings, fmt.Sprintf("s%d", n))
		return
	}
	e.engine.Recordings[fmt.Sprintf("s%d", n)] = r
}

func (e *env) fault(f enginetest.Fault) {
	e.engine.Lock()
	defer e.engine.Unlock()
	e.engine.Faults["stream"] = f
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(query, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	return n
}

func (e *env) must(r *Rendition, err error) *Rendition {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

func (e *env) path(r *Rendition) string {
	return filepath.Join(e.dir, filepath.FromSlash(musicfiles.Path(r.DocumentID)))
}

func (e *env) unavailable(trackID int64) bool {
	e.t.Helper()
	list, err := e.reg.Tracks(e.t.Context(), []int64{trackID})
	if err != nil || len(list) != 1 {
		e.t.Fatalf("track %d: %v %v", trackID, list, err)
	}
	return list[0].Unavailable
}

// eventually waits for ok.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
	}
}

// TestFetchOnce: a track is fetched whole and without a Range at the first
// request, once for all the requests alongside, and handed out as the same
// document from then on.
func TestFetchOnce(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	id := e.track(1, true)
	hold := make(chan struct{})
	e.record(1, &enginetest.Recording{Data: recording(1), Hold: hold})

	const listeners = 20
	got := make([]*Rendition, listeners)
	errs := make([]error, listeners)
	var wg sync.WaitGroup
	for i := range listeners {
		wg.Go(func() { got[i], errs[i] = f.Get(t.Context(), id) })
	}
	eventually(t, "the source asked", func() bool { return e.engine.CallsOf("stream") > 0 })
	time.Sleep(50 * time.Millisecond)
	close(hold)
	wg.Wait()
	for i := range listeners {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if got[i].DocumentID != got[0].DocumentID || got[i].AccessHash != got[0].AccessHash {
			t.Fatalf("two documents of one fetch: %+v, %+v", got[i], got[0])
		}
	}
	r := got[0]
	data, err := os.ReadFile(e.path(r))
	if err != nil || !bytes.Equal(data, recording(1)) || r.Size != int64(len(data)) || r.Duration != 200 {
		t.Fatalf("%d bytes, %v; %+v", len(data), err, r)
	}
	e.clock.add(time.Hour)
	if again := e.must(f.Get(t.Context(), id)); again.DocumentID != r.DocumentID {
		t.Errorf("another document from the cache: %d, %d", again.DocumentID, r.DocumentID)
	}
	if n := e.engine.CallsOf("stream"); n != 1 || e.engine.Ranged != 0 {
		t.Errorf("%d streams, %d with a Range; want one, none", n, e.engine.Ranged)
	}
	if n := e.count("SELECT COUNT(*) FROM music_fetches"); n != 0 {
		t.Errorf("%d leases left", n)
	}
	// What bff reads of the file.
	store, err := musicfiles.NewStore(e.db)
	if err != nil {
		t.Fatal(err)
	}
	mf, err := store.File(t.Context(), r.DocumentID)
	if err != nil || mf == nil || !mf.Ready() || mf.Size != r.Size || mf.AccessHash != r.AccessHash || mf.Path != musicfiles.Path(r.DocumentID) {
		t.Errorf("the file for bff: %+v, %v", mf, err)
	}
	if track, err := store.TrackOfDocument(t.Context(), r.DocumentID); err != nil || track != id {
		t.Errorf("the track of the document: %d, %v; want %d", track, err, id)
	}
	if track, err := store.TrackOfDocument(t.Context(), 12345); err != nil || track != 0 {
		t.Errorf("the track of another document: %d, %v", track, err)
	}
	if other, err := store.File(t.Context(), 12345); err != nil || other != nil {
		t.Errorf("another document: %+v, %v", other, err)
	}
}

// TestPreparing: a source slower than the wait gives ErrPreparing at once
// to everyone who waited, and the one fetch goes on for the next request.
func TestPreparing(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(func(c *Config) { c.Wait = 100 * time.Millisecond })
	id := e.track(1, false)
	hold := make(chan struct{})
	e.record(1, &enginetest.Recording{Data: recording(1), Hold: hold})
	for range 3 {
		start := time.Now()
		if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrPreparing) {
			t.Fatalf("%v, want ErrPreparing", err)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Fatalf("waited %v", d)
		}
	}
	// A request that is given up does not end the fetch either.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.Get(ctx, id); err == nil {
		t.Fatal("a file from a source that gave none")
	}
	close(hold)
	eventually(t, "the file is there", func() bool {
		r, err := f.ready(t.Context(), id)
		return err == nil && r != nil
	})
	e.must(f.Get(t.Context(), id))
	if n := e.engine.CallsOf("stream"); n != 1 {
		t.Errorf("%d streams, want one", n)
	}
}

// TestTwoProcesses: two processes of the service fetch a track once, the
// second waiting for the file of the first.
func TestTwoProcesses(t *testing.T) {
	e := newEnv(t, nil)
	a, b := e.files(nil), e.files(nil)
	id := e.track(1, false)
	hold := make(chan struct{})
	e.record(1, &enginetest.Recording{Data: recording(1), Hold: hold})
	var ra, rb *Rendition
	var ea, eb error
	var wg sync.WaitGroup
	wg.Go(func() { ra, ea = a.Get(t.Context(), id) })
	eventually(t, "the first asked", func() bool { return e.engine.CallsOf("stream") == 1 })
	wg.Go(func() { rb, eb = b.Get(t.Context(), id) })
	time.Sleep(4 * time.Second) // longer than a lease: the first renews it
	close(hold)
	wg.Wait()
	if ea != nil || eb != nil || ra.DocumentID != rb.DocumentID {
		t.Fatalf("%+v %v, %+v %v", ra, ea, rb, eb)
	}
	if n := e.engine.CallsOf("stream"); n != 1 {
		t.Errorf("%d streams, want one", n)
	}
}

// TestRestart: a process that stops lets go of the track and leaves no part
// of a file; one that was killed holds it only until its lease runs out.
func TestRestart(t *testing.T) {
	e := newEnv(t, nil)
	a := e.files(func(c *Config) { c.Wait = 50 * time.Millisecond })
	id := e.track(1, false)
	e.record(1, &enginetest.Recording{Data: recording(1), Hold: make(chan struct{})})
	if _, err := a.Get(t.Context(), id); !errors.Is(err, ErrPreparing) {
		t.Fatal(err)
	}
	eventually(t, "the source asked", func() bool { return e.engine.CallsOf("stream") == 1 })
	a.Stop()
	if n := e.count("SELECT COUNT(*) FROM music_fetches"); n != 0 {
		t.Fatalf("%d leases after a stop", n)
	}
	if parts, err := os.ReadDir(a.tmp()); err != nil || len(parts) != 0 {
		t.Fatalf("parts after a stop: %v %v", parts, err)
	}
	if _, err := a.Get(t.Context(), id); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a stopped cache: %v", err)
	}

	e.record(1, &enginetest.Recording{Data: recording(1)})
	if _, err := e.db.Exec("INSERT INTO music_fetches (track_id, kind, owner, lease_until, started_at) VALUES (?, 'yt', 'killed', ?, 0)",
		id, time.Now().Add(time.Second).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	e.must(e.files(nil).Get(t.Context(), id))
	if d := time.Since(start); d < 500*time.Millisecond {
		t.Errorf("the lease of another process taken after %v", d)
	}
}

// TestGone: a track the source has no recording of, while it plays another,
// is marked and not asked for again within a day; then it is, and the mark
// goes with the first recording.
func TestGone(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	works, gone := e.track(1, true), e.track(2, false)
	e.must(f.Get(t.Context(), works))
	if _, err := f.Get(t.Context(), gone); !errors.Is(err, ErrGone) {
		t.Fatalf("%v, want ErrGone", err)
	}
	if !e.unavailable(gone) || e.unavailable(works) {
		t.Error("the marks of the tracks are wrong")
	}
	asked := e.engine.CallsOf("stream")
	if _, err := f.Get(t.Context(), gone); !errors.Is(err, ErrGone) {
		t.Fatalf("the second time: %v", err)
	}
	if n := e.engine.CallsOf("stream"); n != asked {
		t.Errorf("the source asked again within a day")
	}

	e.record(2, &enginetest.Recording{Data: recording(2)})
	e.clock.add(Recheck + time.Minute)
	e.must(f.Get(t.Context(), gone))
	if e.unavailable(gone) {
		t.Error("still marked with a file")
	}
}

// TestRecheck: the daily look clears the mark of a track the source has
// again without fetching it, and keeps that of one it has not.
func TestRecheck(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	works, back, gone := e.track(1, true), e.track(2, false), e.track(3, false)
	e.must(f.Get(t.Context(), works))
	for _, id := range []int64{back, gone} {
		if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrGone) {
			t.Fatal(err)
		}
	}
	e.record(2, &enginetest.Recording{Data: recording(2)})
	f.sweep(t.Context())
	if !e.unavailable(back) {
		t.Fatal("looked for again within a day")
	}
	e.clock.add(Recheck + time.Minute)
	e.fault(enginetest.FaultBlocked)
	f.sweep(t.Context())
	if !e.unavailable(back) {
		t.Fatal("unmarked by a source that does not answer")
	}
	e.fault(enginetest.FaultNone)
	f.sweep(t.Context())
	if e.unavailable(back) || !e.unavailable(gone) {
		t.Errorf("back %v, gone %v", e.unavailable(back), e.unavailable(gone))
	}
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE track_id = ?", back); n != 0 {
		t.Error("the recheck fetched the file")
	}
	asked := e.engine.CallsOf("stream")
	f.sweep(t.Context())
	if n := e.engine.CallsOf("stream"); n != asked {
		t.Error("asked again before a day passed")
	}
}

// TestNotGone: what only looks like a track that is gone marks none.
func TestNotGone(t *testing.T) {
	t.Run("no source for a moment", func(t *testing.T) {
		e := newEnv(t, nil)
		f := e.files(nil)
		id := e.track(1, false)
		e.record(1, &enginetest.Recording{Data: recording(1), Fails: 1})
		e.must(f.Get(t.Context(), id))
	})
	t.Run("no source for a moment by an id found anew", func(t *testing.T) {
		e := newEnv(t, nil)
		f := e.files(nil)
		played, id := e.track(1, true), e.track(2, false)
		e.must(f.Get(t.Context(), played))
		e.engine.Lock()
		e.engine.Search["Artist Song 2"] = engine.SearchResult{Songs: []engine.Song{{ID: "new", Title: "Song 2", Artist: "Artist", Duration: 201}}}
		e.engine.Recordings["new"] = &enginetest.Recording{Data: recording(2), Fails: 1}
		e.engine.Unlock()
		e.must(f.Get(t.Context(), id))
		if e.unavailable(id) {
			t.Error("marked by one refusal")
		}
	})
	t.Run("a source that has nothing at all", func(t *testing.T) {
		e := newEnv(t, nil)
		f := e.files(nil)
		played, id := e.track(1, true), e.track(2, false)
		e.must(f.Get(t.Context(), played))
		e.record(1, nil)
		e.clock.add(time.Hour)
		if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("%v, want ErrUnavailable", err)
		}
		if e.unavailable(id) {
			t.Error("marked while the source plays nothing")
		}
		// The track fetched before plays again: now the word counts.
		e.record(1, &enginetest.Recording{Data: recording(1)})
		if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrGone) || !e.unavailable(id) {
			t.Fatalf("%v, want ErrGone and the mark", err)
		}
	})
	t.Run("a source that went away a moment after a recording", func(t *testing.T) {
		e := newEnv(t, nil)
		f := e.files(nil)
		played, a, b := e.track(1, true), e.track(2, false), e.track(3, false)
		e.must(f.Get(t.Context(), played))
		e.record(1, nil)
		for _, id := range []int64{a, b} {
			if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrUnavailable) {
				t.Errorf("%v, want ErrUnavailable", err)
			}
			if e.unavailable(id) {
				t.Error("marked by a recording older than the refusal")
			}
		}
	})
	t.Run("a recording asked for before the refusal", func(t *testing.T) {
		e := newEnv(t, nil)
		f := e.files(nil)
		slow, id := e.track(1, false), e.track(2, false)
		hold := make(chan struct{})
		e.record(1, &enginetest.Recording{Data: recording(1), Hold: hold})
		f.timing.secondLook = time.Second
		got := make(chan error, 1)
		go func() { _, err := f.Get(t.Context(), slow); got <- err }()
		eventually(t, "the first asked", func() bool { return e.engine.CallsOf("stream") == 1 })
		refused := make(chan error, 1)
		go func() { _, err := f.Get(t.Context(), id); refused <- err }()
		eventually(t, "the second refused", func() bool { return e.engine.CallsOf("stream") == 2 })
		close(hold)
		if err := <-got; err != nil {
			t.Fatal(err)
		}
		e.record(1, nil)
		if err := <-refused; !errors.Is(err, ErrUnavailable) || e.unavailable(id) {
			t.Errorf("%v, want ErrUnavailable and no mark", err)
		}
	})
	for name, fault := range map[string]enginetest.Fault{
		"blocked": enginetest.FaultBlocked, "limited": enginetest.FaultLimited, "failing": enginetest.FaultHTTP, "an error": enginetest.FaultSubsonic,
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, nil)
			f := e.files(nil)
			id := e.track(1, true)
			e.fault(fault)
			if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("%v, want ErrUnavailable", err)
			}
			if e.unavailable(id) {
				t.Error("marked")
			}
			e.fault(enginetest.FaultNone)
			e.must(f.Get(t.Context(), id))
		})
	}
}

// TestFoundAgain: a track whose id the engine forgot is found by its names.
func TestFoundAgain(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	id := e.track(1, false)
	e.engine.Lock()
	e.engine.Search["Artist Song 1"] = engine.SearchResult{Songs: []engine.Song{
		{ID: "other", Title: "Song 1 (Live)", Artist: "Artist", Duration: 260},
		{ID: "new", Title: "Song 1", Artist: "Artist", Duration: 201},
	}}
	e.engine.Recordings["other"] = &enginetest.Recording{Data: recording(9)}
	e.engine.Recordings["new"] = &enginetest.Recording{Data: recording(1)}
	e.engine.Unlock()
	r := e.must(f.Get(t.Context(), id))
	if data, err := os.ReadFile(e.path(r)); err != nil || !bytes.Equal(data, recording(1)) {
		t.Errorf("another recording than the track's: %v", err)
	}
}

// songs is YouTube: what its search finds and the recordings it has.
type songs struct {
	registry.Catalogs
	found []clips.Video
	err   error
	data  map[string][]byte
}

func (s *songs) Songs(context.Context, string) ([]clips.Video, error) { return s.found, s.err }

func (s *songs) Sound(_ context.Context, id string) (*engine.Stream, error) {
	data, ok := s.data[id]
	if !ok {
		return nil, clips.ErrGone
	}
	return &engine.Stream{Body: io.NopCloser(bytes.NewReader(data)), Size: int64(len(data))}, nil
}

// TestFoundInYouTube: a track the engine does not know, or gives no recording
// of, is played from YouTube when that has the very recording.
func TestFoundInYouTube(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	y := &songs{
		found: []clips.Video{
			{ID: "live", Title: "Song 2 (Live)", Artists: []string{"Artist"}, Seconds: 200},
			{ID: "short", Title: "Song 2", Artists: []string{"Artist"}, Seconds: 120},
			{ID: "theirs", Title: "Song 2", Artists: []string{"Somebody"}, Seconds: 200},
			{ID: "it", Title: "Song 2 (feat. Guest)", Artists: []string{"Artist"}, Seconds: 201},
		},
		data: map[string][]byte{"live": recording(7), "short": recording(7), "theirs": recording(7), "it": recording(2)},
	}
	e.reg.UseCatalogs(y)
	f.UseUploads(y)
	e.must(f.Get(t.Context(), e.track(1, true))) // the source works
	refused := e.track(2, false)
	listed, err := e.reg.RegisterListed(t.Context(), clips.Track{Title: "Song 2", Artist: "Artist", Seconds: 230})
	if err != nil || listed == refused {
		t.Fatal(listed, err)
	}
	same := func(id int64) {
		t.Helper()
		r := e.must(f.Get(t.Context(), id))
		if data, err := os.ReadFile(e.path(r)); err != nil || !bytes.Equal(data, recording(2)) {
			t.Errorf("another recording than the track's: %v", err)
		}
	}
	same(refused)

	// YouTube away says nothing of the track; without the recording it is
	// gone, until the daily look finds it.
	y.err = clips.ErrUnavailable
	if _, err := f.Get(t.Context(), listed); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("%v, want ErrUnavailable", err)
	}
	y.err = nil
	if _, err := f.Get(t.Context(), listed); !errors.Is(err, ErrGone) || !e.unavailable(listed) {
		t.Fatalf("%v, want ErrGone and a mark", err)
	}
	y.found[3].Seconds = 231
	e.clock.add(Recheck + time.Minute)
	if err := f.recheck(t.Context()); err != nil || e.unavailable(listed) {
		t.Fatalf("still marked: %v", err)
	}
	same(listed)
}

// TestBrokenRecordings: only a whole m4a gets into the cache.
func TestBrokenRecordings(t *testing.T) {
	for _, c := range []struct {
		name string
		rec  enginetest.Recording
		want error
	}{
		{"cut once", enginetest.Recording{Data: recording(1), CutAt: 3000, CutTimes: 1}, nil},
		{"cut every time", enginetest.Recording{Data: recording(1), CutAt: 3000, CutTimes: 9}, ErrUnavailable},
		{"cut between boxes and whole by its length", enginetest.Recording{Data: recording(1)[:3000]}, ErrGone},
		{"another format", enginetest.Recording{Data: recording(1), Type: "audio/webm"}, ErrGone},
		{"not sound", enginetest.Recording{Data: bytes.Repeat([]byte("error"), 100)}, ErrGone},
		{"too large", enginetest.Recording{Data: enginetest.M4A(200, 2<<20, 1)}, ErrGone},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t, nil)
			f := e.files(nil)
			id := e.track(1, false)
			e.record(1, &c.rec)
			_, err := f.Get(t.Context(), id)
			if !errors.Is(err, c.want) {
				t.Fatalf("%v, want %v", err, c.want)
			}
			if c.want == nil {
				return
			}
			if n := e.count("SELECT COUNT(*) FROM music_renditions"); n != 0 {
				t.Errorf("%d files registered", n)
			}
			if parts, err := os.ReadDir(f.tmp()); err != nil || len(parts) != 0 {
				t.Errorf("parts left: %v %v", parts, err)
			}
			if got := e.unavailable(id); got != errors.Is(c.want, ErrGone) {
				t.Errorf("marked: %v", got)
			}
		})
	}
}

// TestStalled: a source that stops sending is given up.
func TestStalled(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	f.timing.stall = 200 * time.Millisecond
	id := e.track(1, false)
	e.record(1, &enginetest.Recording{Data: recording(1), Hold: make(chan struct{})})
	if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrUnavailable) || !errors.Is(err, errStalled) {
		t.Fatalf("%v, want ErrUnavailable for a stall", err)
	}
}

// TestOneLimit: the fetches of different tracks share the limit on the
// recordings taken at once, the rest wait for their turn.
func TestOneLimit(t *testing.T) {
	e := newEnv(t, func(c *engine.Config) { c.Streams = 2 })
	f := e.files(nil)
	const tracks = 8
	list := make([]int64, tracks)
	for i := range list {
		list[i] = e.track(i, true)
	}
	e.engine.Lock()
	e.engine.Delay["stream"] = 50 * time.Millisecond
	e.engine.MaxInflight = 0
	e.engine.Unlock()
	var wg sync.WaitGroup
	for _, id := range list {
		wg.Go(func() {
			if _, err := f.Get(t.Context(), id); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	e.engine.Lock()
	defer e.engine.Unlock()
	if e.engine.MaxInflight != 2 {
		t.Errorf("%d recordings at once, want 2", e.engine.MaxInflight)
	}
}

// TestEviction: the file asked for the longest ago leaves a full cache; one
// handed out within a day too when nothing else is left; and a track that
// comes back is a new document.
func TestEviction(t *testing.T) {
	e := newEnv(t, nil)
	size := int64(len(recording(0)))
	f := e.files(func(c *Config) { c.MaxBytes = 3*size + size/2 })
	var docs []*Rendition
	var tracks []int64
	for i := range 3 {
		tracks = append(tracks, e.track(i, true))
		docs = append(docs, e.must(f.Get(t.Context(), tracks[i])))
		e.clock.add(time.Minute)
	}
	e.clock.add(2 * Protected)
	e.must(f.Get(t.Context(), tracks[0])) // the oldest file, asked for last

	e.must(f.Get(t.Context(), e.track(3, true)))
	left := func() []int64 {
		t.Helper()
		rows, err := e.db.Query("SELECT track_id FROM music_renditions WHERE state = 1 ORDER BY track_id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			out = append(out, id)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := left(); len(got) != 3 || got[0] != tracks[0] || got[1] != tracks[2] {
		t.Fatalf("left %v, want the track 1 (%d) gone", got, tracks[1])
	}
	if _, err := os.Stat(e.path(docs[1])); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the evicted file: %v", err)
	}
	store, err := musicfiles.NewStore(e.db)
	if err != nil {
		t.Fatal(err)
	}
	if old, err := store.File(t.Context(), docs[1].DocumentID); err != nil || old == nil || old.Ready() {
		t.Errorf("the evicted document for bff: %+v, %v", old, err)
	}
	if track, err := store.TrackOfDocument(t.Context(), docs[1].DocumentID); err != nil || track != tracks[1] {
		t.Errorf("the track of the evicted document: %d, %v; want %d", track, err, tracks[1])
	}

	// Asked again it is another document with the same sound; everything
	// but the track 2 was handed out within a day, so that one goes.
	again := e.must(f.Get(t.Context(), tracks[1]))
	if again.DocumentID == docs[1].DocumentID {
		t.Error("an evicted document came back under its id")
	}
	// All three are protected now, and the limit is stronger.
	e.must(f.Get(t.Context(), e.track(4, true)))
	if got := left(); len(got) != 3 {
		t.Errorf("%d files, want 3", len(got))
	}
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1 AND track_id = ?", tracks[0]); n != 0 {
		t.Error("the oldest of the protected files stayed")
	}
	if n := e.count("SELECT COALESCE(SUM(size), 0) FROM music_renditions WHERE state = 1"); int64(n) > f.cfg.MaxBytes {
		t.Errorf("%d bytes over the limit %d", n, f.cfg.MaxBytes)
	}
}

// TestHandedOutStays: a file handed out after an eviction chose it is not
// evicted.
func TestHandedOutStays(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	id := e.track(1, true)
	e.must(f.Get(t.Context(), id))
	chosen, err := f.ready(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	r := e.must(f.Get(t.Context(), id))
	if ok, err := f.evict(t.Context(), chosen, reasonAge); err != nil || ok {
		t.Fatalf("evicted: %v %v", ok, err)
	}
	if _, err := os.Stat(e.path(r)); err != nil {
		t.Error(err)
	}
}

// TestNoSpace: a disk without room gives up the whole cache before the
// fetch fails, and nothing is written.
func TestNoSpace(t *testing.T) {
	e := newEnv(t, nil)
	f := e.files(nil)
	e.must(f.Get(t.Context(), e.track(1, true)))
	f.cfg.MinFreeBytes = 1 << 62
	if _, err := f.Get(t.Context(), e.track(2, true)); !errors.Is(err, ErrNoSpace) {
		t.Fatalf("%v, want ErrNoSpace", err)
	}
	if parts, err := os.ReadDir(f.tmp()); err != nil || len(parts) != 0 {
		t.Errorf("parts: %v %v", parts, err)
	}
}

// TestDamagedFile: a file cut short or removed on the disk is not handed
// out again: the track is fetched anew as another document.
func TestDamagedFile(t *testing.T) {
	for name, damage := range map[string]func(path string) error{
		"cut short": func(p string) error { return os.Truncate(p, 100) },
		"removed":   os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, nil)
			f := e.files(nil)
			id := e.track(1, true)
			r := e.must(f.Get(t.Context(), id))
			if err := damage(e.path(r)); err != nil {
				t.Fatal(err)
			}
			again := e.must(f.Get(t.Context(), id))
			if again.DocumentID == r.DocumentID {
				t.Fatal("the damaged document handed out")
			}
			if data, err := os.ReadFile(e.path(again)); err != nil || !bytes.Equal(data, recording(1)) {
				t.Errorf("the new file: %v", err)
			}
		})
	}
	t.Run("the disk is not mounted", func(t *testing.T) {
		e := newEnv(t, nil)
		f := e.files(nil)
		id := e.track(1, true)
		e.must(f.Get(t.Context(), id))
		if err := os.Rename(f.root(), f.root()+".away"); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Get(t.Context(), id); err == nil {
			t.Fatal("a file from a disk that is not there")
		}
		if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1"); n != 1 {
			t.Error("the row was evicted")
		}
	})
}

// TestSweep: what a crash left behind is removed, the rest is kept.
func TestSweep(t *testing.T) {
	e := newEnv(t, nil)
	size := int64(len(recording(0)))
	f := e.files(func(c *Config) { c.MaxBytes = 4 * size })
	old := time.Now().Add(-3 * time.Hour)
	write := func(path string, at time.Time) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	var docs []*Rendition
	for i := range 4 {
		docs = append(docs, e.must(f.Get(t.Context(), e.track(i, true))))
		e.clock.add(time.Minute)
	}
	orphan := write(filepath.Join(e.dir, "renditions", "05", "5.m4a"), old)
	fresh := write(filepath.Join(e.dir, "renditions", "06", "6.m4a"), time.Now())
	part := write(filepath.Join(f.tmp(), "dead.part"), old)
	writing := write(filepath.Join(f.tmp(), "live.part"), time.Now())
	f.sweep(t.Context())
	if exists(orphan) || !exists(fresh) || exists(part) || !exists(writing) {
		t.Errorf("orphan %v, fresh %v, dead part %v, live part %v", exists(orphan), exists(fresh), exists(part), exists(writing))
	}
	// Full, but everything was handed out within a day: the sweep leaves it.
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1"); n != 4 {
		t.Fatalf("%d files after the sweep, want 4", n)
	}

	// Later it makes room, the longest not asked for first; a row whose file
	// was lost goes too.
	e.clock.add(2 * Protected)
	f.sweep(t.Context())
	if exists(e.path(docs[0])) || !exists(e.path(docs[1])) || e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1") != 3 {
		t.Error("room not made with the oldest file alone")
	}
	if err := os.Remove(e.path(docs[3])); err != nil {
		t.Fatal(err)
	}
	f.sweep(t.Context())
	if n := e.count("SELECT state FROM music_renditions WHERE document_id = ?", docs[3].DocumentID); n != musicfiles.StateEvicted {
		t.Errorf("the row of a lost file: state %d", n)
	}
	e.clock.add(keepEvicted + time.Hour)
	f.sweep(t.Context())
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 2 AND document_id = ?", docs[3].DocumentID); n != 0 {
		t.Error("an old row kept")
	}

	// An empty directory is a disk that is not mounted, not a lost cache.
	left := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1")
	if err := os.Rename(f.root(), f.root()+".away"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.root(), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := f.sweepFiles(t.Context()); err == nil {
		t.Error("an empty directory swept without a word")
	}
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1"); n != left {
		t.Errorf("%d of %d rows left", n, left)
	}
}
