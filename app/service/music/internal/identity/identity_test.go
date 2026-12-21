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

package identity

import "testing"

func TestNormalize(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Кино", "kino"},
		{"  Группа   крови!  ", "gruppa krovi"},
		{"Звезда по имени Солнце", "zvezda po imeni solntse"},
		{"Ёлка", "elka"},
		{"Елка", "elka"},
		// ё written as е and a combining diaeresis, as the engine gave
		// "Артём Scoop".
		{"Арте\u0308м Scoop", "artem scoop"},
		{"Артём Scoop", "artem scoop"},
		{"Йорш", "yorsh"},
		{"Beyoncé", "beyonce"},
		{"Mötley Crüe", "motley crue"},
		{"AC/DC", "ac dc"},
		{"Сплин — «Выхода нет»", "splin vykhoda net"},
		{"Що таке", "shcho take"},
		{"Ұлы Дала", "uly dala"},
		{"", ""},
		{"!!!", ""},
	} {
		if got := Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSplitTitle(t *testing.T) {
	for _, c := range []struct {
		in      string
		core    string
		version Version
	}{
		{"Группа крови", "Группа крови", VersionNone},
		{"Стыцамэн (Live)", "Стыцамэн", VersionLive},
		{"Shine On You Crazy Diamond (Live)", "Shine On You Crazy Diamond", VersionLive},
		{"Live Forever", "Live Forever", VersionNone},
		{"Live and Let Die (Remastered 2018)", "Live and Let Die", VersionNone},
		{"Bohemian Rhapsody - Remastered 2011", "Bohemian Rhapsody", VersionNone},
		{"Hey - Hey", "Hey - Hey", VersionNone},
		{"Song - 2011", "Song", VersionNone},
		{"Группа крови (Remix)", "Группа крови", VersionRemix},
		{"Группа крови - Paša Remix", "Группа крови", VersionRemix},
		{"Кукушка (акустическая версия)", "Кукушка", VersionAcoustic},
		{"Кукушка [Концертная запись]", "Кукушка", VersionLive},
		{"Кукушка (караоке)", "Кукушка", VersionKaraoke},
		{"Кукушка (Live Karaoke)", "Кукушка", VersionKaraoke},
		{"Сансара (feat. Диана Арбенина)", "Сансара", VersionNone},
		{"Сансара feat. Диана Арбенина", "Сансара", VersionNone},
		{"I Got Love (Instrumental)", "I Got Love", VersionInstrumental},
		{"(I Can't Get No) Satisfaction", "Satisfaction", VersionNone},
		{"Liverpool Song (Liverpool Mix)", "Liverpool Song", VersionNone},
		{"Unclosed (Live", "Unclosed", VersionLive},
		{"Dopesmoker (2022 Remastered Version)", "Dopesmoker", VersionNone},
	} {
		core, version := SplitTitle(c.in)
		if core != c.core || version != c.version {
			t.Errorf("SplitTitle(%q) = %q, %q; want %q, %q", c.in, core, version, c.core, c.version)
		}
	}
}

// TestTrackIdentity: when two records of the catalog are one track (ADR
// 0077 §4).
func TestTrackIdentity(t *testing.T) {
	type record struct {
		performer, title string
		duration         int32
	}
	for _, c := range []struct {
		name string
		a, b record
		same bool
	}{
		{"one song, two uploads", record{"Кино", "Группа крови", 236}, record{"Кино", "Группа крови", 238}, true},
		{"one song, a remaster", record{"Queen", "Bohemian Rhapsody", 354}, record{"Queen", "Bohemian Rhapsody - Remastered 2011", 355}, true},
		{"lengths too far apart", record{"Кино", "Группа крови", 236}, record{"Кино", "Группа крови", 245}, false},
		{"an unknown length", record{"Кино", "Группа крови", 236}, record{"Кино", "Группа крови", 0}, true},
		{"concert against studio", record{"Иван Дорн", "Стыцамэн", 385}, record{"Иван Дорн", "Стыцамэн (Live)", 385}, false},
		{"remix against original", record{"Кино", "Группа крови", 236}, record{"Кино", "Группа крови (Remix)", 236}, false},
		{"karaoke against original", record{"Кино", "Кукушка", 400}, record{"Кино", "Кукушка (Караоке)", 400}, false},
		{"Cyrillic against Latin", record{"Кино", "Группа крови", 236}, record{"Kino", "Gruppa krovi", 236}, true},
		{"case and punctuation", record{"КИНО", "Группа Крови!", 236}, record{"кино", "группа крови", 237}, true},
		{"ё against е", record{"Артём Scoop", "Группа крови", 177}, record{"Арте\u0308м Scoop", "Группа крови", 177}, true},
		{"a guest in the performer", record{"Miyagi & Эндшпиль feat. Рем Дигга", "I Got Love", 276}, record{"MiyaGi & Эндшпиль", "I Got Love", 276}, true},
		{"a guest in the title", record{"Баста", "Сансара (feat. Диана Арбенина)", 362}, record{"Баста", "Сансара", 362}, true},
		{"another performer", record{"Кино", "Группа крови", 236}, record{"Кино Фильм", "Группа крови", 236}, false},
		{"another song", record{"Кино", "Группа крови", 236}, record{"Кино", "Звезда по имени Солнце", 236}, false},
	} {
		ka := TrackKey(c.a.performer, c.a.title)
		kb := TrackKey(c.b.performer, c.b.title)
		same := ka == kb && SameTrack(c.a.duration, c.b.duration)
		if same != c.same {
			t.Errorf("%s: %q (%d s) and %q (%d s): same %v, want %v", c.name, ka, c.a.duration, kb, c.b.duration, same, c.same)
		}
	}
}

func TestAlbumAndArtistKeys(t *testing.T) {
	if AlbumKey("Кино", "Это не любовь (Remake 2024)") == AlbumKey("Кино", "Это не любовь") {
		t.Error("a remake album is the album it remakes")
	}
	if AlbumKey("Кино", "Группа крови") != AlbumKey("KINO", "Gruppa Krovi") {
		t.Error("one album in two scripts is two albums")
	}
	if ArtistKey("Кино") != ArtistKey("КИНО") || ArtistKey("Кино") == ArtistKey("Кино Фильм") {
		t.Error("artist keys")
	}
	// The search key makes these one, an identity must not.
	if ArtistKey("Eva") == ArtistKey("Ewa") {
		t.Error("two artists of different names are one")
	}
}

func TestValidISRC(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"RUB421401394", "RUB421401394", true},
		{"ru-b42-14-01394", "RUB421401394", true},
		{"USUM72600001", "USUM72600001", true},
		{"RUB42140139", "", false},
		{"1UB421401394", "", false},
		{"RUB42A401394", "", false},
		{"", "", false},
	} {
		got, ok := ValidISRC(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("ValidISRC(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
