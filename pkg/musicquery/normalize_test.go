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
	"unicode/utf8"
)

func TestClean(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"  Кино,  Группа крови! ", "кино группа крови"},
		{"Guns N' Roses", "guns n roses"},
		{"Guns N’ Roses", "guns n roses"},
		{"chto takoe osen'", "chto takoe osen"},
		{"Ёлка", "ёлка"},
		{"Мумий Тролль", "мумий тролль"},
		{"Би-2", "би 2"},
		{"AC/DC", "ac dc"},
		{"ssshhhiiittt! Танцы", "ssshhhiiittt танцы"},
		{"ＫＩＮＯ", "kino"}, // full-width letters
		{"003_Kino", "003 kino"},
		{"!!! ...", ""},
		{"", ""},
	} {
		if got := Clean(c.in); got != c.want {
			t.Errorf("Clean(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Ёлка", "елка"},
		{"Мумий Тролль", "мумии тролль"},
		{"Naïve", "naive"},
		{"Flëur", "fleur"},
		{"ВСЁ ИДЁТ ПО ПЛАНУ", "все идет по плану"},
		{"Хочешь?", "хочешь"},
	} {
		if got := Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Tokens("Кино — Группа крови"); strings.Join(got, "|") != "кино|группа|крови" {
		t.Errorf("Tokens = %q", got)
	}
}

func TestTruncate(t *testing.T) {
	long := strings.Repeat("я", MaxQueryRunes+50)
	if got := utf8.RuneCountInString(Clean(long)); got != MaxQueryRunes {
		t.Errorf("Clean of %d runes keeps %d, want %d", MaxQueryRunes+50, got, MaxQueryRunes)
	}
	if got := Clean("кино"); got != "кино" {
		t.Errorf("Clean(кино) = %q", got)
	}
}

func TestScriptOf(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Script
	}{
		{"kino gruppa krovi", ScriptLatin},
		{"Кино Группа крови", ScriptCyrillic},
		{"MACAN Запах духов", ScriptMixed},
		{"КняZz", ScriptMixed},
		{"2000", ScriptNone},
		{"k.,jdm", ScriptLatin},
		{"東京事変", ScriptMixed},
	} {
		if got := ScriptOf(c.in); got != c.want {
			t.Errorf("ScriptOf(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
