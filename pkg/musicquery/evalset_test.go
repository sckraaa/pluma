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

package musicquery

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The evaluation set of the Music search (testdata/evalset-v3.json, version
// 3.0 of 2026-12-22: the 47 queries of version 2 and 24 of transliteration,
// the wrong keyboard layout and albums) and the rows its queries were
// answered with in three recorded runs (testdata/engine-rows.json). The judge
// below is the one the first two runs were scored with, so a rank here is the
// rank they report.

// evalRuns are the recorded runs. The first two are of the engine alone and
// have the queries of version 2, the third is of the service and has the new
// ones.
var evalRuns = []string{"no-lastfm-2026-12-21-v2", "lastfm-2026-12-21-paced-retry", "stand-2026-12-22"}

const (
	evalQueries   = 71
	engineQueries = 47
)

// retyped are the queries of the set typed with the wrong keyboard layout on
// purpose, by what was meant.
var retyped = map[string]string{
	"s21": "кино группа крови",
	"s58": "виктор цой",
	"s59": "земфира искала",
	"s60": "сплин выхода нет",
	"s61": "король и шут лесник",
	"s62": "queen bohemian rhapsody",
	"s63": "radiohead creep",
	"s70": "сплин гранатовый альбом",
}

// queriesOf are the queries of the set that the run has.
func queriesOf(set *evalSet, run string) []evalQuery {
	if run == "stand-2026-12-22" {
		return set.Search[engineQueries:]
	}
	return set.Search[:engineQueries]
}

type evalSet struct {
	Version string              `json:"version"`
	Aliases map[string][]string `json:"aliases"`
	Search  []evalQuery         `json:"search"`
}

type evalQuery struct {
	ID      string `json:"id"`
	Class   string `json:"class"`
	Query   string `json:"query"`
	Primary string `json:"primary"`
	Expect  struct {
		Song *struct {
			Artists      []string `json:"artists"`
			Titles       []string `json:"titles"`
			VersionWords []string `json:"version_words"`
		} `json:"song"`
		Album *struct {
			Artists []string `json:"artists"`
			Names   []string `json:"names"`
		} `json:"album"`
		Artist *struct {
			Names []string `json:"names"`
		} `json:"artist"`
	} `json:"expect"`
}

type engineRows struct {
	Runs []struct {
		Run     string `json:"run"`
		Queries []struct {
			ID    string `json:"id"`
			Query string `json:"query"`
			Songs []struct {
				Artist string `json:"artist"`
				Title  string `json:"title"`
				Album  string `json:"album"`
			} `json:"songs"`
			Albums []struct {
				Artist string `json:"artist"`
				Name   string `json:"name"`
			} `json:"albums"`
			Artists      []string `json:"artists"`
			RecordedRank *int     `json:"recorded_rank"`
		} `json:"queries"`
	} `json:"runs"`
}

func loadJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func loadEvalSet(t *testing.T) evalSet {
	t.Helper()
	var s evalSet
	loadJSON(t, "testdata/evalset-v3.json", &s)
	if s.Version != "3.0" || len(s.Search) != evalQueries {
		t.Fatalf("evalset: version %q with %d queries, want 3.0 with %d", s.Version, len(s.Search), evalQueries)
	}
	return s
}

// results turns one recorded answer into engine rows with made-up IDs.
func (e *engineRows) results(run, id string) (Results, *int, bool) {
	for _, r := range e.Runs {
		if r.Run != run {
			continue
		}
		for _, q := range r.Queries {
			if q.ID != id {
				continue
			}
			var res Results
			for i, s := range q.Songs {
				res.Songs = append(res.Songs, Song{ID: fmt.Sprintf("%s/song/%d", id, i), Artist: s.Artist, Title: s.Title, Album: s.Album})
			}
			for i, a := range q.Albums {
				res.Albums = append(res.Albums, Album{ID: fmt.Sprintf("%s/album/%d", id, i), Artist: a.Artist, Name: a.Name})
			}
			for i, a := range q.Artists {
				res.Artists = append(res.Artists, Artist{ID: fmt.Sprintf("%s/artist/%d", id, i), Name: a})
			}
			return res, q.RecordedRank, true
		}
	}
	return Results{}, nil, false
}

// The judge of the evaluation runs (eval/run_eval.py, harness 1.2), ported
// line by line.

var (
	judgeOtherVersion = regexp.MustCompile(`(?:^| )(live|remix|rmx|remixed|cover|karaoke|instrumental|acoustic|demo|slowed|sped up|nightcore|mashup|tribute|кавер|ремикс|концерт\pL*|акустик\pL*|акустическ\pL*|караоке|минус\pL*|инструментал\pL*)(?: |$)`)
	judgeNotArtist    = regexp.MustCompile(`(^| )(tribute|karaoke|трибьют|караоке|кавер|cover)( |$)`)
	judgeNonWord      = regexp.MustCompile(`[^0-9a-zа-яәіңғүұқөһ]+`)
	judgeBrackets     = regexp.MustCompile(`\s*[\(\[][^\)\]]*[\)\]]`)
	judgeTail         = regexp.MustCompile(`\s+[-–—]\s+`)
	judgeSplit        = regexp.MustCompile(`(?i)\s*(?:,|;|&|/|\bfeat\.?|\bft\.?|\bfeaturing\b|×|\bx\b)\s*`)
)

func judgeNorm(s string) string {
	s = norm.NFKD.String(strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(judgeNonWord.ReplaceAllString(b.String(), " ")), " ")
}

func judgeStripTail(s string) string {
	return judgeTail.Split(strings.TrimSpace(judgeBrackets.ReplaceAllString(s, "")), -1)[0]
}

func judgeHasWords(hay, w string) bool {
	return w != "" && (hay == w || strings.HasPrefix(hay, w+" ") || strings.HasSuffix(hay, " "+w) || strings.Contains(hay, " "+w+" "))
}

func judgeIsArtist(set *evalSet, artist string, canonicals []string) bool {
	full := judgeNorm(artist)
	candidates := map[string]bool{full: true}
	for _, p := range judgeSplit.Split(artist, -1) {
		candidates[judgeNorm(p)] = true
	}
	for _, c := range canonicals {
		for _, name := range append([]string{c}, set.Aliases[c]...) {
			n := judgeNorm(name)
			if n == "" {
				continue
			}
			if candidates[n] {
				return true
			}
			if len([]rune(n)) >= 8 && !judgeNotArtist.MatchString(full) && judgeHasWords(full, n) {
				return true
			}
		}
	}
	return false
}

// judgeTitle is "strict", "loose" or "".
func judgeTitle(value string, wanted []string) string {
	full, base := judgeNorm(value), judgeNorm(judgeStripTail(value))
	loose := false
	for _, w := range wanted {
		n := judgeNorm(w)
		if n == "" {
			continue
		}
		if base == n || full == n {
			return "strict"
		}
		if judgeHasWords(full, n) {
			loose = true
		}
	}
	if loose {
		return "loose"
	}
	return ""
}

func judgeMarks(s string) map[string]bool {
	m := map[string]bool{}
	// The Python pattern uses lookarounds so neighbouring marks share a
	// space; padding the words does the same.
	padded := " " + strings.ReplaceAll(s, " ", "  ") + " "
	for _, g := range judgeOtherVersion.FindAllStringSubmatch(padded, -1) {
		m[g[1]] = true
	}
	return m
}

func judgeOtherVersionOf(title string, wanted []string) bool {
	marks := judgeMarks(judgeNorm(title))
	for _, w := range wanted {
		for k := range judgeMarks(judgeNorm(w)) {
			delete(marks, k)
		}
	}
	return len(marks) > 0
}

// judgeRank is the 1-based strict rank of the expected answer among the
// first 10 rows of the query's primary type, 0 when there is none.
func judgeRank(set *evalSet, q *evalQuery, a Answer) int {
	switch q.Primary {
	case "artist":
		for i, r := range a.Artists {
			if i == 10 {
				break
			}
			if judgeIsArtist(set, r.Name, q.Expect.Artist.Names) {
				return i + 1
			}
		}
	case "album":
		for i, r := range a.Albums {
			if i == 10 {
				break
			}
			if judgeIsArtist(set, r.Artist, q.Expect.Album.Artists) && judgeTitle(r.Name, q.Expect.Album.Names) == "strict" {
				return i + 1
			}
		}
	case "song":
		e := q.Expect.Song
		for i, r := range a.Songs {
			if i == 10 {
				break
			}
			if !judgeIsArtist(set, r.Artist, e.Artists) {
				continue
			}
			hit := judgeTitle(r.Title, e.Titles)
			if hit != "" && len(e.VersionWords) > 0 {
				hay := judgeNorm(r.Title + " " + r.Album)
				hit = "loose"
				for _, w := range e.VersionWords {
					if judgeHasWords(hay, judgeNorm(w)) {
						hit = "strict"
					}
				}
			} else if hit == "strict" && judgeOtherVersionOf(r.Title, e.Titles) {
				hit = "loose"
			}
			if hit == "strict" {
				return i + 1
			}
		}
	}
	return 0
}

// engineOrder is the answer as the engine gave it.
func engineOrder(r Results) Answer {
	return Answer{Results: r}
}

// knownUndecidable are the queries whose expected answer cannot be told from
// the text of the rows: several artists sing a song of exactly the asked
// title and no row says which is the original. The ranking must not put
// them lower than the engine did; it is not required to put them first.
var knownUndecidable = map[string]string{
	"s41": "Hallelujah: Cohen, Buckley, Pentatonix and Lindsey Stirling all sing it under the same title",
}

// TestRankEvalSet ranks the recorded rows of every query of the set: no
// query falls below the engine's own order, and every query whose expected
// answer is among the rows gets it first.
func TestRankEvalSet(t *testing.T) {
	set := loadEvalSet(t)
	var rows engineRows
	loadJSON(t, "testdata/engine-rows.json", &rows)
	for _, run := range evalRuns {
		firsts, present := 0, 0
		queries := queriesOf(&set, run)
		for i := range queries {
			q := &queries[i]
			res, recorded, ok := rows.results(run, q.ID)
			if !ok {
				t.Fatalf("%s %s: no recorded rows", run, q.ID)
			}
			before := judgeRank(&set, q, engineOrder(res))
			if recorded != nil && *recorded != before {
				t.Fatalf("%s %s: the judge gives rank %d to the engine's order, the run recorded %d", run, q.ID, before, *recorded)
			}
			after := judgeRank(&set, q, Rank(q.Query, Variants(q.Query), res))
			if before == 0 && after == 0 {
				continue
			}
			present++
			if after == 1 {
				firsts++
			}
			switch {
			case after == 0 || before != 0 && after > before:
				t.Errorf("%s %s %q: rank %d, the engine had it at %d", run, q.ID, q.Query, after, before)
			case after != 1 && knownUndecidable[q.ID] == "":
				t.Errorf("%s %s %q: rank %d, want 1 (the engine had it at %d)", run, q.ID, q.Query, after, before)
			}
		}
		t.Logf("%s: the expected answer first in %d of the %d queries whose rows have it", run, firsts, present)
	}
}

// TestRankPutsStudioFirst: for the songs of the set the engine answered with
// both the studio recording and a live take, a remix, an acoustic or a
// slowed upload, the studio recording comes first unless the query asked for
// the version; for the version queries the asked version comes first.
func TestRankPutsStudioFirst(t *testing.T) {
	set := loadEvalSet(t)
	var rows engineRows
	loadJSON(t, "testdata/engine-rows.json", &rows)
	cases := []struct{ run, id string }{
		{"no-lastfm-2026-12-21-v2", "s02"},       // ХОЧЕШЬ? before хочешь (live)
		{"no-lastfm-2026-12-21-v2", "s04"},       // Кукла колдуна before (Live)
		{"no-lastfm-2026-12-21-v2", "s06"},       // Что такое осень before (Live)
		{"no-lastfm-2026-12-21-v2", "s07"},       // Владивосток 2000 before (Live)
		{"no-lastfm-2026-12-21-v2", "s20"},       // Creep before (Acoustic)
		{"no-lastfm-2026-12-21-v2", "s30"},       // Blinding Lights before (Live), (Remix)
		{"no-lastfm-2026-12-21-v2", "s31"},       // Bohemian Rhapsody before the Wembley take
		{"no-lastfm-2026-12-21-v2", "s38"},       // Страсть к курению before Slowed + Reverb, Speed Up
		{"lastfm-2026-12-21-paced-retry", "s16"}, // the engine put "Sudno - Live at Panorama" first
		{"no-lastfm-2026-12-21-v2", "s44"},       // asked: unplugged
		{"no-lastfm-2026-12-21-v2", "s45"},       // asked: Cedric Gervais remix
		{"no-lastfm-2026-12-21-v2", "s46"},       // asked: Kaskade remix, the studio Believer is second in the rows
		{"no-lastfm-2026-12-21-v2", "s47"},       // asked: live
		{"lastfm-2026-12-21-paced-retry", "s45"}, // "DFM radio — Lana-Del-Rey-…" first in the engine's rows
	}
	for _, c := range cases {
		var q *evalQuery
		for i := range set.Search {
			if set.Search[i].ID == c.id {
				q = &set.Search[i]
			}
		}
		res, _, ok := rows.results(c.run, c.id)
		if !ok || q == nil {
			t.Fatalf("%s %s: no rows", c.run, c.id)
		}
		a := Rank(q.Query, Variants(q.Query), res)
		if got := judgeRank(&set, q, a); got != 1 {
			first := ""
			if len(a.Songs) > 0 {
				first = a.Songs[0].Artist + " — " + a.Songs[0].Title
			}
			t.Errorf("%s %s %q: the expected recording is at %d, first is %q", c.run, c.id, q.Query, got, first)
		}
	}
}
