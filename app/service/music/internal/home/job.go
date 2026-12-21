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
	"context"
	"errors"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
	"github.com/zeromicro/go-zero/core/threading"
)

const (
	// tickEvery is how often the job looks for what is due: the charts of a
	// country chartEvery after they were read, the lists of a user when they
	// say (SavePersonalLists). What failed is due at the next tick; a country
	// the source has no chart of is asked for a day later.
	tickEvery  = 10 * time.Minute
	chartEvery = 24 * time.Hour
	// chartMaxAge is how old a country's chart may be and still count: one
	// that cannot be read for a day or two does not change the merged
	// chart, one the source gave up leaves it.
	chartMaxAge = 14 * 24 * time.Hour
	// countrySize is how many places of a country's chart are asked for.
	countrySize = 100
	// plumaWindow is the time whose plays are in the chart of Pluma.
	plumaWindow = 30 * 24 * time.Hour
	// plumaMin is how many tracks make a chart of Pluma: before that there
	// is none.
	plumaMin = 10
	// chartTries and chartAgain bound the asks for one country: the engine
	// loads two countries at a time and refuses the others meanwhile.
	chartTries = 3
	chartAgain = 10 * time.Second
	// usersPerTick bounds the users whose lists one tick makes, so that the
	// charts are looked at in between.
	usersPerTick = 50
	// activeFor is how long after their last play or save the lists of a
	// user are made again every day.
	activeFor = 30 * 24 * time.Hour
	// coverWait bounds the wait for the covers of a list, stored ahead for
	// those who open it, coverPart how many are asked for at once.
	coverWait = 30 * time.Second
	coverPart = 16
)

var (
	metricChartUpdated = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "music",
		Name:      "chart_updated_timestamp_seconds",
		Help:      "When a chart was last made: cis, world, pluma.",
		Labels:    []string{"chart"},
	})
	metricCountryCharts = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "country_charts_total",
		Help:      "Readings of the charts of countries, by result: ok, empty, unavailable, error.",
		Labels:    []string{"result"},
	})
	metricPersonal = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "music",
		Name:      "personal_lists_total",
		Help:      "Times the personal lists of a user were made, by result: ok, partial (the engine did not answer), error.",
		Labels:    []string{"result"},
	})
)

