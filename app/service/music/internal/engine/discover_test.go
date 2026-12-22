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
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
)

// discoverClient is a client of a double with an account.
func discoverClient(t *testing.T, budget time.Duration) (*enginetest.Engine, *engine.Client) {
	t.Helper()
	e := enginetest.New()
	t.Cleanup(e.Close)
	e.User, e.Password = "pluma", "0123456789abcdef0123456789abcdef"
	c, err := engine.New(engine.Config{URL: e.Server.URL, User: e.User, Password: e.Password, Slots: 4, Queue: 16, Timeout: 5 * time.Second, LyricsBudget: budget})
	if err != nil {
		t.Fatal(err)
	}
	return e, c
}

func TestTopChartAndSimilar(t *testing.T) {
	e, c := discoverClient(t, 0)
	ctx := context.Background()
	e.Charts["kz"] = []engine.Song{{ID: "1", Title: "a"}, {ID: "2", Title: "b"}}
	e.Similar["1"] = []engine.Song{{ID: "3", Title: "c"}}
	if s, err := c.TopChart(ctx, "KZ", 100); err != nil || len(s) != 2 || s[0].ID != "1" || s[1].Title != "b" {
		t.Errorf("a chart: %v %v", s, err)
	}
	if s, err := c.TopChart(ctx, "ru", 100); err != nil || len(s) != 0 {
		t.Errorf("a country without a chart: %v %v", s, err)
	}
	if s, err := c.Similar(ctx, "1", 100); err != nil || len(s) != 1 || s[0].ID != "3" {
		t.Errorf("a radio: %v %v", s, err)
	}
	if s, err := c.Similar(ctx, "unknown", 50); err != nil || len(s) != 0 {
		t.Errorf("an id it does not know: %v %v", s, err)
	}
	e.Lock()
	for _, m := range []string{"getTopChart", "getSimilarSongs2", "getLyricsBySongId"} {
		e.Faults[m] = enginetest.FaultSubsonic // "still loading other countries" is one
	}
	e.Unlock()
	if _, err := c.TopChart(ctx, "kz", 100); !errors.Is(err, engine.ErrUnavailable) {
		t.Errorf("a refused chart: %v", err)
	}
	if _, err := c.Similar(ctx, "1", 50); !errors.Is(err, engine.ErrUnavailable) {
		t.Errorf("a refused radio: %v", err)
	}
	if _, _, err := c.Lyrics(ctx, "1"); !errors.Is(err, engine.ErrUnavailable) {
		t.Errorf("refused lyrics: %v", err)
	}
}

func TestLyrics(t *testing.T) {
	const budget = 100 * time.Millisecond
	e, c := discoverClient(t, budget)
	ctx := context.Background()
	e.Lyrics["synced"] = &engine.Lyrics{Synced: true, Lines: []engine.LyricsLine{{StartMS: 0, Text: "one"}, {StartMS: 1500, Text: "two"}}}
	e.Lyrics["plain"] = &engine.Lyrics{Lines: []engine.LyricsLine{{Text: "one"}}}
	if l, pending, err := c.Lyrics(ctx, "synced"); err != nil || pending || l == nil || !l.Synced || len(l.Lines) != 2 || l.Lines[1] != (engine.LyricsLine{StartMS: 1500, Text: "two"}) {
		t.Errorf("synced: %+v %v %v", l, pending, err)
	}
	if l, pending, err := c.Lyrics(ctx, "plain"); err != nil || pending || l == nil || l.Synced || len(l.Lines) != 1 {
		t.Errorf("plain: %+v %v %v", l, pending, err)
	}
	e.Lock()
	e.Delay["getLyricsBySongId"] = budget
	e.Unlock()
	if l, pending, err := c.Lyrics(ctx, "none"); err != nil || !pending || l != nil {
		t.Errorf("none after the whole budget: %+v, pending %v, %v", l, pending, err)
	}
	if l, pending, err := c.Lyrics(ctx, "plain"); err != nil || pending || l == nil {
		t.Errorf("words found late: %+v, pending %v, %v", l, pending, err)
	}
	e.Lock()
	e.Delay["getLyricsBySongId"] = 0
	e.Unlock()
	_, slow := discoverClient(t, time.Minute)
	if l, pending, err := slow.Lyrics(ctx, "none"); err != nil || pending || l != nil {
		t.Errorf("none at once: %+v, pending %v, %v", l, pending, err)
	}
}
