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

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// openCatalog stands in for the open catalog: a track of two performers with
// a cover, one with the grey cover, and an artist of each kind.
func openCatalog(t *testing.T) *stand {
	t.Helper()
	s := newStand(t, "exit 1")
	var remote *httptest.Server
	remote = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answers := map[string]string{
			"/search": `{"data":[{"id":7,"title":"Дуэт","duration":201,"artist":{"id":70,"name":"MACAN"}}]}`,
			"/search/artist": `{"data":[{"id":70,"name":"MACAN","nb_fan":9,"picture_xl":"` + remote.URL + `/images/artist/ab/1.jpg"},
				{"id":71,"name":"Macan","nb_fan":1,"picture_xl":"` + remote.URL + `/images/artist//1.jpg"}]}`,
			"/track/7":                `{"id":7,"contributors":[{"name":"MACAN"},{"name":"Полка"}],"album":{"cover_xl":"` + remote.URL + `/images/cover/cd/1.jpg"}}`,
			"/track/8":                `{"id":8,"contributors":[],"album":{"cover_xl":"` + remote.URL + `/images/cover//1.jpg"}}`,
			"/track/9":                `{"error":{"type":"DataException","message":"no data","code":800}}`,
			"/artist/70":              `{"id":70,"name":"MACAN","picture_xl":"` + remote.URL + `/images/artist/ab/1.jpg"}`,
			"/artist/71":              `{"id":71,"name":"Macan","picture_xl":"` + remote.URL + `/images/artist//1.jpg"}`,
			"/images/artist/ab/1.jpg": "a face",
			"/images/cover/cd/1.jpg":  "a cover",
		}
		body, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(remote.Close)
	s.service.catalogs.songs = remote.URL
	return s
}

func TestCatalog(t *testing.T) {
	s := openCatalog(t)
	for path, want := range map[string]string{
		"/tracks?q=a":             `"artist_id":70`,
		"/tracks/7/artists":       `"Полка"`,
		"/artists?q=a":            `"picture":false`,
		"/tracks/7/picture.jpg":   "a cover",
		"/artists/70/picture.jpg": "a face",
	} {
		if status, body, _ := s.get(t, path); status != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%s: %d %q, want %q in it", path, status, body, want)
		}
	}
	// A grey picture is none, and what is not there is gone.
	for path, want := range map[string]int{
		"/tracks/8/picture.jpg":   http.StatusNotFound,
		"/artists/71/picture.jpg": http.StatusNotFound,
		"/tracks/x/picture.jpg":   http.StatusBadRequest,
	} {
		if status, body, _ := s.get(t, path); status != want {
			t.Errorf("%s: %d %q, want %d", path, status, body, want)
		}
	}
	if status, _, _ := s.get(t, "/tracks/9/picture.jpg"); status == http.StatusOK {
		t.Error("a picture of a track that is not there")
	}
}

func TestLines(t *testing.T) {
	got := timedLines("[00:01.50] раз\n[ar:кто-то]\n[01:02.25]два\n[01:04.00]\n")
	if len(got) < 2 || got[0] != (Line{MS: 1500, Text: "раз"}) || got[1] != (Line{MS: 62250, Text: "два"}) {
		t.Errorf("timed %+v", got)
	}
	want := []Line{{MS: -1, Text: "раз"}, {MS: -1, Text: "два"}}
	if got := plainLines("раз\nдва\n"); !reflect.DeepEqual(got, want) {
		t.Errorf("plain %+v", got)
	}
}
