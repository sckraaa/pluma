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
	"sort"
	"strings"
	"testing"
)

func TestSwapLayout(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"rbyj uheggf rhjdb", "кино группа крови"},
		{"кфвшщруфв", "radiohead"},
		{"k.,jdm", "любовь"},
		{"[jxtim", "хочешь"},
		{"`krf", "ёлка"},
		{"Rbyj", "кино"},
		{"ёлка", "`krf"},
	} {
		got, ok := SwapLayout(c.in)
		if !ok || got != c.want {
			t.Errorf("SwapLayout(%q) = %q, %v; want %q", c.in, got, ok, c.want)
		}
	}
	for _, in := range []string{"MACAN Запах духов", "2000", ""} {
		if got, ok := SwapLayout(in); ok {
			t.Errorf("SwapLayout(%q) = %q, want no swap", in, got)
		}
	}
}

func TestWrongLayout(t *testing.T) {
	for _, c := range []struct{ typed, want string }{
		{"rbyj uheggf rhjdb", "кино группа крови"}, // s21 of the evaluation set
		{"ptvabhf", "земфира"},
		{"vjkxfn ljvf", "молчат дома"},
		{"cgkby ds[jlf ytn", "сплин выхода нет"},
		{"rbyj pdtplf gj bvtyb cjkywt", "кино звезда по имени солнце"},
		{"vevbq nhjkkm", "мумий тролль"},
		{"k.,jdm", "любовь"},
		{"kfcrjdsq vfq", "ласковый май"},
		{"ptvabhf [jxtim", "земфира хочешь"},
		{"кфвшщруфв", "radiohead"},
		{"ьуефддшсф", "metallica"},
		{"дфтф вуд кун", "lana del rey"},
		{"иуфедуы", "beatles"},
	} {
		got, ok := WrongLayout(c.typed)
		if !ok || got != c.want {
			t.Errorf("WrongLayout(%q) = %q, %v; want %q", c.typed, got, ok, c.want)
		}
	}
	for _, typed := range []string{
		"Кино Группа крови", "kino gruppa krovi", "zemfira iskala", "ddt chto takoe osen",
		"Radiohead", "Billie Eilish bad guy", "Земфира", "Smells like teen", "MACAN Запах духов",
		"Yesterday", "Hallelujah", "Queen Bohemian Rhapsody", "Мой рок-н-ролл",
	} {
		if got, ok := WrongLayout(typed); ok {
			t.Errorf("WrongLayout(%q) = %q, want the query kept", typed, got)
		}
	}
}

// TestWrongLayoutOnEvalSet measures the detection on the evaluation set:
// no query of the set but s21 (typed with the wrong layout on purpose) is
// retyped, and of the set's artist names and queries typed with the wrong
// layout at least 95 % are recognized and restored exactly.
func TestWrongLayoutOnEvalSet(t *testing.T) {
	set := loadEvalSet(t)
	names := map[string]bool{}
	for k, v := range set.Aliases {
		names[k] = true
		for _, a := range v {
			names[a] = true
		}
	}
	for _, q := range set.Search {
		fixed, ok := WrongLayout(q.Query)
		switch {
		case q.ID == "s21" && (!ok || fixed != "кино группа крови"):
			t.Errorf("s21 %q: WrongLayout = %q, %v", q.Query, fixed, ok)
		case q.ID != "s21" && ok:
			t.Errorf("%s %q: retyped as %q", q.ID, q.Query, fixed)
		}
		if q.ID != "s21" {
			names[q.Query] = true
		}
	}
	var sorted []string
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	total, found := 0, 0
	var missed []string
	for _, n := range sorted {
		lower := strings.ToLower(n)
		if s := ScriptOf(lower); s != ScriptLatin && s != ScriptCyrillic {
			continue
		}
		typed, ok := SwapLayout(lower)
		if !ok {
			continue
		}
		// Only names that can be typed on both layouts: "Flëur" has a
		// letter and "алёна швец." a full stop that the other layout
		// cannot give back.
		if back, _ := SwapLayout(typed); back != lower {
			continue
		}
		total++
		if fixed, ok := WrongLayout(typed); ok && fixed == lower {
			found++
		} else {
			missed = append(missed, n+" ("+typed+")")
		}
	}
	share := float64(found) / float64(total)
	t.Logf("recognized %d of %d names typed with the wrong layout (%.1f %%); missed: %s", found, total, 100*share, strings.Join(missed, ", "))
	if share < 0.95 {
		t.Errorf("recognized %.1f %% of the names typed with the wrong layout, want at least 95 %%", 100*share)
	}
}
