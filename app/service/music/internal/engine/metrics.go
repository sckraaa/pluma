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

import "github.com/zeromicro/go-zero/core/metric"

// Metrics of the calls to the engine. They carry the method and the
// result, never what was asked.
var (
	metricCalls = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "engine_calls_total",
		Help:      "Calls to the engine, by method and result: ok, not_found, busy, limited (the source refuses this address for now; streams only), unavailable.",
		Labels:    []string{"method", "result"},
	})
	metricSeconds = metric.NewHistogramVec(&metric.HistogramVecOpts{
		Namespace: "music",
		Name:      "engine_seconds",
		Help:      "Time of a call to the engine, its wait in the queue included.",
		Labels:    []string{"method"},
		Buckets:   []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 3, 5, 8, 13, 20, 30},
	})
	metricInflight = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "engine_inflight",
		Help:      "Calls in the engine now.",
		Labels:    []string{},
	})
	metricQueued = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "engine_queued",
		Help:      "Calls waiting for a slot of the engine.",
		Labels:    []string{},
	})
	metricStreamInflight = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "source_inflight",
		Help:      "Recordings being taken from the source now.",
		Labels:    []string{},
	})
	metricStreamQueued = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "source_queued",
		Help:      "Recordings waiting for their turn at the source.",
		Labels:    []string{},
	})
)

// gateGauges are the gauges of a gate.
type gateGauges struct{ inflight, queued metric.GaugeVec }

var (
	callGauges   = &gateGauges{inflight: metricInflight, queued: metricQueued}
	streamGauges = &gateGauges{inflight: metricStreamInflight, queued: metricStreamQueued}
)
