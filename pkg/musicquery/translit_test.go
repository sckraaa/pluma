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
	"testing"
)

func TestToCyrillic(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		// The translit class of the evaluation set: the measured hit
		// rate was 0.25 without help.
		{"kino gruppa krovi", "кино группа крови"},
		{"zemfira iskala", "земфира искала"},
		{"molchat doma sudno", "молчат дома судно"},
		{"ddt chto takoe osen", "ддт что такое осен"},
		// Цой as people type him.
		{"tsoi", "цой"},
		{"tsoy", "цой"},
		{"coy", "цой"},
		{"viktor tsoi kukushka", "виктор цой кукушка"},
		{"mumiy troll", "мумий тролл"},
		{"yegor letov", "егор летов"},
		{"nochnye snaipery", "ночные снаиперы"},
		{"aria", "ария"},
		{"ariya", "ария"},
		{"arija", "ария"},
		{"pelageya", "пелагея"},
		{"yolka", "ёлка"},
		{"zhanna", "жанна"},
		{"hadn dadn", "хадн дадн"},
		{"shchedrin", "щедрин"},
		{"moye", "мое"},
		{"chernyi", "черный"},
		{"nautilus pompilius", "наутилус помпилиус"},
		{"би 2", "би 2"},
		{"2000", "2000"},
	} {
		if got := ToCyrillic(c.in); got != c.want {
			t.Errorf("ToCyrillic(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestToLatin(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"земфира искала", "zemfira iskala"},
		{"что такое осень", "chto takoe osen"},
		{"молчат дома этажи", "molchat doma etazhi"},
		{"цой", "tsoy"},
		{"щука", "shchuka"},
		{"ёлка", "yolka"},
		{"хадн дадн", "khadn dadn"},
		{"macan запах духов", "macan zapakh dukhov"},
		{"земфіра", "zemfira"},
	} {
		if got := ToLatin(c.in); got != c.want {
			t.Errorf("ToLatin(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestSearchKeyTranslit: the spellings people actually type come to the
// key of the name as the catalog writes it.
func TestSearchKeyTranslit(t *testing.T) {
	for _, c := range []struct{ typed, name string }{
		{"kino gruppa krovi", "Кино — Группа крови"},
		{"zemfira iskala", "Земфира — Искала"},
		{"molchat doma sudno", "Молчат Дома — Судно"},
		{"ddt chto takoe osen", "ДДТ — Что такое осень"},
		{"tsoi kukushka", "Цой — Кукушка"},
		{"tsoy kukushka", "Цой — Кукушка"},
		{"coy kukushka", "Цой — Кукушка"},
		{"viktor tsoi", "Виктор Цой"},
		{"splin vyhoda net", "Сплин — Выхода нет"},
		{"korol i shut kukla kolduna", "Король и Шут — Кукла колдуна"},
		{"nautilus pompilius skovannye odnoy cepyu", "Наутилус Помпилиус — Скованные одной цепью"},
		{"mumiy troll vladivostok 2000", "Мумий Тролль — Владивосток 2000"},
		{"zemfira hochesh", "Земфира — Хочешь?"},
		{"grazhdanskaya oborona vse idet po planu", "Гражданская оборона — Всё идёт по плану"},
		{"nochnye snaipery", "Ночные Снайперы"},
		{"yolka", "Ёлка"},
		{"agata kristi kak na voine", "Агата Кристи — Как на войне"},
		{"kino zvezda po imeni solntse", "Кино — Звезда по имени Солнце"},
		{"aria", "Ария"},
		{"ariya", "Ария"},
		{"haski", "Хаски"},
		{"hadn dadn belorusskaya", "Хадн дадн — Белорусская"},
		{"khadn dadn", "Хадн дадн"},
		{"pelageya", "Пелагея"},
		{"chaif", "Чайф"},
		{"ploho", "Плохо"},
		{"mashina vremeni", "Машина времени"},
		{"smyslovye gallyutsinatsii", "Смысловые Галлюцинации"},
		{"bi-2", "Би-2"},
		{"Kino", "КИНО"},
	} {
		if a, b := SearchKey(c.typed), SearchKey(c.name); a != b {
			t.Errorf("SearchKey(%q) = %q, SearchKey(%q) = %q", c.typed, a, c.name, b)
		}
	}
	// Different names stay different.
	for _, c := range []struct{ a, b string }{
		{"Кино", "Кина"},
		{"Сплин", "Сплин 2"},
		{"Radiohead", "Radio Head"},
	} {
		if SearchKey(c.a) == SearchKey(c.b) {
			t.Errorf("SearchKey(%q) == SearchKey(%q) = %q", c.a, c.b, SearchKey(c.a))
		}
	}
	if got := SearchKey("Кино, Группа крови!"); got != "kino gruppa krovi" {
		t.Errorf("SearchKey = %q", got)
	}
}
