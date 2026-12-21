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

package core

import (
	"context"
	"time"

	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
	"github.com/zeromicro/go-zero/core/threading"
)

// The size of the libraries of all users together, a track counted once
// (ADR 0077 §4): how much storing them would take is decided by it. The
// figures of each user are printed by "pluma-admin music library-stats"
// and never go to the metrics.
var (
	metricLibraryTracks = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "library_tracks",
		Help:      "Different tracks in the libraries of all users.",
		Labels:    []string{},
	})
	metricLibrarySeconds = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "library_seconds",
		Help:      "Length of the different tracks in the libraries of all users.",
		Labels:    []string{},
	})
	metricLibraryBytes = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "library_bytes",
		Help:      "Estimated size of those tracks, by quality: youtube (128 kbit/s), aac256, lossless (900 kbit/s).",
		Labels:    []string{"quality"},
	})
	metricPlays = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "plays_30d",
		Help:      "Listens of the last 30 days, by whether the track is in the library of the listener.",
		Labels:    []string{"saved"},
	})
	metricPlayedTracks = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "played_tracks_30d",
		Help:      "Different tracks listened to in the last 30 days.",
		Labels:    []string{},
	})
)

const (
	// statsEvery is how often the libraries are measured, the first time
	// at the start of the service; statsRetry after a failure.
	statsEvery   = 24 * time.Hour
	statsRetry   = 10 * time.Minute
	statsTimeout = 5 * time.Minute
)

// libraryMeter measures the libraries (*musiclibrary.Store).
type libraryMeter interface {
	Stats(ctx context.Context) (*musiclibrary.LibraryStats, error)
}

// MeasureLibraries measures the libraries now and then once a day until
// ctx ends.
func MeasureLibraries(ctx context.Context, m libraryMeter) {
	threading.GoSafe(func() {
		for {
			wait := statsEvery
			if err := measureLibraries(ctx, m); err != nil {
				logx.WithContext(ctx).Errorf("music: the statistics of the libraries: %v", err)
				wait = statsRetry
			}
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
	})
}

func measureLibraries(ctx context.Context, m libraryMeter) error {
	ctx, cancel := context.WithTimeout(ctx, statsTimeout)
	defer cancel()
	st, err := m.Stats(ctx)
	if err != nil {
		return err
	}
	all := st.All
	metricLibraryTracks.Set(float64(all.Tracks))
	metricLibrarySeconds.Set(float64(all.Seconds))
	metricLibraryBytes.Set(float64(all.Bytes(musiclibrary.KbpsYouTube)), "youtube")
	metricLibraryBytes.Set(float64(all.Bytes(musiclibrary.KbpsAAC256)), "aac256")
	metricLibraryBytes.Set(float64(all.Bytes(musiclibrary.KbpsLossless)), "lossless")
	metricPlays.Set(float64(all.SavedPlays), "yes")
	metricPlays.Set(float64(all.Plays-all.SavedPlays), "no")
	metricPlayedTracks.Set(float64(all.PlayedTracks))
	return nil
}