// Run makes the charts and the personal lists, at once and then as they are
// due, until ctx ends.
func (h *Home) Run(ctx context.Context) {
	threading.GoSafe(func() {
		t := time.NewTicker(tickEvery)
		defer t.Stop()
		for {
			threading.RunSafe(func() { h.tick(ctx) })
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	})
}

func (h *Home) tick(ctx context.Context) {
	if err := h.makeCharts(ctx); err != nil && ctx.Err() == nil {
		logx.WithContext(ctx).Errorf("music: the charts: %v", err)
	}
	if err := h.makePersonal(ctx); err != nil && ctx.Err() == nil {
		logx.WithContext(ctx).Errorf("music: the personal lists: %v", err)
	}
}

// makeCharts reads the charts of the countries that are due and makes the
// charts of the clients anew when one of them changed. A country that
// cannot be read keeps its last chart.
func (h *Home) makeCharts(ctx context.Context) error {
	made, err := h.library.Lists(ctx, musiclibrary.Chart, 0)
	if err != nil {
		return err
	}
	for name, l := range made {
		metricChartUpdated.Set(float64(l.UpdatedAt.Unix()), name)
	}
	if h.now().Sub(h.plumaAt) >= chartEvery {
		if err := h.makePlumaChart(ctx); err != nil {
			return err
		}
		h.plumaAt, h.merged = h.now(), false
	}
	countries, err := h.library.Lists(ctx, musiclibrary.CountryChart, 0)
	if err != nil {
		return err
	}
	changed := !h.merged
	asked := map[string]bool{ChartPluma: true}
	for _, s := range append(append([]source{}, h.cis...), h.world...) {
		if asked[s.name] {
			continue
		}
		asked[s.name] = true
		if l := countries[s.name]; l != nil && h.now().Sub(l.UpdatedAt) < chartEvery || h.now().Sub(h.emptyAt[s.name]) < chartEvery {
			continue
		}
		read, err := h.readCountry(ctx, s.name)
		if err != nil {
			return err
		}
		changed = changed || read
	}
	if !changed {
		return nil
	}
	for _, c := range []struct {
		name    string
		sources []source
	}{{ChartCIS, h.cis}, {ChartWorld, h.world}} {
		if err := h.mergeChart(ctx, c.name, c.sources); err != nil {
			return err
		}
	}
	h.merged = true
	return nil
}

// readCountry reads the chart of a country and keeps it; false when the
// source gave none now, which leaves the last one.
func (h *Home) readCountry(ctx context.Context, country string) (bool, error) {
	var (
		songs []engine.Song
		err   error
	)
	for try := 1; ; try++ {
		if songs, err = h.engine.TopChart(ctx, country, countrySize); err == nil || try == chartTries {
			break
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(h.again):
		}
	}
	if err != nil {
		metricCountryCharts.Inc("unavailable")
		logx.WithContext(ctx).Infof("music: the chart of %s: %v", country, err)
		return false, nil
	}
	if len(songs) == 0 {
		h.emptyAt[country] = h.now()
		metricCountryCharts.Inc("empty")
		logx.WithContext(ctx).Errorf("music: the source has no chart of %s", country)
		return false, nil
	}
	list, err := h.register(ctx, songs)
	if err == nil {
		err = h.library.SaveList(ctx, musiclibrary.CountryChart, country, songIDs(list))
	}
	if err != nil {
		metricCountryCharts.Inc("error")
		return false, err
	}
	metricCountryCharts.Inc("ok")
	return true, nil
}

// makePlumaChart makes the chart of what the users of Pluma listen to; with
// too few listeners it has no tracks.
func (h *Home) makePlumaChart(ctx context.Context) error {
	ids, err := h.library.MostHeard(ctx, h.now().Add(-plumaWindow), h.minListeners, ChartSize)
	if err != nil {
		return err
	}
	entries, err := h.entries(ctx, ids)
	if err != nil {
		return err
	}
	ids = mergeCharts([]ranked{{weight: 1, entries: entries}}, ChartSize)
	if len(ids) < plumaMin {
		ids = nil
	}
	return h.saveChart(ctx, ChartPluma, ids)
}

// mergeChart makes a chart of its sources. With none of them read lately the
// chart stays as it was.
func (h *Home) mergeChart(ctx context.Context, name string, sources []source) error {
	countries, err := h.library.Lists(ctx, musiclibrary.CountryChart, 0)
	if err != nil {
		return err
	}
	charts, err := h.library.Lists(ctx, musiclibrary.Chart, 0)
	if err != nil {
		return err
	}
	var parts []ranked
	for _, s := range sources {
		l := countries[s.name]
		if s.name == ChartPluma {
			l = charts[ChartPluma]
		}
		if l == nil || len(l.Items) == 0 || h.now().Sub(l.UpdatedAt) > chartMaxAge {
			continue
		}
		entries, err := h.entries(ctx, l.Items)
		if err != nil {
			return err
		}
		parts = append(parts, ranked{weight: s.weight, entries: entries})
	}
	ids := mergeCharts(parts, ChartSize)
	if len(ids) == 0 {
		return nil
	}
	return h.saveChart(ctx, name, ids)
}

func (h *Home) saveChart(ctx context.Context, name string, ids []int64) error {
	if err := h.library.SaveList(ctx, musiclibrary.Chart, name, ids); err != nil {
		return err
	}
	metricChartUpdated.Set(float64(h.now().Unix()), name)
	return h.storeCovers(ctx, ids)
}

// entries are the tracks of ids as places of a chart.
func (h *Home) entries(ctx context.Context, ids []int64) ([]entry, error) {
	names, err := h.registry.Names(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]entry, 0, len(ids))
	for _, id := range ids {
		if n := names[id]; n != nil {
			out = append(out, entry{id: id, key: song{title: n.Title, performer: n.Performer}.key()})
		}
	}
	return out, nil
}

// storeCovers stores the covers of tracks ahead, so that they are there when
// the list is opened, also with the engine down. A cover that fails is one
// the answers try again.
func (h *Home) storeCovers(ctx context.Context, ids []int64) error {
	tracks, err := h.registry.Tracks(ctx, ids)
	if err != nil {
		return err
	}
	covers := make([]*registry.Cover, 0, len(tracks))
	for _, t := range tracks {
		covers = append(covers, t.Cover)
	}
	h.ensureCovers(ctx, covers)
	return nil
}

func (h *Home) ensureCovers(ctx context.Context, covers []*registry.Cover) {
	for start := 0; start < len(covers) && ctx.Err() == nil; start += coverPart {
		h.registry.EnsureCovers(ctx, covers[start:min(start+coverPart, len(covers))], coverWait)
	}
}

// makePersonal makes the lists of the users who are due. With the engine not
// answering it goes on to the next user at the next tick only: every one of
// them would wait for it in vain.
func (h *Home) makePersonal(ctx context.Context) error {
	users, err := h.library.DueLists(ctx, h.now(), h.now().Add(-activeFor), usersPerTick)
	if err != nil {
		return err
	}
	var failed error
	for _, user := range users {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		answered, err := h.makeFor(ctx, user)
		if err != nil {
			metricPersonal.Inc("error")
			failed = errors.Join(failed, err)
			continue
		}
		if !answered {
			metricPersonal.Inc("partial")
			return failed
		}
		metricPersonal.Inc("ok")
	}
	return failed
}
