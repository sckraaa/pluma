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

// Package watch tells the operator whether what the Music section stands on
// works (task 133, docs/ops/music.md): the engine and the service of the
// videos, which only the music service reaches, and the source, asked for a
// known song once an hour.
package watch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
)

const (
	// pingEvery is how often the backends are asked whether they answer.
	pingEvery   = time.Minute
	pingTimeout = 20 * time.Second

	// firstRun is when the canary runs after a start, and again when it
	// runs after a failure: whether it was a moment's.
	firstRun = time.Minute
	again    = 10 * time.Minute
	// runTimeout bounds one run, its wait for a turn at the source included.
	runTimeout = 5 * time.Minute
	// rows is how many songs a search asks for: 12 or fewer are looked for
	// in the engine's own library alone, which is empty (registry,
	// findAgainSongs).
	rows = 20
)

// Metrics of the watch.
var (
	metricUp = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "backend_up",
		Help:      "Whether a service behind the music service answered last time: engine, clips.",
		Labels:    []string{"backend"},
	})
	metricRuns = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "canary_total",
		Help:      "Runs of the canary, by result: ok, limited (the source refuses this address for now), no_source, unavailable (the engine did not answer), cut (the recording did not come whole).",
		Labels:    []string{"result"},
	})
	metricOK = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "canary_ok",
		Help:      "Whether the last run of the canary got a whole recording.",
		Labels:    []string{},
	})
	metricKbps = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "canary_kbps",
		Help:      "The bit rate of the recording the canary got last: about 256 with an account of the source, about 128 without one.",
		Labels:    []string{},
	})
)

// Canary is Canary of music.yaml.
type Canary struct {
	// Query finds the song; empty or "off": there is no canary.
	Query string        `json:",optional"`    //nolint:staticcheck // a go-zero conf option, not encoding/json's
	Every time.Duration `json:",default=65m"` //nolint:staticcheck // as above
}

// Backend is a service that can be asked whether it answers.
type Backend interface {
	Ping(ctx context.Context) error
}

// Watch asks.
type Watch struct {
	canary   Canary
	engine   *engine.Client
	backends map[string]Backend
}

// New returns the watch of backends, by the name of each in the metric, with
// the canary c through e.
func New(c Canary, e *engine.Client, backends map[string]Backend) *Watch {
	return &Watch{canary: c, engine: e, backends: backends}
}

// Run watches until ctx is done.
func (w *Watch) Run(ctx context.Context) {
	pings := time.NewTicker(pingEvery)
	defer pings.Stop()
	canary := make(<-chan time.Time)
	if q := w.canary.Query; q != "" && q != "off" && w.canary.Every > 0 {
		canary = time.After(firstRun)
	}
	w.ping(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-pings.C:
			w.ping(ctx)
		case <-canary:
			next := w.canary.Every
			if !w.run(ctx) {
				next = min(again, next)
			}
			canary = time.After(next)
		}
	}
}

// ping asks every backend whether it answers.
func (w *Watch) ping(ctx context.Context) {
	for name, b := range w.backends {
		pctx, cancel := context.WithTimeout(ctx, pingTimeout)
		err := b.Ping(pctx)
		cancel()
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, engine.ErrNoSlot):
			// Busy with the calls of the users: it answers them.
		case err != nil:
			metricUp.Set(0, name)
		default:
			metricUp.Set(1, name)
		}
	}
}

// run takes the song from the source once and reports whether it came.
func (w *Watch) run(ctx context.Context) bool {
	rctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	err := w.take(rctx)
	if ctx.Err() != nil {
		return false // the service stops
	}
	result := "unavailable"
	switch {
	case err == nil:
		result = "ok"
	case errors.Is(err, engine.ErrLimited):
		result = "limited"
	case errors.Is(err, engine.ErrNoSource), errors.Is(err, engine.ErrFormat):
		result = "no_source"
	case errors.Is(err, errCut):
		result = "cut"
	}
	metricRuns.Inc(result)
	if err != nil {
		logx.WithContext(ctx).Errorf("music: the canary: %v", err)
		metricOK.Set(0)
		return false
	}
	metricOK.Set(1)
	return true
}

var errCut = errors.New("watch: the recording did not come whole")

func (w *Watch) take(ctx context.Context) error {
	found, err := w.engine.Search(ctx, w.canary.Query, engine.Counts{Songs: rows})
	if err != nil {
		return err
	}
	if len(found.Songs) == 0 {
		return fmt.Errorf("%w: the search of the canary finds nothing", engine.ErrNoSource)
	}
	release, err := w.engine.StreamSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	s, err := w.engine.OpenStream(ctx, found.Songs[0].ID)
	if err != nil {
		return err
	}
	defer s.Body.Close()
	n, err := io.Copy(io.Discard, s.Body)
	if err != nil || n == 0 || (s.Size > 0 && n != s.Size) {
		return fmt.Errorf("%w: %d bytes of %d: %v", errCut, n, s.Size, err)
	}
	if seconds := found.Songs[0].Duration; seconds > 0 {
		metricKbps.Set(float64(n) * 8 / 1000 / float64(seconds))
	}
	return nil
}
