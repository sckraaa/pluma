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

// Metrics of the files (docs/ops/music.md). None of them names a track or a
// user.
type cacheMetrics struct {
	requests, fetches, evictions metric.CounterVec
	seconds                      metric.HistogramVec
	bytes, limit, files          metric.GaugeVec
}

// newMetrics makes the metrics of a cache: music_<what>files_total,
// music_<prefix>fetches_total and so on; name is what the files are.
func newMetrics(requests, prefix, name string, buckets []float64) *cacheMetrics {
	gauge := func(n, help string) metric.GaugeVec {
		return metric.NewGaugeVec(&metric.GaugeVecOpts{Namespace: "music", Name: prefix + n, Help: help, Labels: []string{}})
	}
	return &cacheMetrics{
		requests: metric.NewCounterVec(&metric.CounterVecOpts{
			Namespace: "music",
			Name:      requests,
			Help:      "Requests for " + name + ", by result: cached, fetched (taken from the source while the request waited), preparing (the fetch goes on), gone (the source has none), unavailable (the source does not answer), error.",
			Labels:    []string{"result"},
		}),
		fetches: metric.NewCounterVec(&metric.CounterVecOpts{
			Namespace: "music",
			Name:      prefix + "fetches_total",
			Help:      "Fetches of " + name + " from the source, by result: ok, gone, unavailable, no_space, interrupted, error.",
			Labels:    []string{"result"},
		}),
		seconds: metric.NewHistogramVec(&metric.HistogramVecOpts{
			Namespace: "music",
			Name:      prefix + "fetch_seconds",
			Help:      "Time of a fetch that ended with a file, its wait for a turn included.",
			Labels:    []string{},
			Buckets:   buckets,
		}),
		bytes: gauge("cache_bytes", "Bytes of "+name+" in the cache."),
		limit: gauge("cache_limit_bytes", "The limit of the cache of "+name+" (MaxBytes)."),
		files: gauge("cache_files", "How many "+name+" are in the cache."),
		evictions: metric.NewCounterVec(&metric.CounterVecOpts{
			Namespace: "music",
			Name:      prefix + "evictions_total",
			Help:      "Files that left the cache, by reason: age (the longest not asked for), limit (handed out within a day, but the disk limit is stronger), lost (missing or damaged on the disk).",
			Labels:    []string{"reason"},
		}),
	}
}

var (
	audioMetrics = newMetrics("track_files_total", "", "audio files", []float64{0.5, 1, 1.5, 2, 3, 5, 8, 10, 13, 20, 40, 80, 160})
	clipMetrics  = newMetrics("clip_files_total", "clip_", "music videos", []float64{2, 3, 5, 8, 10, 13, 20, 40, 80, 160, 320, 640})

	metricUnavailable = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "unavailable_tracks",
		Help:      "Tracks marked as having no recording at the source.",
		Labels:    []string{},
	})
	metricClipLookups = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "clip_lookups_total",
		Help:      "Searches for the music video of a track, by result: found, none, limited (the source refuses this address for now), unavailable.",
		Labels:    []string{"result"},
	})
)

// Reasons of cacheMetrics.evictions.
const (
	reasonAge   = "age"
	reasonLimit = "limit"
	reasonLost  = "lost"
)
