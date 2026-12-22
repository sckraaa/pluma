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

//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// TestRecordMusicSearch records what plumaMusic.search answers the queries of
// an evaluation set with (pkg/musicquery/testdata), for the tests of the
// ranking: PLUMA_E2E_RECORD_SEARCH is the file of the set,
// PLUMA_E2E_RECORD_SEARCH_OUT where the rows go. It needs the engine and the
// internet, and is run by hand (docs/ops/music.md, "Поиск").
func TestRecordMusicSearch(t *testing.T) {
	in, out := os.Getenv("PLUMA_E2E_RECORD_SEARCH"), os.Getenv("PLUMA_E2E_RECORD_SEARCH_OUT")
	if in == "" || out == "" {
		t.Skip("records the answers of the search by hand: PLUMA_E2E_RECORD_SEARCH, PLUMA_E2E_RECORD_SEARCH_OUT")
	}
	data, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Search []struct {
			ID    string `json:"id"`
			Query string `json:"query"`
		} `json:"search"`
	}
	if err := json.Unmarshal(data, &set); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	u := loginMusic(ctx, t, testPhones(t, 1)[0], "Recorder", 0, true)

	type song struct {
		Artist string `json:"artist"`
		Title  string `json:"title"`
		Album  string `json:"album"`
	}
	type album struct {
		Artist string `json:"artist"`
		Name   string `json:"name"`
	}
	type answer struct {
		ID      string   `json:"id"`
		Query   string   `json:"query"`
		Songs   []song   `json:"songs"`
		Albums  []album  `json:"albums"`
		Artists []string `json:"artists"`
	}
	var answers []answer
	for _, q := range set.Search {
		a := answer{ID: q.ID, Query: q.Query}
		// The first answer may come without the engine, which goes on
		// searching; the last one, some seconds later, has its rows.
		var err error
		for range 4 {
			var r *mtproto.PlumaMusic_Items
			if r, err = searchMusic(ctx, u, q.Query, mtproto.Predicate_plumaMusicFilterAll, "", 30); err == nil {
				a.Songs, a.Albums, a.Artists = nil, nil, nil
				for _, x := range r.GetTracks() {
					a.Songs = append(a.Songs, song{Artist: x.GetPerformer(), Title: x.GetTitle(), Album: x.GetAlbum().GetValue()})
				}
				for _, x := range r.GetAlbums() {
					a.Albums = append(a.Albums, album{Artist: x.GetPerformer(), Name: x.GetTitle()})
				}
				for _, x := range r.GetArtists() {
					a.Artists = append(a.Artists, x.GetName())
				}
			} else if !mtclient.IsRPCError(err, "MUSIC_UNAVAILABLE") {
				break
			}
			sleepCtx(ctx, t, 3*time.Second)
		}
		if err != nil {
			t.Errorf("%s %q: %v", q.ID, q.Query, err)
		}
		answers = append(answers, a)
	}
	b, err := json.MarshalIndent(answers, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}
