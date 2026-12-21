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

package home

import (
	"strings"

	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
)

// Genres are the genres a mix is made for, by the names the sections carry
// (KindMixGenre + the name); the clients have a title for each.
var Genres = []string{
	"pop", "rock", "alternative", "hiphop", "electronic", "soul", "metal",
	"folk", "jazz", "classical", "blues", "reggae", "country", "latin",
}

// genreWords tell a genre of Genres by a word or words of the catalog's
// name, normalized; the first that matches names it, so the narrower come
// before the wider ("indie rock" is alternative, "folk metal" is metal).
var genreWords = []struct{ words, genre string }{
	{"hip hop", "hiphop"}, {"rap", "hiphop"}, {"trap", "hiphop"},
	{"metal", "metal"},
	{"alternative", "alternative"}, {"indie", "alternative"}, {"punk", "alternative"}, {"grunge", "alternative"},
	{"r b", "soul"}, {"rnb", "soul"}, {"soul", "soul"}, {"funk", "soul"},
	{"electro", "electronic"}, {"electronic", "electronic"}, {"electronica", "electronic"}, {"dance", "electronic"},
	{"techno", "electronic"}, {"house", "electronic"}, {"trance", "electronic"}, {"dubstep", "electronic"},
	{"reggae", "reggae"}, {"dancehall", "reggae"}, {"ska", "reggae"},
	{"blues", "blues"}, {"jazz", "jazz"}, {"classical", "classical"}, {"opera", "classical"},
	{"country", "country"}, {"latin", "latin"}, {"latino", "latin"}, {"reggaeton", "latin"},
	{"folk", "folk"}, {"singer songwriter", "folk"},
	{"rock", "rock"}, {"pop", "pop"},
}

// genreOf is the genre of Genres that name, the catalog's, is; empty for
// one that no mix is made for ("Films/Games", "Kids").
func genreOf(name string) string {
	n := " " + identity.Normalize(name) + " "
	for _, g := range genreWords {
		if strings.Contains(n, " "+g.words+" ") {
			return g.genre
		}
	}
	return ""
}

// reissueWords are words of the title of an album that is no new release:
// the catalog dates a remaster or an anniversary edition by its own year.
var reissueWords = []string{
	"remaster", "remastered", "remasters", "anniversary", "deluxe", "expanded", "reissue", "edition",
	"remix", "remixes", "remixed", "karaoke", "live", "instrumental", "instrumentals", "acoustic",
	"best of", "greatest hits", "sped up", "slowed", "compilation",
	"pereizdanie", "yubileynoe", "yubileynyy", "izbrannoe", "luchshee", "luchshie", "kontsert", "remiksy", "akustika",
}

// reissue reports whether the title of an album says it is an old one again,
// a concert or a collection.
func reissue(title string) bool {
	n := " " + identity.Normalize(title) + " "
	for _, w := range reissueWords {
		if strings.Contains(n, " "+w+" ") {
			return true
		}
	}
	return false
}
