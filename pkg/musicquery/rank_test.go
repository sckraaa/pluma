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
	"fmt"
	"testing"
)

// songs makes song rows of artist, title and album; the ID is made of all
// three, as unique as the engine's.
func songs(rows ...[3]string) []Song {
	out := make([]Song, len(rows))
	for i, r := range rows {
		out[i] = Song{ID: fmt.Sprintf("%s/%s/%s", r[0], r[1], r[2]), Artist: r[0], Title: r[1], Album: r[2]}
	}
	return out
}

func rankQuery(q string, r Results) Answer {
	return Rank(q, Variants(q), r)
}

func firstSong(a Answer) string {
	if len(a.Songs) == 0 {
		return ""
	}
	return a.Songs[0].Artist + " — " + a.Songs[0].Title
}

func TestRankSongs(t *testing.T) {
	for _, c := range []struct {
		name  string
		query string
		rows  []Song
		want  string
	}{
		{
			name:  "a numbered upload of the artist",
			query: "kino gruppa krovi",
			rows: songs(
				[3]string{"003_Kino", "Gruppa Krovi", "Gruppa Krovi"},
				[3]string{"01 Gruppa Kino", "Gruppa krovi", "Gruppa krovi"},
				[3]string{"Kino", "Gruppa krovi", "Gruppa krovi"},
			),
			want: "Kino — Gruppa krovi",
		},
		{
			name:  "the artist named as part of a longer credit",
			query: "kino gruppa krovi",
			rows: songs(
				[3]string{"Gruppa Kino", "Gruppa Krovi", "Gruppa Krovi"},
				[3]string{"Кино", "Группа крови", "Группа крови"},
			),
			want: "Кино — Группа крови",
		},
		{
			name:  "a hyphenated upload of a radio station",
			query: "Lana Del Rey Summertime Sadness",
			rows: songs(
				[3]string{"DFM radio", "Lana-Del-Rey-Summertime-Sadness", "Lana-Del-Rey-Summertime-Sadness"},
				[3]string{"Lana Del Rey", "Summertime Sadness", "Born To Die"},
			),
			want: "Lana Del Rey — Summertime Sadness",
		},
		{
			name:  "somebody else's row with the artist in its title",
			query: "Queen Bohemian Rhapsody",
			rows: songs(
				[3]string{"Pulutan Music", "Queen Bohemian Rhapsody", "Queen Bohemian Rhapsody"},
				[3]string{"Queen", "Bohemian Rhapsody", "A Night At The Opera"},
			),
			want: "Queen — Bohemian Rhapsody",
		},
		{
			name:  "the live take under the studio one",
			query: "Кино Кукушка",
			rows: songs(
				[3]string{"Кино", "Кукушка (Live)", "12_22"},
				[3]string{"Кино", "Кукушка", "Легенда"},
			),
			want: "Кино — Кукушка",
		},
		{
			name:  "the asked live take over the studio one",
			query: "Кино Кукушка live",
			rows: songs(
				[3]string{"Кино", "Кукушка", "Легенда"},
				[3]string{"Кино", "Кукушка (Live)", "12_22"},
			),
			want: "Кино — Кукушка (Live)",
		},
		{
			name:  "a live album makes a live take",
			query: "molchat doma sudno",
			rows: songs(
				[3]string{"Molchat Doma", "Sudno (Boris Ryzhy)", "Live at Panorama Hotel"},
				[3]string{"Molchat Doma", "Sudno (Boris Ryzhy)", "Etazhi"},
			),
			want: "Molchat Doma — Sudno (Boris Ryzhy)",
		},
		{
			name:  "slowed and sped up uploads",
			query: "Буерак Страсть к курению",
			rows: songs(
				[3]string{"Буерак", "Страсть к курению (Slowed + Reverb)", "Slowed + Reverb / Speed Up"},
				[3]string{"Буерак", "Страсть к курению (Speed Up)", "Slowed + Reverb / Speed Up"},
				[3]string{"Буерак", "Страсть к курению", "Страсть к курению"},
			),
			want: "Буерак — Страсть к курению",
		},
		{
			name:  "a cover act",
			query: "Сплин Выхода нет",
			rows: songs(
				[3]string{"Квадраты Малевича", "Выхода нет: Сплин cover", "Римейкер"},
				[3]string{"Сплин", "Выхода нет", "Гранатовый альбом"},
			),
			want: "Сплин — Выхода нет",
		},
		{
			name:  "a typo of the title that fewer rows use",
			query: "земфира хочешь",
			rows: songs(
				[3]string{"Земфира", "Хочеш", "Хочеш"},
				[3]string{"Земфира", "Хочешь?", "ПРОСТИ МЕНЯ МОЯ ЛЮБОВЬ"},
				[3]string{"Земфира", "Хочешь", "Хочешь"},
			),
			want: "Земфира — Хочешь?",
		},
		{
			name:  "a typo of the artist that fewer rows use",
			query: "Наутилус Помпилус Прогулки по воде",
			rows: songs(
				[3]string{"Наутилус Помпилус", "Прогулки по воде", "Прогулки по воде"},
				[3]string{"Наутилус Помпилиус", "Прогулки по воде", "Эта музыка будет вечной"},
				[3]string{"Nautilus Pompilius", "Скованные одной цепью", "Разлука"},
				[3]string{"Наутилус Помпилиус", "Я хочу быть с тобой", "Князь тишины"},
			),
			want: "Наутилус Помпилиус — Прогулки по воде",
		},
		{
			name:  "a title alone: the artist most rows of the title name",
			query: "Мой рок-н-ролл",
			rows: songs(
				[3]string{"Куртки Кобейна", "Мой рок-н-ролл", "Сверим сердца"},
				[3]string{"Би-2", "Мой рок-н-ролл", "Мяу кисс ми"},
				[3]string{"Шура Би-2", "Мой рок-н-ролл", "Делай своё дело"},
				[3]string{"Louna", "Мой рок-н-ролл", "Сделай громче!"},
			),
			want: "Би-2 — Мой рок-н-ролл",
		},
		{
			name:  "artist and title swapped by an uploader",
			query: "Буерак Страсть к курению",
			rows: songs(
				[3]string{"Страсть к курению", "Буерак", "Буерак"},
				[3]string{"Буерак", "Страсть к курению", "Страсть к курению"},
				[3]string{"Буерак", "Синдром отличника", "Скромные люди"},
			),
			want: "Буерак — Страсть к курению",
		},
		{
			name:  "a wrong layout found by its variant",
			query: "rbyj uheggf rhjdb",
			rows: songs(
				[3]string{"Кино Фильм", "Группа крови", "Группа крови"},
				[3]string{"Кино", "Группа крови", "Группа крови"},
			),
			want: "Кино — Группа крови",
		},
		{
			name:  "the engine's order breaks a tie",
			query: "Hallelujah",
			rows: songs(
				[3]string{"Jeff Buckley", "Hallelujah", "Grace"},
				[3]string{"Leonard Cohen", "Hallelujah", "Various Positions"},
			),
			want: "Jeff Buckley — Hallelujah",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := rankQuery(c.query, Results{Songs: c.rows})
			if got := firstSong(a); got != c.want {
				t.Errorf("%q: first %q, want %q (all: %v)", c.query, got, c.want, a.Songs)
			}
			if len(a.Songs) != len(c.rows) {
				t.Errorf("%q: %d rows out of %d", c.query, len(a.Songs), len(c.rows))
			}
		})
	}
}

