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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// The pages as the services gave them on 2026-12-23, cut to what is read.
const (
	spotifyList = "5Rrf7mqN8uus2AaQQQNdc1"
	applePage   = `<html><script type="application/json" id="serialized-server-data">{"data":[{"data":{"sections":[
{"itemKind":"containerDetailHeaderLockup","items":[{"title":"Abbey Road"}]},
{"itemKind":"trackLockup","items":[{"title":"Come Together","artistName":"The Beatles","duration":258947},{"title":"Something","artistName":"The Beatles","duration":182293}]},
{"itemKind":"containerDetailTracklistFooterLockup","items":[{"description":"September 26, 1969\n17 songs, 47 minutes"}]},
{"itemKind":"squareLockup","items":[{"title":"Another album","artistName":"The Beatles"}]}]}}]}</script></html>`
	youtubeHead = `{"contents":{"x":[{"musicResponsiveHeaderRenderer":{"title":{"runs":[{"text":"On the road"}]},"secondSubtitle":{"runs":[{"text":"3 views"},{"text":" • "},{"text":"1,203 tracks"},{"text":" • "},{"text":"12 hours"}]}}},{"musicPlaylistShelfRenderer":{"contents":[%s,{"continuationItemRenderer":{"continuationEndpoint":{"continuationCommand":{"token":"more"}}}}]}},{"continuations":[{"nextContinuationData":{"continuation":"others"}}]}]}}`
	youtubeRow  = `{"musicResponsiveListItemRenderer":{"flexColumns":[{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"%s"}]}}},{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Lady Gaga"},{"text":" & "},{"text":"Bruno Mars"}]}}},{"musicResponsiveListItemFlexColumnRenderer":{"text":{}}}],"fixedColumns":[{"musicResponsiveListItemFixedColumnRenderer":{"text":{"runs":[{"text":"4:13"}]}}}]}}`
)

func testLists(t *testing.T) *lists {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /embed/playlist/"+spotifyList, func(w http.ResponseWriter, _ *http.Request) {
		row := `{"title":"Respect","subtitle":"Aretha\u00a0Franklin","duration":147000,"entityType":"track"}`
		fmt.Fprintf(w, `<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"state":{"data":{"entity":{"name":"500 songs","trackList":[%s{"title":"A talk","entityType":"episode"}]}}}}}}</script>`, strings.Repeat(row+",", 100))
	})
	mux.HandleFunc("GET /playlist/"+spotifyList, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<meta name="music:song_count" content="500"/>`)
	})
	mux.HandleFunc("GET /embed/playlist/0000000000000000000000", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"status":404}}}</script>`)
	})
	mux.HandleFunc("GET /us/album/1441164426", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, applePage) })
	mux.HandleFunc("POST /youtubei/v1/browse", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Browse string `json:"browseId"`
			More   string `json:"continuation"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch {
		case in.Browse == "VLPLMC9KNkIncKtPzgY":
			fmt.Fprintf(w, youtubeHead, fmt.Sprintf(youtubeRow, "Die With A Smile"))
		case in.More == "more":
			fmt.Fprintf(w, `{"onResponseReceivedActions":[%s]}`, fmt.Sprintf(youtubeRow, "The last"))
		default:
			fmt.Fprint(w, `{"contents":{}}`)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	y := newYouTube(config{work: t.TempDir()})
	y.music = srv.URL
	l := newLists(y, func(fn func() error) error { return fn() })
	l.spotify, l.apple = srv.URL, srv.URL
	return l
}

func TestListsOfOtherServices(t *testing.T) {
	l := testLists(t)
	for link, want := range map[string]struct {
		title         string
		total, tracks int
		first, last   ListTrack
	}{
		"https://open.spotify.com/intl-de/playlist/" + spotifyList + "?si=1":       {"500 songs", 500, 100, ListTrack{"Respect", "Aretha Franklin", 147, ""}, ListTrack{"Respect", "Aretha Franklin", 147, ""}},
		"spotify:playlist:" + spotifyList:                                          {"500 songs", 500, 100, ListTrack{"Respect", "Aretha Franklin", 147, ""}, ListTrack{"Respect", "Aretha Franklin", 147, ""}},
		" music.apple.com/us/album/abbey-road-remastered/1441164426?i=1441164430 ": {"Abbey Road", 17, 2, ListTrack{"Come Together", "The Beatles", 258, ""}, ListTrack{"Something", "The Beatles", 182, ""}},
		"https://music.youtube.com/playlist?list=PLMC9KNkIncKtPzgY&si=1":           {"On the road", 1203, 2, ListTrack{"Die With A Smile", "Lady Gaga & Bruno Mars", 253, ""}, ListTrack{"The last", "Lady Gaga & Bruno Mars", 253, ""}},
	} {
		got, err := l.read(t.Context(), link)
		if err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		if got.Title != want.title || got.Total != want.total || len(got.Tracks) != want.tracks ||
			!reflect.DeepEqual(got.Tracks[0], want.first) || !reflect.DeepEqual(got.Tracks[len(got.Tracks)-1], want.last) {
			t.Errorf("%s: %q, %d tracks of %d, %+v", link, got.Title, len(got.Tracks), got.Total, got.Tracks[0])
		}
	}
}

func TestNoListOfOtherServices(t *testing.T) {
	l := testLists(t)
	for _, link := range []string{
		"", "hello", "https://example.org/playlist/" + spotifyList, "https://open.spotify.com.example.org/playlist/" + spotifyList,
		"https://open.spotify.com/track/" + spotifyList, "https://open.spotify.com/playlist/../../admin", "ftp://open.spotify.com/playlist/" + spotifyList,
		"https://open.spotify.com/playlist/0000000000000000000000", // a private one
		"https://music.youtube.com/watch?v=kPa7bsKwL-c", "https://music.youtube.com/playlist?list=PLprivate0000",
	} {
		if got, err := l.read(t.Context(), link); !errors.Is(err, errGone) {
			t.Errorf("%q: %+v, %v", link, got, err)
		}
	}
}
