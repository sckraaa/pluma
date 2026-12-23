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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

const libraryToken = "token-of-the-person"

// testLibraries serve the APIs of both services from mux, which sees only
// the calls with the person's token.
func testLibraries(t *testing.T, mux *http.ServeMux) (*libraries, *[]string) {
	t.Helper()
	var given []string
	all := http.NewServeMux()
	exchange := func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("client_secret") != "secret" || r.FormValue("client_id") != "id" || r.FormValue("grant_type") != "authorization_code" || r.FormValue("redirect_uri") != "https://o.example/cb" || r.FormValue("code") != "good" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		fmt.Fprintf(w, `{"access_token":%q,"expires_in":3599}`, libraryToken)
	}
	all.HandleFunc("POST /token", exchange)
	all.HandleFunc("POST /api/token", exchange)
	all.HandleFunc("POST /revoke", func(_ http.ResponseWriter, r *http.Request) { given = append(given, r.FormValue("token")) })
	all.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+libraryToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
	srv := httptest.NewServer(all)
	t.Cleanup(srv.Close)
	l := newLibraries(application{"id", "secret"}, application{"id", "secret"})
	l.googleAccounts, l.googleAPI, l.spotifyAccounts, l.spotifyAPI = srv.URL, srv.URL, srv.URL, srv.URL
	return l, &given
}

type object = map[string]any

func give(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

func refuse(w http.ResponseWriter, status int, reason string) {
	w.WriteHeader(status)
	give(w, object{"error": object{"code": status, "errors": []object{{"reason": reason}}}})
}

func video(id, title, channel, description string) object {
	return object{"id": "item-" + id, "snippet": object{"title": title, "videoOwnerChannelTitle": channel, "description": description}, "contentDetails": object{"videoId": id}}
}

// youtubeAPI gives lists by their ids, each a row of pages, and tells of any
// video that it lasts 3:05 and is music unless its id begins with "talk".
func youtubeAPI(lists map[string][][]object, playlists []object) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /playlistItems", func(w http.ResponseWriter, r *http.Request) {
		pages, ok := lists[r.FormValue("playlistId")]
		if !ok || r.FormValue("maxResults") != "50" {
			refuse(w, http.StatusNotFound, "playlistNotFound")
			return
		}
		if len(pages) == 0 {
			refuse(w, http.StatusForbidden, "playlistItemsNotAccessible")
			return
		}
		n, _ := strconv.Atoi(r.FormValue("pageToken"))
		total := 0
		for _, p := range pages {
			total += len(p)
		}
		out := object{"items": pages[n], "pageInfo": object{"totalResults": total}}
		if n+1 < len(pages) {
			out["nextPageToken"] = strconv.Itoa(n + 1)
		}
		give(w, out)
	})
	mux.HandleFunc("GET /playlists", func(w http.ResponseWriter, r *http.Request) {
		if playlists == nil {
			refuse(w, http.StatusUnauthorized, "youtubeSignupRequired")
			return
		}
		give(w, object{"items": playlists})
	})
	mux.HandleFunc("GET /videos", func(w http.ResponseWriter, r *http.Request) {
		var items []object
		for _, id := range strings.Split(r.FormValue("id"), ",") {
			category := "10"
			if strings.HasPrefix(id, "talk") {
				category = "22"
			}
			items = append(items, object{"id": id, "snippet": object{"categoryId": category}, "contentDetails": object{"duration": "PT3M5S"}})
		}
		give(w, object{"items": items})
	})
	return mux
}

func TestLibraryOfYouTube(t *testing.T) {
	l, given := testLibraries(t, youtubeAPI(map[string][][]object{
		"LM": {
			{video("a", "Die With A Smile", "Lady Gaga - Topic", "Provided to YouTube by Universal\n\nDie With A Smile · Lady Gaga · Bruno Mars\n\nDie With A Smile"), video("talk1", "Queen - Innuendo", "Queen Official", "")},
			{video("b", "Deleted video", "", ""), video("c", "Alive", "Sia - Topic", "")},
		},
		"PL1": {{video("d", "One", "Band", "")}},
	}, []object{{"id": "PL1", "snippet": object{"title": "Road"}}, {"id": "PLgone", "snippet": object{"title": "Gone"}}}))
	got, err := l.ofYouTube(context.Background(), "good", "https://o.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	want := &Library{Error: "partial", Lists: []*List{
		{Source: "youtube:LM", Favorites: true, Total: 3, Tracks: []ListTrack{{"Die With A Smile", "Lady Gaga, Bruno Mars", 185, "a"}, {"Queen - Innuendo", "Queen Official", 185, "talk1"}, {"Alive", "Sia", 185, "c"}}},
		{Title: "Road", Source: "youtube:PL1", Total: 1, Tracks: []ListTrack{{"One", "Band", 185, "d"}}},
	}}
	if !reflect.DeepEqual(got, want) {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		t.Errorf("the library\n got %s\nwant %s", a, b)
	}
	if !reflect.DeepEqual(*given, []string{libraryToken}) {
		t.Errorf("the tokens given back: %v", *given)
	}
}

