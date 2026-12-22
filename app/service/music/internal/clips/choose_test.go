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

package clips

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestChoose: the rows are the answers of YouTube Music of 2026-12-22.
func TestChoose(t *testing.T) {
	video := func(id, title string, seconds int32, official bool, artists ...string) Video {
		return Video{ID: id, Title: title, Artists: artists, Seconds: seconds, Official: official}
	}
	for _, tc := range []struct {
		name   string
		song   Song
		videos []Video
		want   string
	}{
		{"by the artist", Song{"Blinding Lights", "The Weeknd", 200}, []Video{
			video("cover", "The Weeknd - Blinding Lights (IMY2 Cover)", 201, true, "IMY2"),
			video("user", "The Weeknd - Blinding Lights", 200, false, "Music Beat"),
			video("right", "Blinding Lights (Official Video)", 263, true, "The Weeknd"),
		}, "right"},
		{"in other letters", Song{"Что такое осень", "ДДТ", 299}, []Video{
			video("another", "ДДТ — Родина", 299, true, "DDT"),
			video("right", "Chto Takoe Osen'", 283, true, "DDT"),
		}, "right"},
		{"the group in Latin", Song{"Звезда по имени Солнце", "Кино", 225}, []Video{video("right", "Звезда по имени Солнце", 178, true, "Kino")}, "right"},
		{"one of the performers", Song{"I Got Love (feat. Рем Дигга)", "Miyagi & Эндшпиль", 276}, []Video{
			video("right", "I Got Love (feat. Rem Digga)", 275, true, "Miyagi & Andy Panda"),
		}, "right"},
		{"another song of the artist", Song{"Life", "Zivert", 188}, []Video{video("no", "ЯТЛ", 224, true, "Zivert")}, ""},
		{"users alone", Song{"Сансара", "Баста", 362}, []Video{video("no", "Баста - сансара (официальный клип )", 367, false, "Клип Тв")}, ""},
		{"a concert", Song{"Bohemian Rhapsody", "Queen", 354}, []Video{
			video("live", "Bohemian Rhapsody (Live)", 350, true, "Queen"),
			video("right", "Bohemian Rhapsody", 360, true, "Queen"),
		}, "right"},
		{"of a concert", Song{"Bohemian Rhapsody (Live)", "Queen", 165}, []Video{
			video("studio", "Bohemian Rhapsody", 360, true, "Queen"),
			video("right", "Bohemian Rhapsody (Live)", 165, true, "Queen"),
		}, "right"},
		{"a teaser", Song{"Song", "Artist", 240}, []Video{video("no", "Song", 30, true, "Artist")}, ""},
		{"the artist in the title", Song{"Song", "Artist", 240}, []Video{video("right", "Artist - Song (Official Music Video)", 240, true, "Artist")}, "right"},
		{"another artist in the title", Song{"Song", "Artist", 240}, []Video{video("no", "Other - Song", 240, true, "Artist")}, ""},
		{"nothing", Song{"Song", "Artist", 240}, nil, ""},
		{"no names", Song{"", "", 240}, []Video{video("no", "", 240, true, "")}, ""},
	} {
		got := ""
		if v := Choose(tc.song, tc.videos); v != nil {
			got = v.ID
		}
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	two := []Video{video("first", "Song", 200, true, "Artist"), video("second", "Song", 210, true, "Artist")}
	if v := Choose(Song{"Song", "Artist", 200}, two, "first"); v == nil || v.ID != "second" {
		t.Errorf("a refused video is chosen: %+v", v)
	}
	if q := Query(Song{"I Got Love (feat. X)", "Miyagi", 1}); q != "Miyagi I Got Love" {
		t.Errorf("the query %q", q)
	}
	// A credit of dozens of names: the service takes 1000 bytes.
	q := Query(Song{strings.Repeat("Ж", 512), strings.Repeat("Имя Артиста, ", 40), 1})
	if len(q) > 1000 || !utf8.ValidString(q) || !strings.HasPrefix(q, "Имя Артиста, Имя") || strings.Contains(q, ", Ж") {
		t.Errorf("the query of a long credit is %d bytes: %q", len(q), q)
	}
}
