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

package watch

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	zprom "github.com/zeromicro/go-zero/core/prometheus"
)

func init() { zprom.Enable() } // without it go-zero's metrics stay still

// value reads a metric of the default registry, -1 when it has no such
// series.
func value(t *testing.T, name, label string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
		for _, m := range f.GetMetric() {
			if label != "" && (len(m.GetLabel()) == 0 || m.GetLabel()[0].GetValue() != label) {
				continue
			}
			if f.GetType() == dto.MetricType_COUNTER {
				return m.GetCounter().GetValue()
			}
			return m.GetGauge().GetValue()
		}
	}
	return -1
}

// TestCanary: a run takes the song the search finds, whole, and says what
// went wrong otherwise.
func TestCanary(t *testing.T) {
	e := enginetest.New()
	t.Cleanup(e.Close)
	c := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef", Slots: 2, Queue: 2, StreamQueue: 2, Timeout: 5 * time.Second}
	e.User, e.Password = c.User, c.Password
	client, err := engine.New(c)
	if err != nil {
		t.Fatal(err)
	}
	e.Search["the song"] = engine.SearchResult{Songs: []engine.Song{{ID: "s1", Title: "Song", Duration: 4}, {ID: "s2"}}}
	w := New(Canary{Query: "the song", Every: time.Hour}, client, nil)
	sound := enginetest.M4A(100, 4000, 1)
	for _, tc := range []struct {
		result string
		rec    *enginetest.Recording
		fault  enginetest.Fault
	}{
		{"ok", &enginetest.Recording{Data: sound}, enginetest.FaultNone},
		{"no_source", nil, enginetest.FaultNone},
		{"cut", &enginetest.Recording{Data: sound, CutAt: 1000, CutTimes: 9}, enginetest.FaultNone},
		{"limited", &enginetest.Recording{Data: sound}, enginetest.FaultLimited},
		{"limited", &enginetest.Recording{Data: sound}, enginetest.FaultBlocked},
		{"unavailable", &enginetest.Recording{Data: sound}, enginetest.FaultHTTP},
		{"ok", &enginetest.Recording{Data: sound}, enginetest.FaultNone},
	} {
		e.Lock()
		delete(e.Recordings, "s1")
		if tc.rec != nil {
			e.Recordings["s1"] = tc.rec
		}
		e.Faults["stream"] = tc.fault
		e.Unlock()
		before := max(0, value(t, "music_canary_total", tc.result))
		if got := w.run(t.Context()); got != (tc.result == "ok") {
			t.Errorf("%s: %v", tc.result, got)
		}
		if n := value(t, "music_canary_total", tc.result); n != before+1 {
			t.Errorf("%s counted %v times, want %v", tc.result, n, before+1)
		}
		if ok := value(t, "music_canary_ok", ""); (ok == 1) != (tc.result == "ok") {
			t.Errorf("%s: music_canary_ok %v", tc.result, ok)
		}
	}
	if got, want := value(t, "music_canary_kbps", ""), float64(len(sound))*8/1000/4; got != want {
		t.Errorf("music_canary_kbps %v, want %v", got, want)
	}
	w.canary.Query = "nothing found"
	if w.run(t.Context()) {
		t.Error("a search without songs is a success")
	}
}

type backend struct{ err error }

func (b *backend) Ping(context.Context) error { return b.err }

func TestPing(t *testing.T) {
	a := &backend{}
	w := New(Canary{}, nil, map[string]Backend{"engine": a})
	for _, tc := range []struct {
		err  error
		want float64
	}{{nil, 1}, {errors.New("down"), 0}, {engine.ErrNoSlot, 0}, {nil, 1}, {engine.ErrNoSlot, 1}} {
		a.err = tc.err
		w.ping(t.Context())
		if got := value(t, "music_backend_up", "engine"); got != tc.want {
			t.Errorf("%v: %v, want %v", tc.err, got, tc.want)
		}
	}
}
