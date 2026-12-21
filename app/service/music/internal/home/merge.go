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

package home

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// The names of the charts (musiclibrary.Chart).
const (
	ChartCIS   = "cis"
	ChartWorld = "world"
	ChartPluma = "pluma"
)

const (
	// ChartSize is how many places a chart has; the source gives a country
	// 50.
	ChartSize = 100
	// DefaultCIS is Charts.CIS when it is not set: Kazakhstan alone, the
	// owner's decision of 2026-12-21 (the clients call the chart "CIS").
	DefaultCIS = "kz"
	// DefaultWorld is Charts.World when it is not set: large markets, the
	// larger ones heavier.
	DefaultWorld = "us:4,gb:2,de:2,jp:2,fr:2,br:1,mx:1,ca:1,it:1,es:1,kr:1,in:1,au:1,tr:1"
	// DefaultMinListeners is Charts.MinListeners when it is not set.
	DefaultMinListeners = 5
)

// Charts is Charts of music.yaml.
type Charts struct {
	// CIS and World are what the charts of these names are merged from:
	// countries by their ISO 3166 codes, each with the weight of its votes
	// after a colon (1 without one), and "pluma" for the chart of Pluma:
	// "kz", "kz:2,uz,pluma:0.5". Empty: DefaultCIS, DefaultWorld.
	CIS   string `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	World string `json:",optional"` //nolint:staticcheck // as above
	// MinListeners is how many different users must have listened to a track
	// for it to be in the chart of Pluma, so that the chart never tells what
	// one person plays.
	MinListeners int `json:",default=5"` //nolint:staticcheck // as above
}

// source is one of the charts another is merged from.
type source struct {
	name   string // a country code or ChartPluma
	weight float64
}

// parseSources reads Charts.CIS or Charts.World.
func parseSources(s, def string) ([]source, error) {
	if strings.TrimSpace(s) == "" {
		s = def
	}
	var out []source
	for _, part := range strings.Split(s, ",") {
		name, w, weighted := strings.Cut(strings.TrimSpace(part), ":")
		name = strings.ToLower(strings.TrimSpace(name))
		country := len(name) == 2 && strings.IndexFunc(name, func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsLetter(r) }) < 0
		if !country && name != ChartPluma {
			return nil, fmt.Errorf("music: charts: %q is neither a country code nor %q", name, ChartPluma)
		}
		if slices.ContainsFunc(out, func(o source) bool { return o.name == name }) {
			return nil, fmt.Errorf("music: charts: %q is there twice", name)
		}
		weight := 1.0
		if weighted {
			var err error
			if weight, err = strconv.ParseFloat(strings.TrimSpace(w), 64); err != nil || !(weight > 0 && weight <= 1000) {
				return nil, fmt.Errorf("music: charts: the weight %q of %q", w, name)
			}
		}
		out = append(out, source{name: name, weight: weight})
	}
	return out, nil
}

// entry is a place of a chart: a track and the key it is one song by
// (identity.TrackKey): two records of a song take one place.
type entry struct {
	id  int64
	key string
}

// ranked is a chart to merge with the weight of its votes.
type ranked struct {
	weight  float64
	entries []entry
}

// mergeCharts merges charts into one of at most limit tracks by a weighted
// Borda count: in each chart the first place gets the weight of the chart,
// each next one less by an equal step down to the length of the longest
// chart, and a track no chart has gets nothing. A song many countries play
// so comes before the favourite of one. Songs with equal points keep the
// order of their best place, then that of the charts. The track of a song is
// the one of the chart that gave it the most points.
func mergeCharts(charts []ranked, limit int) []int64 {
	longest := 0
	for _, c := range charts {
		longest = max(longest, len(c.entries))
	}
	type song struct {
		id         int64
		points     float64
		most       float64
		best, seen int
	}
	songs := map[string]*song{}
	var order []*song
	for _, c := range charts {
		inChart := map[string]bool{}
		for place, e := range c.entries {
			if inChart[e.key] {
				continue
			}
			inChart[e.key] = true
			points := c.weight * float64(longest-place) / float64(longest)
			s, ok := songs[e.key]
			if !ok {
				s = &song{id: e.id, best: place, seen: len(order)}
				songs[e.key] = s
				order = append(order, s)
			}
			s.points += points
			s.best = min(s.best, place)
			if points > s.most {
				s.id, s.most = e.id, points
			}
		}
	}
	slices.SortStableFunc(order, func(a, b *song) int {
		return cmp.Or(cmp.Compare(b.points, a.points), cmp.Compare(a.best, b.best), cmp.Compare(a.seen, b.seen))
	})
	out := make([]int64, 0, min(limit, len(order)))
	for _, s := range order[:min(limit, len(order))] {
		out = append(out, s.id)
	}
	return out
}
