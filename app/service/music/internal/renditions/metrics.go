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

package renditions

import "github.com/zeromicro/go-zero/core/metric"

// Metrics of the audio files (docs/ops/music.md). None of them names a
// track or a user.
var (
	metricRequests = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "track_files_total",
		Help:      "Files of tracks asked for, by result: cached, fetched (taken from the source while the request waited), preparing (the fetch goes on), gone (the source has no recording), unavailable (the source or the engine does not answer), error.",
		Labels:    []string{"result"},
	})
	metricFetches = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "fetches_total",
		Help:      "Fetches of tracks from the source, by result: ok, gone, unavailable, no_space, interrupted, error.",
		Labels:    []string{"result"},
	})
	metricFetchSeconds = metric.NewHistogramVec(&metric.HistogramVecOpts{
		Namespace: "music",
		Name:      "fetch_seconds",
		Help:      "Time of a fetch that ended with a file, its wait for a turn included.",
		Labels:    []string{},
		Buckets:   []float64{0.5, 1, 1.5, 2, 3, 5, 8, 10, 13, 20, 40, 80, 160},
	})
	metricCacheBytes = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "cache_bytes",
		Help:      "Bytes of the audio files in the cache.",
		Labels:    []string{},
	})
	metricCacheLimit = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "cache_limit_bytes",
		Help:      "The limit of the cache (Renditions.MaxBytes).",
		Labels:    []string{},
	})
	metricCacheFiles = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "cache_files",
		Help:      "Audio files in the cache.",
		Labels:    []string{},
	})
	metricUnavailable = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "unavailable_tracks",
		Help:      "Tracks marked as having no recording at the source.",
		Labels:    []string{},
	})
	metricEvictions = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "evictions_total",
		Help:      "Files that left the cache, by reason: age (the longest not asked for), limit (handed out within a day, but the disk limit is stronger), lost (missing or damaged on the disk).",
		Labels:    []string{"reason"},
	})
)

// Reasons of metricEvictions.
const (
	reasonAge   = "age"
	reasonLimit = "limit"
	reasonLost  = "lost"
)
