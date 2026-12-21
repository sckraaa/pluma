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

package engine

import (
	"context"
	"errors"
	"sync/atomic"
)

// ErrBusy is a call refused because the queue of the engine is full.
var ErrBusy = errors.New("engine: the queue of calls is full")

// ErrNoSlot marks a call that never reached the engine: refused at once
// (ErrBusy) or out of time while it waited for a slot. The engine said
// nothing about the item asked for.
var ErrNoSlot = errors.New("engine: no slot")

// gate bounds the calls of the whole service to the engine (ADR 0077 §3):
// at most slots at once, the others wait in a queue of at most queue calls,
// in the order they came as far as the runtime keeps it; a call past the
// queue is refused at once instead of piling up behind a slow engine.
type gate struct {
	slots  chan struct{}
	queue  int64
	queued atomic.Int64
	// metered gates count in the metrics of the calls to the engine; the
	// gate of the covers, an inner bound, does not.
	metered bool
}

func newGate(slots, queue int, metered bool) *gate {
	return &gate{slots: make(chan struct{}, slots), queue: int64(queue), metered: metered}
}

// acquire takes a slot, waiting for one in the queue while ctx allows. The
// caller calls release once it is done with the engine.
func (g *gate) acquire(ctx context.Context) (func(), error) {
	if release, ok := g.tryAcquire(); ok {
		return release, nil
	}
	if g.queued.Add(1) > g.queue {
		g.queued.Add(-1)
		return nil, ErrBusy
	}
	if g.metered {
		metricQueued.Inc()
	}
	defer func() {
		g.queued.Add(-1)
		if g.metered {
			metricQueued.Dec()
		}
	}()
	select {
	case g.slots <- struct{}{}:
		return g.taken(), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// tryAcquire takes a free slot without waiting, if there is one.
func (g *gate) tryAcquire() (func(), bool) {
	select {
	case g.slots <- struct{}{}:
		return g.taken(), true
	default:
		return nil, false
	}
}

// taken counts a slot taken and returns its release.
func (g *gate) taken() func() {
	if !g.metered {
		return func() { <-g.slots }
	}
	metricInflight.Inc()
	return func() {
		metricInflight.Dec()
		<-g.slots
	}
}
