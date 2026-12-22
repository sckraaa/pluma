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
	"strings"
	"testing"
)

func variantsString(vs []Variant) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = v.Kind.String() + ":" + v.Text
	}
	return strings.Join(parts, " | ")
}

func TestVariants(t *testing.T) {
	for _, c := range []struct{ q, want string }{
		{"Кино Группа крови", "typed:Кино Группа крови | translit:kino gruppa krovi"},
		{"  zemfira   iskala ", "typed:zemfira iskala | translit:земфира искала"},
		{"rbyj uheggf rhjdb", "typed:rbyj uheggf rhjdb | layout:кино группа крови | translit:рбый ухеггф рхйдб"},
		{"кфвшщруфв", "typed:кфвшщруфв | layout:radiohead | translit:kfvshshchrufv"},
		{"Молчат Дома Этажи", "typed:Молчат Дома Этажи | translit:molchat doma etazhi"},
		{"MACAN Запах духов", "typed:MACAN Запах духов | translit:macan zapakh dukhov"},
		{"tsoi", "typed:tsoi | translit:цой"},
		{"2000", "typed:2000"},
		{"!!!", ""},
		{"   ", ""},
	} {
		if got := variantsString(Variants(c.q)); got != c.want {
			t.Errorf("Variants(%q) = %q, want %q", c.q, got, c.want)
		}
	}
	if got := len(Variants(strings.Repeat("кино ", 100))[0].Text); got > 4*MaxQueryRunes {
		t.Errorf("a long query gives a variant of %d bytes", got)
	}
}

// TestVariantsEvalSet: the queries of the set get the variant that finds
// them, and none but those of retyped a layout variant.
func TestVariantsEvalSet(t *testing.T) {
	set := loadEvalSet(t)
	want := map[string]struct {
		kind VariantKind
		text string
	}{
		"s14": {VariantTranslit, "кино группа крови"},
		"s15": {VariantTranslit, "земфира искала"},
		"s16": {VariantTranslit, "молчат дома судно"},
		"s17": {VariantTranslit, "ддт что такое осен"},
		"s21": {VariantLayout, "кино группа крови"},
		"s28": {VariantTranslit, "molchat doma etazhi"},
	}
	for _, q := range set.Search {
		vs := Variants(q.Query)
		if len(vs) == 0 || len(vs) > MaxVariants || vs[0].Kind != VariantTyped || vs[0].Text != q.Query {
			t.Errorf("%s %q: variants %s", q.ID, q.Query, variantsString(vs))
			continue
		}
		if w, ok := want[q.ID]; ok {
			if len(vs) < 2 || vs[1].Kind != w.kind || vs[1].Text != w.text {
				t.Errorf("%s %q: variants %s, want %s:%s second", q.ID, q.Query, variantsString(vs), w.kind, w.text)
			}
		}
		for _, v := range vs[1:] {
			if v.Kind == VariantLayout && retyped[q.ID] != v.Text {
				t.Errorf("%s %q: a layout variant %q", q.ID, q.Query, v.Text)
			}
		}
	}
}

func TestDetectIntent(t *testing.T) {
	for _, c := range []struct {
		q    string
		want Intent
	}{
		{"земфира альбом вендетта", IntentAlbum},
		{"Radiohead album OK Computer", IntentAlbum},
		{"Сплин Гранатовый альбом", IntentAlbum},
		{"pink floyd the wall lp", IntentAlbum},
		{"АЛЬБОМЫ кино", IntentAlbum},
		{"the beatles abbey road full album", IntentAlbum},
		{"кино группа крови", IntentAny},
		{"Radiohead OK Computer", IntentAny},
		{"albumen", IntentAny},
	} {
		if got := DetectIntent(c.q); got != c.want {
			t.Errorf("DetectIntent(%q) = %s, want %s", c.q, got, c.want)
		}
	}
}