func TestRankAlbumsAndArtists(t *testing.T) {
	// An album asked by the word.
	a := rankQuery("земфира альбом вендетта", Results{
		Songs:  songs([3]string{"Земфира", "Вендетта", "Вендетта"}),
		Albums: []Album{{ID: "1", Artist: "Various Artists", Name: "Вендетта (Tribute to Земфира)"}, {ID: "2", Artist: "Земфира", Name: "Вендетта"}},
	})
	if a.Intent != IntentAlbum || a.Top != KindAlbum || a.Albums[0].ID != "2" {
		t.Errorf("album asked by the word: intent %s, top %s, first album %+v", a.Intent, a.Top, a.Albums[0])
	}
	// An album named without the word.
	a = rankQuery("Radiohead OK Computer", Results{
		Songs: songs([3]string{"Radiohead", "Paranoid Android", "OK Computer"}, [3]string{"Radiohead", "Karma Police", "OK Computer"}),
		Albums: []Album{
			{ID: "1", Artist: "Vitamin String Quartet", Name: "Strung Out On OK Computer: VSQ Performs Radiohead"},
			{ID: "2", Artist: "Radiohead", Name: "OK Computer OKNOTOK 1997 2017"},
			{ID: "3", Artist: "Radiohead", Name: "OK Computer"},
		},
	})
	if a.Top != KindAlbum || a.Albums[0].ID != "3" || !a.Confident {
		t.Errorf("album named: top %s, confident %v, albums %+v", a.Top, a.Confident, a.Albums)
	}
	// A title track: the query names the song as well, and the song wins.
	a = rankQuery("Кино Группа крови", Results{
		Songs:  songs([3]string{"Кино", "Группа крови", "Последний герой"}),
		Albums: []Album{{ID: "1", Artist: "Кино", Name: "Группа крови"}},
	})
	if a.Top != KindSong {
		t.Errorf("title track: top %s, want song", a.Top)
	}
	// An album whose intro is named after it.
	a = rankQuery("MACAN I AM 2", Results{
		Songs:  songs([3]string{"Macan", "I AM 2 (Intro)", "I AM 2"}),
		Albums: []Album{{ID: "1", Artist: "Macan", Name: "I AM"}, {ID: "2", Artist: "Macan", Name: "I AM 2"}},
	})
	if a.Top != KindAlbum || a.Albums[0].ID != "2" {
		t.Errorf("album with its intro: top %s, albums %+v", a.Top, a.Albums)
	}
	// An artist.
	a = rankQuery("земфира", Results{
		Songs:   songs([3]string{"Земфира", "Искала", "Земфира"}),
		Artists: []Artist{{ID: "1", Name: "Земфира Tribute"}, {ID: "2", Name: "Сплин"}, {ID: "3", Name: "Земфира"}},
	})
	if a.Top != KindArtist || a.Artists[0].ID != "3" || !a.Confident {
		t.Errorf("artist: top %s, confident %v, artists %+v", a.Top, a.Confident, a.Artists)
	}
	// A song named like an obscure artist.
	a = rankQuery("Yesterday", Results{
		Songs:   songs([3]string{"The Beatles", "Yesterday", "Help!"}),
		Artists: []Artist{{ID: "1", Name: "The Beatles"}, {ID: "2", Name: "Yesterday"}},
	})
	if a.Top != KindSong {
		t.Errorf("Yesterday: top %s, want song", a.Top)
	}
	// An album called as a band.
	moon := "The Dark Side of the Moon"
	a = rankQuery("the dark side of the moon", Results{
		Songs:   songs([3]string{moon, "Misty Mountains", "Metamorphosis"}),
		Albums:  []Album{{ID: "1", Artist: moon, Name: "Metamorphosis"}, {ID: "2", Artist: "Martin Miller", Name: moon}, {ID: "3", Artist: "Pink Floyd", Name: moon}},
		Artists: []Artist{{ID: "1", Name: moon}, {ID: "2", Name: "Pink Floyd"}},
	})
	if a.Top != KindAlbum || a.Albums[0].ID != "3" {
		t.Errorf("an album called as a band: top %s, albums %+v", a.Top, a.Albums)
	}
	// Nothing found.
	a = rankQuery("zemfira iskala", Results{})
	if a.Confident || len(a.Songs)+len(a.Albums)+len(a.Artists) != 0 {
		t.Errorf("empty: %+v", a)
	}
}

// TestRankTopKindEvalSet: on the recorded rows, the top kind is the
// primary type of every query of the set that has rows of that type.
func TestRankTopKindEvalSet(t *testing.T) {
	set := loadEvalSet(t)
	var rows engineRows
	loadJSON(t, "testdata/engine-rows.json", &rows)
	for _, run := range evalRuns {
		queries := queriesOf(&set, run)
		for i := range queries {
			q := &queries[i]
			res, _, _ := rows.results(run, q.ID)
			before := judgeRank(&set, q, engineOrder(res))
			if before == 0 {
				continue // the rows do not have the expected answer
			}
			if a := rankQuery(q.Query, res); a.Top.String() != q.Primary {
				t.Errorf("%s %s %q: top %s, want %s", run, q.ID, q.Query, a.Top, q.Primary)
			}
		}
	}
}

func TestEditDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"radiohead", "raidohead", 1},
		{"pompilius", "pompilus", 1},
		{"kino", "kino", 0},
		{"kino", "kina", 1},
		{"abcdef", "ghijkl", 3},
	} {
		if got := editDistance([]rune(c.a), []rune(c.b), 2); got != c.want {
			t.Errorf("editDistance(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
