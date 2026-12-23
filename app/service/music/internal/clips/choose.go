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

package clips

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
	"github.com/teamgram/teamgram-server/pkg/musicquery"
)

// Song is what a video is looked for by.
type Song struct {
	Title, Performer string
	Seconds          int32
}

// maxPart bounds the performer and the title in a query, in bytes: the
// service of the videos takes 1000 for both, and a credit may name dozens of
// artists.
const maxPart = 400

// Query is what YouTube Music is asked for the videos of s.
func Query(s Song) string {
	core, _ := identity.SplitTitle(s.Title)
	return bounded(s.Performer) + " " + bounded(core)
}

// bounded cuts s to maxPart bytes, at the end of a word when it has one.
func bounded(s string) string {
	if len(s) <= maxPart {
		return s
	}
	n := maxPart
	for !utf8.RuneStart(s[n]) {
		n--
	}
	if i := strings.LastIndexByte(s[:n], ' '); i > 0 {
		n = i
	}
	return strings.TrimRight(s[:n], " ,;&")
}

// Choose returns the first of videos that is the official video of s, nil
// when none is. A track gets a video only when the source itself names it:
//
//   - the video is one the artist or the label published, not an upload of a
//     user, a lyrics video or a cover;
//   - one of its artists is one of the track's;
//   - it has the track's title and is the same take of it (a video of a
//     concert is not that of the studio recording);
//   - its length is between half and three times the track's: videos have
//     intros, a teaser is much shorter.
//
// The names are compared by their search keys, since YouTube writes them now
// in Latin letters, now in Cyrillic ones ("DDT - Chto Takoe Osen'"). refused
// are videos that could not be had.
func Choose(s Song, videos []Video, refused ...string) *Video {
	title, version := identity.SplitTitle(s.Title)
	want := musicquery.SearchKey(title)
	names := Performers(s.Performer)
	if want == "" || len(names) == 0 {
		return nil
	}
	for i := range videos {
		v := &videos[i]
		if !v.Official || slices.Contains(refused, v.ID) {
			continue
		}
		if s.Seconds > 0 && v.Seconds > 0 && (v.Seconds < s.Seconds/2 || v.Seconds > 3*s.Seconds) {
			continue
		}
		var theirs []string
		for _, a := range v.Artists {
			theirs = append(theirs, Performers(a)...)
		}
		if !slices.ContainsFunc(theirs, func(n string) bool { return slices.Contains(names, n) }) {
			continue
		}
		core, take := identity.SplitTitle(v.Title)
		if take != version {
			continue
		}
		if musicquery.SearchKey(core) == want {
			return v
		}
		// "The Weeknd - Blinding Lights": the artist before the title.
		if artist, rest, ok := strings.Cut(core, " - "); ok && musicquery.SearchKey(rest) == want {
			if slices.ContainsFunc(Performers(artist), func(n string) bool { return slices.Contains(names, n) }) {
				return v
			}
		}
	}
	return nil
}

// between are the words and signs between the names of a credit.
var between = strings.NewReplacer("&", "\n", ",", "\n", ";", "\n", " x ", "\n", " X ", "\n", " и ", "\n", " and ", "\n",
	" feat. ", "\n", " feat ", "\n", " ft. ", "\n", " ft ", "\n")

// Performers returns the search keys of a credit: of the whole and of each
// name in it ("Miyagi & Andy Panda" is also "Miyagi").
func Performers(credit string) []string {
	var out []string
	for _, name := range append([]string{credit}, strings.Split(between.Replace(credit), "\n")...) {
		if k := musicquery.SearchKey(name); k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}
