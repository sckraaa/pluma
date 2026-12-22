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
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
)

// TestOpenStream: a recording comes whole, asked for without a Range; only
// "no source" says something about the song, whatever else fails says it
// about the engine.
func TestOpenStream(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	c := newClient(t, e, nil)
	sound := enginetest.M4A(10, 3000, 1)
	e.Recordings["song"] = &enginetest.Recording{Data: sound}
	e.Recordings["webm"] = &enginetest.Recording{Data: sound, Type: "audio/webm"}
	// The first call of a new engine creates the account on the way.
	s, err := c.OpenStream(t.Context(), "song")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(s.Body)
	s.Body.Close()
	if err != nil || !bytes.Equal(got, sound) || s.Size != int64(len(sound)) {
		t.Fatalf("%d bytes of %d, %v", len(got), s.Size, err)
	}
	if e.Ranged != 0 {
		t.Error("asked with a Range: the engine keeps a copy on its disk")
	}
	open := func(id string) error {
		s, err := c.OpenStream(t.Context(), id)
		if err == nil {
			s.Body.Close()
		}
		return err
	}
	if err := open("nothing"); !errors.Is(err, engine.ErrNoSource) || errors.Is(err, engine.ErrUnavailable) {
		t.Errorf("no source: %v", err)
	}
	if err := open("webm"); !errors.Is(err, engine.ErrFormat) {
		t.Errorf("another format: %v", err)
	}
	for name, fault := range map[string]enginetest.Fault{
		"blocked": enginetest.FaultBlocked, "limited": enginetest.FaultLimited, "HTTP 500": enginetest.FaultHTTP, "an error": enginetest.FaultSubsonic,
	} {
		e.Lock()
		e.Faults["stream"] = fault
		e.Unlock()
		if err := open("song"); !errors.Is(err, engine.ErrUnavailable) || errors.Is(err, engine.ErrNoSource) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestStreamSlots: the recordings have a bound of their own: with every turn
// taken the catalog still answers.
func TestStreamSlots(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	c := newClient(t, e, func(c *engine.Config) { c.Streams, c.StreamQueue, c.Slots = 1, 1, 1 })
	release, err := c.StreamSlot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Ping(t.Context()); err != nil {
		t.Errorf("the catalog behind a stream: %v", err)
	}
	if _, ok := c.TryStreamSlot(); ok {
		t.Error("a second turn")
	}
	got := make(chan error, 1)
	go func() {
		for {
			release, err := c.StreamSlot(t.Context())
			if errors.Is(err, engine.ErrBusy) {
				continue // a try of the loop below holds the queue
			}
			if err == nil {
				release()
			}
			got <- err
			return
		}
	}()
	// The queue of one is taken by the goroutine above; the next is refused.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		release, err := func() (func(), error) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Millisecond)
			defer cancel()
			return c.StreamSlot(ctx)
		}()
		if err == nil {
			release()
			t.Fatal("a turn while it was taken")
		}
		if errors.Is(err, engine.ErrBusy) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not refused past the queue: %v", err)
		}
	}
	release()
	if err := <-got; err != nil {
		t.Errorf("the one who waited: %v", err)
	}
}

func TestSearch(t *testing.T) {
	e := enginetest.New()
	defer e.Close()
	c := newClient(t, e, nil)
	e.Search["кино"] = engine.SearchResult{
		Songs:   []engine.Song{{ID: "s1", Title: "Группа крови"}, {ID: "s2", Title: "Кукушка"}},
		Albums:  []engine.Album{{ID: "al1", Name: "Ночь"}},
		Artists: []engine.Artist{{ID: "ar1", Name: "Кино"}},
	}
	r, err := c.Search(t.Context(), "кино", engine.Counts{Songs: 20, Artists: 5})
	if err != nil || len(r.Songs) != 2 || r.Songs[0].ID != "s1" || len(r.Albums) != 0 || len(r.Artists) != 1 || r.Artists[0].Name != "Кино" {
		t.Errorf("%+v, %v", r, err)
	}
	if r, err = c.Search(t.Context(), "ничего", engine.Counts{Songs: 20}); err != nil || len(r.Songs) != 0 {
		t.Errorf("nothing found: %+v, %v", r, err)
	}
}
