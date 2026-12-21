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
	"slices"
	"testing"
)

func TestKeyWords(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"Кино, Группа крови!", []string{"kino", "gruppa", "krovi"}},
		{"kino gruppa krovi", []string{"kino", "gruppa", "krovi"}},
		{"земфира альбом вендетта", []string{"zemfira", "vendetta"}},
		{"album", []string{"album"}},
		{"Da Da Da", []string{"da"}},
		{"!?", nil},
	} {
		if got := KeyWords(c.in); !slices.Equal(got, c.want) {
			t.Errorf("KeyWords(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	key := SearchKey("Кино Группа крови")
	for q, want := range map[string]bool{"гру кин": true, "kino": true, "руппа": false, "кино кукушка": false, "": false} {
		if got := Named(key, KeyWords(q)); got != want {
			t.Errorf("%q names %q: %v", q, key, got)
		}
	}
}

// Rank tells the rows that have every word of the query from those that came
// along with them.
func TestRankNamed(t *testing.T) {
	r := Results{
		Songs: []Song{
			{ID: "1", Artist: "Кино", Title: "Кукушка"},
			{ID: "2", Artist: "Кино", Title: "Группа крови"},
			{ID: "3", Artist: "Кино", Title: "Прохожий", Album: "Группа крови"},
			{ID: "4", Artist: "Кино", Title: "Група крови (Live)"},
		},
		Artists: []Artist{{ID: "5", Name: "Кино"}},
	}
	named := func(q string) []string {
		ans := Rank(q, Variants(q), r)
		var out []string
		for i, s := range ans.Songs {
			if ans.Named.Songs[i] {
				out = append(out, s.ID)
			}
		}
		for i, a := range ans.Artists {
			if ans.Named.Artists[i] {
				out = append(out, a.ID)
			}
		}
		slices.Sort(out)
		return out
	}
	for q, want := range map[string][]string{
		"кино группа крови": {"2", "4"},
		"kino gruppa krovi": {"2", "4"},
		"кино":              {"1", "2", "3", "4", "5"},
		"кин":               {"5"},
		"кук":               {"1"},
	} {
		if got := named(q); !slices.Equal(got, want) {
			t.Errorf("%q names %v, want %v", q, got, want)
		}
	}
}
