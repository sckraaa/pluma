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

package engine_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
)

const password = "0123456789abcdef0123456789abcdef"

func newClient(t *testing.T, e *enginetest.Engine, mod func(*engine.Config)) *engine.Client {
	t.Helper()
	c := engine.Config{URL: e.Server.URL, User: "pluma", Password: password, Slots: 4, Queue: 8, Timeout: 5 * time.Second}
	if mod != nil {
		mod(&c)
	}
	cl, err := engine.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return cl
}

func TestConfig(t *testing.T) {
	for _, c := range []engine.Config{
		{URL: "", User: "pluma", Password: password, Slots: 1, Timeout: time.Second},
		{URL: "ftp://engine", User: "pluma", Password: password, Slots: 1, Timeout: time.Second},
		{URL: "http://engine:8080", User: "pluma", Password: "short", Slots: 1, Timeout: time.Second},
		{URL: "http://engine:8080", User: "", Password: password, Slots: 1, Timeout: time.Second},
		{URL: "http://engine:8080", User: "pluma", Password: password, Slots: 0, Timeout: time.Second},
	} {
		if _, err := engine.New(c); err == nil {
			t.Errorf("%+v taken", c)
		}
	}
}

// TestOwnName: the client names itself, never as the engine's own apps
// (the engine's TRADEMARK.md: no "Octo" as a client name or User-Agent).
func TestOwnName(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	c := newClient(t, e, nil)
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.Lock()
	defer e.Unlock()
	if len(e.Clients) != 1 || !e.Clients[engine.ClientName] {
		t.Errorf("client names %v, want only %q", e.Clients, engine.ClientName)
	}
	if !e.Agents[engine.UserAgent] {
		t.Errorf("User-Agents %v, want %q", e.Agents, engine.UserAgent)
	}
	for name := range e.Clients {
		if strings.Contains(strings.ToLower(name), "octo") {
			t.Errorf("client name %q", name)
		}
	}
	for agent := range e.Agents {
		if strings.Contains(strings.ToLower(agent), "octo") {
			t.Errorf("User-Agent %q", agent)
		}
	}
}

// TestBootstrap: a new engine gets the service's account at the first
// call; an engine whose account is another's refuses, and is not asked to
// create one again within a minute.
func TestBootstrap(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	account := func() (string, string, int) {
		e.Lock()
		defer e.Unlock()
		return e.User, e.Password, e.Bootstraps
	}
	c := newClient(t, e, nil)
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if user, pw, n := account(); user != "pluma" || pw != password || n != 1 {
		t.Fatalf("account %q, %d bootstraps", user, n)
	}
	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("second ping: %v", err)
	}
	if _, _, n := account(); n != 1 {
		t.Fatalf("%d bootstraps after the second ping", n)
	}

	wrong := newClient(t, e, func(c *engine.Config) { c.Password = "another password of the service" })
	err := wrong.Ping(context.Background())
	if !errors.Is(err, engine.ErrUnavailable) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, n := account(); n != 2 {
		t.Fatalf("%d bootstraps, want 2", n)
	}
	if err := wrong.Ping(context.Background()); !errors.Is(err, engine.ErrUnavailable) {
		t.Fatalf("again: %v", err)
	}
	if _, _, n := account(); n != 2 {
		t.Fatalf("%d bootstraps, want 2: a refused engine is asked once a minute", n)
	}
	if strings.Contains(err.Error(), "another password") || strings.Contains(err.Error(), password) {
		t.Errorf("the error carries a password: %v", err)
	}
}

func TestAnswers(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	e.Albums["al1"] = &engine.Album{ID: "al1", Name: "Последний герой", Artist: "Кино", ArtistID: "ar1", Year: 1989,
		Songs: []engine.Song{{ID: "s1", Title: "Хочу перемен", Artist: "Кино", ArtistID: "ar1", Album: "Последний герой", AlbumID: "al1", Duration: 292, ISRC: []string{"RUB421401394"}}}}
	e.Artists["ar1"] = &engine.Artist{ID: "ar1", Name: "Кино", Albums: []engine.Album{{ID: "al1", Name: "Последний герой", Year: 1989}}}
	e.TopSongs["Кино"] = []engine.Song{{ID: "s2", Title: "Группа крови", Artist: "Кино", Duration: 236}}
	e.Covers["al1"] = []byte("cover of al1")
	c := newClient(t, e, nil)
	ctx := context.Background()

	a, err := c.Album(ctx, "al1")
	if err != nil || a.Name != "Последний герой" || len(a.Songs) != 1 || a.Songs[0].ISRC[0] != "RUB421401394" {
		t.Fatalf("album: %+v, %v", a, err)
	}
	if _, err := c.Album(ctx, "nope"); !errors.Is(err, engine.ErrNotFound) {
		t.Errorf("unknown album: %v", err)
	}
	ar, err := c.Artist(ctx, "ar1")
	if err != nil || ar.Name != "Кино" || len(ar.Albums) != 1 {
		t.Fatalf("artist: %+v, %v", ar, err)
	}
	if _, err := c.Artist(ctx, "nope"); !errors.Is(err, engine.ErrNotFound) {
		t.Errorf("unknown artist: %v", err)
	}
	top, err := c.TopSongs(ctx, "Кино", 10)
	if err != nil || len(top) != 1 || top[0].Title != "Группа крови" {
		t.Fatalf("top songs: %+v, %v", top, err)
	}
	img, err := c.CoverArt(ctx, "al1", 1000)
	if err != nil || string(img) != "cover of al1" {
		t.Fatalf("cover: %q, %v", img, err)
	}
	// The engine draws its placeholder for a cover it lacks.
	if _, err := c.CoverArt(ctx, "nope", 1000); !errors.Is(err, engine.ErrNoCover) {
		t.Errorf("missing cover: %v", err)
	}
}

