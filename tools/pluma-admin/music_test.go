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
	"bytes"
	"strings"
	"testing"

	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

func TestRenderLibraryStats(t *testing.T) {
	st := &musiclibrary.LibraryStats{
		Users: []musiclibrary.UserFigures{
			{UserID: 101, Figures: musiclibrary.Figures{Tracks: 1000, Seconds: 250000, Plays: 40, PlayedTracks: 25, SavedPlays: 30}},
			{UserID: 102, Figures: musiclibrary.Figures{Tracks: 3, Seconds: 600}},
		},
		All:          musiclibrary.Figures{Tracks: 1001, Seconds: 250200, Plays: 40, PlayedTracks: 25, SavedPlays: 30},
		UnreadAlbums: 2,
	}
	var out bytes.Buffer
	if err := renderLibraryStats(&out, st, map[int64]string{101: "Alice A"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	for i, want := range []string{
		"USER NAME TRACKS HOURS YOUTUBE 128 AAC 256 LOSSLESS ~900 PLAYS 30D TRACKS PLAYED 30D PLAYS OF SAVED",
		"101 Alice A 1000 69.4 4.00 GB 8.00 GB 28.12 GB 40 25 75%",
		"102 3 0.2 0.01 GB 0.02 GB 0.07 GB 0 0 -",
		"all (each track once) 1001 69.5 4.00 GB 8.01 GB 28.15 GB 40 25 75%",
	} {
		if got := strings.Join(strings.Fields(lines[i]), " "); got != want {
			t.Errorf("line %d: %q, want %q", i, got, want)
		}
	}
	if !strings.Contains(out.String(), "2 saved album(s) are not counted") {
		t.Errorf("the albums that were not read are not named:\n%s", out.String())
	}
}

func TestMusicUsage(t *testing.T) {
	for _, args := range [][]string{{"music"}, {"music", "stats"}, {"music", "library-stats", "x"}, {"music", "find"}, {"music", "remove-track"}, {"music", "remove-track", "7", "x"}, {"music", "restore-track", "-7"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut, nil); code != 2 {
			t.Errorf("%v: exit code %d", args, code)
		}
	}
}