// Without the list of the likes in YouTube Music, all likes are read, of
// those only the music; an account without a channel has no playlists.
func TestLibraryOfYouTubeAllLikes(t *testing.T) {
	l, _ := testLibraries(t, youtubeAPI(map[string][][]object{
		"LL": {{video("a", "One", "Band - Topic", ""), video("talk", "A talk", "Somebody", "")}},
	}, nil))
	got, err := l.ofYouTube(context.Background(), "good", "https://o.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	if got.Error != "" || len(got.Lists) != 1 || got.Lists[0].Total != 1 || !reflect.DeepEqual(got.Lists[0].Tracks, []ListTrack{{"One", "Band", 185, "a"}}) {
		b, _ := json.Marshal(got)
		t.Errorf("the library: %s", b)
	}
}

func TestLibraryRefusals(t *testing.T) {
	for reason, want := range map[string]struct {
		status int
		err    error
	}{
		"quotaExceeded":           {http.StatusForbidden, errQuota},
		"rateLimitExceeded":       {http.StatusForbidden, errQuota}, // however often it is asked
		"insufficientPermissions": {http.StatusForbidden, errClosed},
	} {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { refuse(w, want.status, reason) })
		l, given := testLibraries(t, mux)
		if _, err := l.ofYouTube(context.Background(), "good", "https://o.example/cb"); !errors.Is(err, want.err) {
			t.Errorf("%s: %v", reason, err)
		}
		if len(*given) != 1 {
			t.Errorf("%s: the token was not given back", reason)
		}
	}
	l, _ := testLibraries(t, http.NewServeMux())
	if _, err := l.ofYouTube(context.Background(), "bad", "https://o.example/cb"); err == nil || strings.Contains(err.Error(), "bad") {
		t.Errorf("a code that is no good: %v", err)
	}
}

// LM is not described: one that is empty or refused is as one not there. The
// account has no channel, and so no playlists.
func TestLibraryOfYouTubeWithoutLM(t *testing.T) {
	for _, refused := range []bool{false, true} {
		lists := map[string][][]object{"LM": {{}}, "LL": {{video("a", "One", "Band - Topic", "")}}}
		if refused {
			lists["LM"] = nil
		}
		l, _ := testLibraries(t, youtubeAPI(lists, nil))
		got, err := l.ofYouTube(context.Background(), "good", "https://o.example/cb")
		if err != nil || got.Error != "" || len(got.Lists) != 1 || got.Lists[0].Source != "youtube:LL" {
			t.Errorf("refused %v: %+v, %v", refused, got, err)
		}
	}
}

// A list that goes round gives each of its rows once, and one asked for too
// fast goes on after a pause.
func TestLibraryRowsOnce(t *testing.T) {
	row := video("a", "One", "Band", "")
	api := youtubeAPI(map[string][][]object{"LM": {{row, video("b", "Two", "Band", "")}, {row, video("c", "Three", "Band", "")}, {row}, {video("d", "Never", "Band", "")}}}, nil)
	mux := http.NewServeMux()
	asked := 0
	mux.HandleFunc("GET /playlistItems", func(w http.ResponseWriter, r *http.Request) {
		if asked++; asked == 2 {
			refuse(w, http.StatusForbidden, "rateLimitExceeded")
			return
		}
		api.ServeHTTP(w, r)
	})
	mux.Handle("/", api)
	l, _ := testLibraries(t, mux)
	got, err := l.ofYouTube(context.Background(), "good", "https://o.example/cb")
	if err != nil || got.Error != "" || len(got.Lists) != 1 || len(got.Lists[0].Tracks) != 3 {
		b, _ := json.Marshal(got)
		t.Errorf("%s, %v", b, err)
	}
}

