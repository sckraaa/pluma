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
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
	"github.com/teamgram/teamgram-server/pkg/langpack"
)

func TestParseSources(t *testing.T) {
	for _, c := range []struct {
		in, want string
	}{
		{"", "[{kz 1}]"},
		{"  ", "[{kz 1}]"},
		{"KZ", "[{kz 1}]"},
		{"kz:2, uz ,pluma:0.5", "[{kz 2} {uz 1} {pluma 0.5}]"},
		{"kaz", ""}, {"kz,", ""}, {"k1", ""}, {"кз", ""},
		{"kz:0", ""}, {"kz:-1", ""}, {"kz:x", ""}, {"kz:NaN", ""}, {"kz:Inf", ""}, {"kz,KZ", ""},
	} {
		got, err := parseSources(c.in, DefaultCIS)
		if (err != nil) != (c.want == "") || err == nil && fmt.Sprint(got) != c.want {
			t.Errorf("%q: %v %v, want %s", c.in, got, err, c.want)
		}
	}
	if world, err := parseSources("", DefaultWorld); err != nil || len(world) < 10 {
		t.Errorf("the default of the world: %v %v", world, err)
	}
	for _, c := range []Charts{{CIS: "russia"}, {World: "us:heavy"}, {MinListeners: 1}, {MinListeners: -1}} {
		if _, err := New(c, nil, nil, nil); err == nil {
			t.Errorf("%+v is taken", c)
		}
	}
}

// chart makes the entries of a chart of "id" or "id=key" words.
func chart(weight float64, places string) ranked {
	r := ranked{weight: weight}
	for _, w := range strings.Fields(places) {
		var id int64
		name, key, ok := strings.Cut(w, "=")
		if !ok {
			key = name
		}
		if _, err := fmt.Sscan(name, &id); err != nil {
			panic(err)
		}
		r.entries = append(r.entries, entry{id: id, key: key})
	}
	return r
}