// TestSlowAndFailing: an engine that answers late or fails is
// ErrUnavailable, never a hang.
func TestSlowAndFailing(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	e.Albums["al1"] = &engine.Album{ID: "al1", Name: "A"}
	c := newClient(t, e, func(c *engine.Config) { c.Timeout = 300 * time.Millisecond })
	ctx := context.Background()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	e.Lock()
	e.Delay["getAlbum"] = 3 * time.Second
	e.Unlock()
	start := time.Now()
	if _, err := c.Album(ctx, "al1"); !errors.Is(err, engine.ErrUnavailable) {
		t.Errorf("slow: %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("a slow engine held the call %v", d)
	}

	e.Lock()
	e.Delay["getAlbum"] = 0
	e.Faults["getAlbum"] = enginetest.FaultHTTP
	e.Unlock()
	if _, err := c.Album(ctx, "al1"); !errors.Is(err, engine.ErrUnavailable) {
		t.Errorf("HTTP 500: %v", err)
	}
	e.Lock()
	e.Faults["getAlbum"] = enginetest.FaultSubsonic
	e.Unlock()
	if _, err := c.Album(ctx, "al1"); !errors.Is(err, engine.ErrUnavailable) || errors.Is(err, engine.ErrNotFound) {
		t.Errorf("Subsonic error: %v", err)
	}

	// An engine that is gone: the error carries neither the token nor
	// the salt of the address.
	e.Close()
	_, err := c.Album(ctx, "al1")
	if !errors.Is(err, engine.ErrUnavailable) {
		t.Fatalf("gone: %v", err)
	}
	for _, s := range []string{"t=", "s=", "u=pluma", "rest/getAlbum"} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("the error %q carries %q", err, s)
		}
	}
}

// TestGate: no more calls at once than the slots, a queue behind them,
// and a call past the queue refused at once.
func TestGate(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	c := newClient(t, e, func(c *engine.Config) { c.Slots, c.Queue = 2, 1 })
	ctx := context.Background()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	// The first ping created the account: two calls.
	base := e.CallsOf("ping")
	e.Lock()
	e.Delay["ping"] = 500 * time.Millisecond
	e.Unlock()

	var wg sync.WaitGroup
	errs := make(chan error, 3)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- c.Ping(ctx)
		}()
	}
	// Two in the engine, one waiting.
	deadline := time.Now().Add(2 * time.Second)
	for e.CallsOf("ping") < base+2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	err := c.Ping(ctx)
	if !errors.Is(err, engine.ErrUnavailable) || !errors.Is(err, engine.ErrBusy) {
		t.Errorf("past the queue: %v", err)
	}
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("a refused call waited %v", d)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a call within the slots and the queue: %v", err)
		}
	}
	e.Lock()
	defer e.Unlock()
	if e.MaxInflight > 2 {
		t.Errorf("%d calls at once, want at most 2", e.MaxInflight)
	}
	if e.Calls["ping"] != base+3 {
		t.Errorf("%d pings reached the engine, want %d", e.Calls["ping"], base+3)
	}
}

// TestCoverMakesAccount: a cover asked first of a new engine creates the
// account too.
func TestCoverMakesAccount(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	e.Covers["al1"] = []byte("cover of al1")
	c := newClient(t, e, nil)
	img, err := c.CoverArt(context.Background(), "al1", 1000)
	if err != nil || string(img) != "cover of al1" {
		t.Fatalf("cover: %q, %v", img, err)
	}
}

// TestCoversYield: the covers of a long list take at most half of the
// slots and never a place in the queue, so the calls of users made while
// they are fetched get the engine; a cover refused so fails with
// ErrNoSlot.
func TestCoversYield(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	e.Albums["al1"] = &engine.Album{ID: "al1", Name: "A"}
	c := newClient(t, e, func(c *engine.Config) { c.Slots, c.Queue = 4, 8 })
	ctx := context.Background()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	e.Lock()
	e.Delay["getCoverArt"] = 100 * time.Millisecond
	e.Unlock()

	const covers = 100
	var wg sync.WaitGroup
	coverErrs := make(chan error, covers)
	for i := range covers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.CoverArt(ctx, "cover"+string(rune('a'+i%26))+string(rune('a'+i/26)), 1000)
			coverErrs <- err
		}()
	}
	deadline := time.Now().Add(2 * time.Second)
	for e.CallsOf("getCoverArt") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	// As many calls of users as the free slots and the whole queue hold.
	albumErrs := make(chan error, 2+8)
	for range 2 + 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.Album(ctx, "al1")
			albumErrs <- err
		}()
	}
	wg.Wait()
	close(coverErrs)
	close(albumErrs)
	for err := range albumErrs {
		if err != nil {
			t.Errorf("an album asked while covers are fetched: %v", err)
		}
	}
	refused := 0
	for err := range coverErrs {
		switch {
		case err == nil, errors.Is(err, engine.ErrNoCover):
		case errors.Is(err, engine.ErrNoSlot) && errors.Is(err, engine.ErrUnavailable):
			refused++
		default:
			t.Errorf("a cover: %v", err)
		}
	}
	if refused == 0 {
		t.Error("no cover was refused: the covers had no bound")
	}
	e.Lock()
	defer e.Unlock()
	if e.MaxInflight > 4 {
		t.Errorf("%d calls at once, want at most 4", e.MaxInflight)
	}
}
