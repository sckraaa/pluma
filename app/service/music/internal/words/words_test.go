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

package words

import (
	"slices"
	"testing"
)

func lines(text ...string) []Line {
	var out []Line
	for i, t := range text {
		out = append(out, Line{MS: int32(1000 * (i + 1)), Text: t})
	}
	return out
}

func texts(l []Line) []string {
	var out []string
	for _, x := range l {
		out = append(out, x.Text)
	}
	return out
}

// TestRestore has the ways a source hides words: left out in the middle of a
// line and at its end, starred, a line missing whole.
func TestRestore(t *testing.T) {
	timed := lines(
		"Одна копает яму, не жалея лопат",
		"Сколько тебе нужно ещё? Это не игра",
		"Интересно, какая она",
		"Это п****ц, а не погода",
		"Последняя строка про утро",
	)
	timed[4].MS = 8000
	full := []Line{
		{-1, "Одна копает яму не жалея лопат."},
		{-1, "Сколько тебе нужно еще выпить дряни? Это не игра,"},
		{-1, "Интересно, какая она, эта злая трезвость?"},
		{-1, "Это пипец а не погода"},
		{-1, "Целая пропавшая строчка"},
		{-1, "Последняя строка про утро"},
	}
	got, ok := Restore(timed, full, 0)
	if !ok {
		t.Fatal("not of one song")
	}
	want := []string{
		"Одна копает яму, не жалея лопат",
		"Сколько тебе нужно ещё? выпить дряни? Это не игра",
		"Интересно, какая она эта злая трезвость?",
		"Это пипец а не погода",
		"Целая пропавшая строчка",
		"Последняя строка про утро",
	}
	if !slices.Equal(texts(got), want) {
		t.Errorf("%q\nwant %q", texts(got), want)
	}
	if got[4].MS <= 4000 || got[4].MS >= 8000 || got[5].MS != 8000 || !Synced(got) || Censored(got) {
		t.Errorf("times %+v", got)
	}
	if !Censored(timed) {
		t.Error("stars are not seen")
	}
}

// TestRestoreKeeps: what the source itself has is not replaced by another
// spelling, and another song changes nothing.
func TestRestoreKeeps(t *testing.T) {
	timed := lines("На завтрак Nesquik и сигара", "Мне не нужен (не нужен) белый флаг")
	got, ok := Restore(timed, []Line{{-1, "На завтрак Несквик и сигара"}, {-1, "Мне не нужен белый флаг"}}, 0)
	if !ok || !slices.Equal(texts(got), texts(timed)) {
		t.Errorf("%q, %v", texts(got), ok)
	}
	if got, ok := Restore(timed, []Line{{-1, "Совсем другая песня о любви"}}, 0); ok || !slices.Equal(got, timed) {
		t.Errorf("another song: %q, %v", texts(got), ok)
	}
	if got, ok := Restore(nil, timed, 0); ok || len(got) != 0 {
		t.Errorf("nothing to restore: %v, %v", got, ok)
	}
}

// TestRestoreLines: several lines a label cut out, the beat left in their
// place, come back into the silence; the verse of another version of the
// song, for which there is none, does not.
func TestRestoreLines(t *testing.T) {
	verse := func(from int32) []Line {
		return []Line{
			{from, "первая строка куплета поётся ровно"}, {from + 2000, "вторая строка куплета идёт следом"},
			{from + 12000, "пятая строка куплета снова слышна"}, {from + 14000, "шестая строка закрывает этот куплет"},
			{from + 16000, "припев начинается сразу после него"},
		}
	}
	full := []Line{
		{-1, "первая строка куплета поётся ровно"}, {-1, "вторая строка куплета идёт следом"},
		{-1, "вырезанные слова номер один тут"}, {-1, "вырезанные слова номер два здесь"}, {-1, "и ещё немного запретного потом"},
		{-1, "пятая строка куплета снова слышна"}, {-1, "шестая строка закрывает этот куплет"},
		{-1, "припев начинается сразу после него"},
	}
	for name, pause := range map[string]bool{"a silence": false, "a pause that is marked": true} {
		timed := verse(10000)
		if pause {
			timed = slices.Insert(timed, 2, Line{MS: 13500})
		}
		got, ok := Restore(timed, full, 60000)
		if !ok || !slices.Equal(texts(got), texts(full)) {
			t.Fatalf("%s: %q", name, texts(got))
		}
		if !slices.IsSortedFunc(got, func(a, b Line) int { return int(a.MS - b.MS) }) || got[2].MS < 13500 || got[4].MS > 21000 {
			t.Errorf("%s: times %+v", name, got)
		}
	}

	// The same lines in a song whose words follow one another.
	timed := verse(10000)
	for i := 2; i < len(timed); i++ {
		timed[i].MS = 10000 + 2000*int32(i)
	}
	got, _ := Restore(timed, full, 60000)
	if !slices.Equal(texts(got), texts(timed)) {
		t.Errorf("no silence: %q", texts(got))
	}
}

func TestCoverage(t *testing.T) {
	song := lines("Белый снег, серый лёд", "На растрескавшейся земле", "Одеялом лоскутным на ней")
	for q, want := range map[string]bool{
		"белый снег серый лед на растрескавшейся земле": true,
		"снег серый лед на растрескавшейся":             true,
		"серый кот на крыше сидит":                      false,
		"": false,
	} {
		if got := Coverage(q, song); (got >= 0.7) != want {
			t.Errorf("%q: %.2f", q, got)
		}
	}
}