func TestMergeCharts(t *testing.T) {
	for _, c := range []struct {
		name   string
		charts []ranked
		limit  int
		want   []int64
	}{
		{"nothing", nil, 10, nil},
		{"empty charts", []ranked{chart(1, ""), chart(2, "")}, 10, nil},
		{"one country is its chart", []ranked{chart(1, "3 1 2")}, 10, []int64{3, 1, 2}},
		{"the limit", []ranked{chart(1, "3 1 2")}, 2, []int64{3, 1}},
		// 3 places: 1, 2/3 and 1/3 of the weight. 2 has 2/3+1, 1 has 1, 3 has
		// 1/3+2/3, 4 has 1/3; 1 is first somewhere, 3 is not.
		{"heard in both comes first", []ranked{chart(1, "1 2 3"), chart(1, "2 3 4")}, 10, []int64{2, 1, 3, 4}},
		{"a heavier country", []ranked{chart(1, "1 2"), chart(3, "3 4")}, 10, []int64{3, 4, 1, 2}},
		{"places over the weight", []ranked{chart(1, "1 2 3 4"), chart(1.5, "5 6 7 1")}, 10, []int64{5, 1, 6, 2, 7, 3, 4}},
		// The first place of a short chart is worth as much as that of a long
		// one.
		{"a short chart", []ranked{chart(1, "1 2 3 4"), chart(1, "9")}, 10, []int64{1, 9, 2, 3, 4}},
		{"equal points keep the order of the charts", []ranked{chart(1, "1"), chart(1, "2")}, 10, []int64{1, 2}},
		{"one song under two ids", []ranked{chart(1, "1=a 2"), chart(2, "3=a 4")}, 10, []int64{3, 4, 2}},
		{"twice in one chart counts once", []ranked{chart(1, "1=a 2=a 3")}, 10, []int64{1, 3}},
	} {
		if got := mergeCharts(c.charts, c.limit); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func songsOf(lines ...string) []song {
	var out []song
	for i, l := range lines {
		p, title, _ := strings.Cut(l, " — ")
		out = append(out, song{id: int64(i + 1), performer: p, title: title})
	}
	return out
}

func TestArrange(t *testing.T) {
	for _, c := range []struct {
		name string
		in   []song
		a    arrangement
		want []int64
	}{
		{"nothing", nil, arrangement{limit: 5, perAct: 2}, nil},
		{"others in their order", songsOf("A — 1a", "B — 1b", "C — 1c"), arrangement{limit: 5, perAct: 2}, []int64{1, 2, 3}},
		{"the limit", songsOf("A — 1a", "B — 1b", "C — 1c"), arrangement{limit: 2, perAct: 2}, []int64{1, 2}},
		{"a title twice, by another and in Latin letters", songsOf("Кино — Последний герой", "B — Song", "Би-2 — Posledniy geroy (Live)"), arrangement{limit: 5, perAct: 2}, []int64{1, 2}},
		{"an act apart", songsOf("A — a1", "A — a2", "B — b1", "C — c1", "D — d1"), arrangement{limit: 5, perAct: 2}, []int64{1, 3, 4, 2, 5}},
		{"two in turn when there are no others", songsOf("A — a1", "A — a2", "B — b1", "B — b2"), arrangement{limit: 5, perAct: 2}, []int64{1, 3, 2, 4}},
		{"a list ends rather than go on with one act", songsOf("A — a1", "B — b1", "A — a2", "A — a3", "A — a4"), arrangement{limit: 5, perAct: 5}, []int64{1, 2, 3}},
		{"one act under many lines", songsOf("Miyagi & Эндшпиль — a1", "Miyagi feat. X — a2", "MiyaGi, Рем Дигга — a3", "B — b1", "C — c1", "D — d1"), arrangement{limit: 6, perAct: 2}, []int64{1, 4, 5, 2, 6}},
		{"the act of the seed", songsOf("A — a1", "B — b1", "C — c1", "A — a2", "D — d1", "E — e1", "A — a3"), arrangement{limit: 9, perAct: 1, perSeed: 2, seed: "a"}, []int64{1, 2, 3, 4, 5, 6}},
		{"known ones", songsOf("A — a1", "B — b1", "B — a1x"), arrangement{limit: 5, perAct: 2, known: map[string]bool{identity.TrackKey("A", "a1"): true}, titles: map[string]bool{"a1x": true}}, []int64{2}},
	} {
		if got := songIDs(arrange(c.in, c.a)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The radios of the measurement of 2026-12-21 that had its defects: titles
// that came twice (r01, r19) and ten songs of one act at the end (r08,
// under three lines of the catalog).
func TestArrangeMeasuredRadios(t *testing.T) {
	b, err := os.ReadFile("testdata/radios.json")
	if err != nil {
		t.Fatal(err)
	}
	var radios []struct {
		ID     string
		Seed   struct{ Artist, Title string }
		Tracks []struct{ Artist, Title string }
	}
	if err := json.Unmarshal(b, &radios); err != nil {
		t.Fatal(err)
	}
	check := func(list []song) (titles, run int) {
		seen := map[string]bool{}
		last, n := "", 0
		for _, s := range list {
			if seen[s.titleKey()] {
				titles++
			}
			seen[s.titleKey()] = true
			if act := lead(s.performer); act == last {
				n++
			} else {
				last, n = act, 1
			}
			run = max(run, n)
		}
		return titles, run
	}
	for _, r := range radios {
		var in []song
		for i, tr := range r.Tracks {
			in = append(in, song{id: int64(i + 1), performer: tr.Artist, title: tr.Title})
		}
		if titles, run := check(in); titles == 0 && run < 3 {
			t.Errorf("%s has none of the defects as measured", r.ID)
		}
		out := arrange(in, arrangement{limit: 30, perAct: 3, perSeed: 6, seed: lead(r.Seed.Artist)})
		titles, run := check(out)
		if titles != 0 || run > 1 {
			t.Errorf("%s: %d titles again, %d songs of one act in a row", r.ID, titles, run)
		}
		if len(out) < 18 {
			t.Errorf("%s: %d songs of %d are left", r.ID, len(out), len(in))
		}
	}
}

func TestGenreOf(t *testing.T) {
	for in, want := range map[string]string{
		"Rap/Hip Hop": "hiphop", "Hip-Hop/Rap": "hiphop", "Rock": "rock", "Indie Rock": "alternative", "Folk Metal": "metal",
		"R&B": "soul", "Soul & Funk": "soul", "Dance": "electronic", "Electro": "electronic", "Synth Pop": "pop",
		"Films/Games": "", "Kids": "", "": "", "Rockabilly": "",
	} {
		if got := genreOf(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for _, g := range genreWords {
		if !slices.Contains(Genres, g.genre) {
			t.Errorf("%q is of %q, which no mix is made for", g.words, g.genre)
		}
	}
}

func TestReissue(t *testing.T) {
	for title, want := range map[string]bool{
		"I AM 2": false, "Here For It All": false, "Alive": false, "Жить": false,
		"Daydream (30th Anniversary Edition)": true, "Boss (Remixes)": true, "Концерт в Олимпийском": true,
		"Лучшее": true, "Glitter (Deluxe Edition)": true, "Группа крови (Remastered)": true,
	} {
		if got := reissue(title); got != want {
			t.Errorf("%q: %v", title, got)
		}
	}
}

// Every section has its title in the packs of the five clients, by the key
// of its kind.
func TestKindsHaveTitles(t *testing.T) {
	camel := func(kind string) string {
		var b strings.Builder
		for _, w := range strings.Split(kind, "_") {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
		return b.String()
	}
	keys := langpack.PatchKeys()
	for _, kind := range Kinds() {
		for pack, key := range map[string]string{
			"android":  "PlumaMusicHome" + camel(kind),
			"ios":      "Pluma.Music.Home." + camel(kind),
			"macos":    "Pluma.Music.Home." + camel(kind),
			"webk":     "Pluma.Music.Home." + camel(kind),
			"tdesktop": "lng_pluma_music_home_" + kind,
		} {
			if !slices.Contains(keys[pack], key) {
				t.Errorf("%s: no key %s", pack, key)
			}
		}
		if len(kind) > 32 {
			t.Errorf("%s does not fit music_lists.name", kind)
		}
	}
}