// What was read in the time there is is not lost, nor are the playlists that
// fit when there are more.
func TestLibraryOfMany(t *testing.T) {
	var playlists []object
	lists := map[string][][]object{"LM": {{video("a", "One", "Band", "")}}}
	for i := range maxLibraryLists {
		id := fmt.Sprintf("PL%d", i)
		playlists = append(playlists, object{"id": id, "snippet": object{"title": id}})
		lists[id] = [][]object{{video(id, "One", "Band", "")}}
	}
	l, _ := testLibraries(t, youtubeAPI(lists, playlists))
	got, err := l.ofYouTube(context.Background(), "good", "https://o.example/cb")
	if err != nil || got.Error != "partial" || len(got.Lists) != maxLibraryLists {
		t.Fatalf("%v", err)
	}
	api := youtubeAPI(lists, playlists)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /playlists", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	mux.Handle("/", api)
	l, given := testLibraries(t, mux)
	l.time = 300 * time.Millisecond
	got, err = l.ofYouTube(context.Background(), "good", "https://o.example/cb")
	if err != nil || got.Error != "partial" || len(got.Lists) != 1 || len(*given) != 1 {
		t.Errorf("out of time: %+v, %v", got, err)
	}
}

// What was read before the quota ended is not lost.
func TestLibraryCutShort(t *testing.T) {
	api := youtubeAPI(map[string][][]object{"LM": {{video("a", "One", "Band", "")}}}, nil)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /playlists", func(w http.ResponseWriter, _ *http.Request) {
		refuse(w, http.StatusForbidden, "quotaExceeded")
	})
	mux.Handle("/", api)
	l, _ := testLibraries(t, mux)
	got, err := l.ofYouTube(context.Background(), "good", "https://o.example/cb")
	if err != nil || got.Error != "limited" || len(got.Lists) != 1 {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestLibraryOfSpotify(t *testing.T) {
	song := func(name string, artists ...string) object {
		var list []object
		for _, a := range artists {
			list = append(list, object{"name": a})
		}
		return object{"name": name, "type": "track", "duration_ms": 200500, "artists": list}
	}
	mux := http.NewServeMux()
	pages := func(rows []object) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			offset, _ := strconv.Atoi(r.FormValue("offset"))
			end := min(offset+50, len(rows))
			out := object{"total": len(rows), "items": rows[offset:end], "next": nil}
			if end < len(rows) {
				out["next"] = "https://elsewhere.example/never-followed"
			}
			give(w, out)
		}
	}
	var liked []object
	for i := range 120 {
		liked = append(liked, object{"track": song(fmt.Sprintf("Song %d", i), "A", "B")})
	}
	mux.HandleFunc("GET /me/tracks", pages(liked))
	mux.HandleFunc("GET /me/playlists", pages([]object{{"id": "p1", "name": "Mine"}, {"id": "p1", "name": "Mine"}, {"id": "made", "name": "Made by the service"}}))
	mux.HandleFunc("GET /playlists/p1/items", pages([]object{{"item": song("One", "Band")}, {"item": nil}, {"item": object{"name": "A talk", "type": "episode"}}}))
	l, _ := testLibraries(t, mux)
	got, err := l.ofSpotify(context.Background(), "good", "https://o.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lists) != 2 || got.Error != "partial" {
		t.Fatalf("%d lists, %q", len(got.Lists), got.Error)
	}
	if f := got.Lists[0]; !f.Favorites || f.Source != "spotify:liked" || f.Total != 120 || len(f.Tracks) != 120 || f.Tracks[119] != (ListTrack{"Song 119", "A, B", 200, ""}) {
		t.Errorf("the liked tracks: %d of %d", len(f.Tracks), f.Total)
	}
	if p := got.Lists[1]; p.Source != "spotify:playlist:p1" || p.Title != "Mine" || p.Total != 1 || !reflect.DeepEqual(p.Tracks, []ListTrack{{"One", "Band", 200, ""}}) {
		t.Errorf("the playlist: %+v", p)
	}
}

func TestISOSeconds(t *testing.T) {
	for s, want := range map[string]int{"PT3M5S": 185, "PT1H2S": 3602, "PT45S": 45, "P1DT1H": 0, "": 0, "PTxS": 0} {
		if got := isoSeconds(s); got != want {
			t.Errorf("%q: %d", s, got)
		}
	}
}
