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

package transfer

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

func archive(t *testing.T, files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(text))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func wide(s string) []byte {
	b := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// The tables have the first rows the services give them: TuneMyMusic,
// Exportify, Soundiiz, Google Takeout, the Music app.
func TestReadFile(t *testing.T) {
	for name, tt := range map[string]struct {
		data []byte
		want []List
	}{
		"My Library.csv": {
			[]byte("\ufeffTrack name,Artist name,Album,Playlist name,Type,ISRC,Spotify - id\r\n" +
				"\"Hello, Goodbye\",The Beatles,1,Road,Playlist,GBAYE0601653,x\r\n" +
				"Группа крови,Кино,,Любимые треки,Playlist,,\r\nPanama,Van Halen,1984,,Favorite,,\r\n" +
				",Van Halen,,,Artist,,\r\n1984,Van Halen,1984,,Album,,\r\nJump,Van Halen,1984,Road,Playlist,,\r\n"),
			[]List{
				{Title: "Road", Tracks: []Track{{"Hello, Goodbye", "The Beatles", 0, ""}, {"Jump", "Van Halen", 0, ""}}},
				{Title: "Любимые треки", Favorites: true, Tracks: []Track{{"Группа крови", "Кино", 0, ""}, {"Panama", "Van Halen", 0, ""}}},
			},
		},
		"library.csv": { // of an iPhone: two playlists of one name, a loved song twice
			[]byte("Track name,Artist name,Duration (ms),Type,Playlist name,Playlist id\n" +
				"\"One\",\"A\",1000,Favorite,\"\",songs\n\"Two\",\"A\",2000,Favorite,\"\",songs\n\"Three\",\"B\",3000,Playlist,\"Road\",1\n" +
				"\"One\",\"A\",1000,Playlist,\"Road\",2\n\"Two\",\"A\",2000,Playlist,\"Favorite Songs\",3\n"),
			[]List{
				{Favorites: true, Source: "songs", Tracks: []Track{{"One", "A", 1, ""}, {"Two", "A", 2, ""}}},
				{Title: "Road", Source: "1", Tracks: []Track{{"Three", "B", 3, ""}}},
				{Title: "Road", Source: "2", Tracks: []Track{{"One", "A", 1, ""}}},
			},
		},
		"summer_2026.csv": {
			[]byte("\"Track URI\",\"Track Name\",\"Album Name\",\"Artist Name(s)\",\"Release Date\",\"Duration (ms)\"\n\"spotify:track:1\",\"Like That\",\"WE\",\"Future;Metro Boomin\",\"2024\",\"267706\"\n"),
			[]List{{Title: "summer_2026", Tracks: []Track{{"Like That", "Future;Metro Boomin", 267, ""}}}},
		},
		"soundiiz.csv": {
			[]byte("title;artist;album;isrc\nAlors on danse;Stromae;Cheese;\n"),
			[]List{{Title: "soundiiz", Tracks: []Track{{"Alors on danse", "Stromae", 0, ""}}}},
		},
		"music library songs.csv": {
			[]byte("Video ID,Song Title,Album Title,Artist Name 1,Artist Name 2\nabc,Halo,I Am,Beyoncé,\n"),
			[]List{{Title: "music library songs", Favorites: true, Tracks: []Track{{"Halo", "Beyoncé", 0, ""}}}},
		},
		"Дорога.txt": {
			wide("Название\tАртист\tКомпозитор\tВремя\nКукушка\tКино\tЦой\t401\n"),
			[]List{{Title: "Дорога", Tracks: []Track{{"Кукушка", "Кино", 401, ""}}}},
		},
		"my_spotify_data.zip": {
			archive(t, map[string]string{
				"Spotify Account Data/YourLibrary.json":            `{"tracks":[{"artist":"Van Halen","album":"1984","track":"Panama","uri":"x"}],"albums":[]}`,
				"Spotify Account Data/StreamingHistory_music.json": `[{"trackName":"Secret"}]`,
				"Spotify Account Data/Userdata.json":               `{"tracks":[{"artist":"No","track":"No"}]}`,
			}),
			[]List{{Favorites: true, Tracks: []Track{{"Panama", "Van Halen", 0, ""}}}},
		},
		"Playlist1.json": {
			[]byte(`{"playlists":[{"name":"Road trip","items":[{"track":{"trackName":"One","artistName":"A"},"episode":null},{"track":null,"episode":{"episodeName":"E"}}]},{"name":"Empty","items":[]}]}`),
			[]List{{Title: "Road trip", Tracks: []Track{{"One", "A", 0, ""}}}},
		},
		"party.txt": {
			[]byte("ABBA - Mamma Mia\n\nКино — Перемен\n"),
			[]List{{Title: "party", Tracks: []Track{{"Mamma Mia", "ABBA", 0, ""}, {"Перемен", "Кино", 0, ""}}}},
		},
	} {
		got, err := ReadFile(name, tt.data)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, tt.want)
		}
	}
}

func TestReadFileWithoutList(t *testing.T) {
	for name, data := range map[string][]byte{
		"empty.csv": nil, "photo.jpg": {0xff, 0xd8, 0xff, 0xe0, 0, 16}, "broken.zip": []byte("PK\x03\x04broken"),
		"other.csv": []byte("date,sum\n1,2\n"), "letter.txt": []byte("Hello!\nHow are you?\nSee you - soon\n"),
		"only.csv": []byte("Track name,Artist name\n"), "other.json": []byte(`{"a":1}`),
		"large.csv": bytes.Repeat([]byte("x"), MaxFile+1),
	} {
		if got, err := ReadFile(name, data); !errors.Is(err, ErrFile) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestReadFileRefusesTooManyLists(t *testing.T) {
	var b strings.Builder
	b.WriteString("Track name,Artist name,Playlist name\n")
	for i := range MaxLists + 1 {
		fmt.Fprintf(&b, "Song,Somebody,List %d\n", i)
	}
	if got, err := ReadFile("many.csv", []byte(b.String())); !errors.Is(err, ErrMany) {
		t.Fatalf("%d lists, %v", len(got), err)
	}
}

func TestReadFileCutsALongList(t *testing.T) {
	var b strings.Builder
	b.WriteString("Track name,Artist name\n")
	for i := range MaxTracks + 7 {
		fmt.Fprintf(&b, "Song %d,Somebody\n", i)
	}
	got, err := ReadFile("long.csv", []byte(b.String()))
	if err != nil || len(got) != 1 || len(got[0].Tracks) != MaxTracks || got[0].Listed != MaxTracks+7 {
		t.Fatalf("%d lists, %v", len(got), err)
	}
}
