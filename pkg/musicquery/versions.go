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
	"strings"
)

// version is a set of the kinds of recording other than the original studio
// one that a title, an album or a query names. A remaster is the same
// recording and is not one of them.
type version uint8

const (
	versionLive     version = 1 << iota // live, concert, unplugged
	versionRemix                        // remix, mashup, a named mix
	versionAcoustic                     // acoustic, stripped
	versionCover                        // cover, tribute, karaoke, instrumental, parody, 8-bit
	versionAltered                      // slowed, sped up, nightcore, reverb
	versionDemo                         // demo, rehearsal, a whole album in one upload
)

// versionWords are the single normalized words that name a version. Words
// that end in "*" match as prefixes (Russian endings vary).
var versionWords = map[string]version{
	"live":      versionLive,
	"concert":   versionLive,
	"концерт*":  versionLive,
	"unplugged": versionLive,
	"живои":     versionLive,
	"живьем":    versionLive,

	"remix":   versionRemix,
	"remixed": versionRemix,
	"remixes": versionRemix,
	"rmx":     versionRemix,
	"ремикс*": versionRemix,
	"mashup":  versionRemix,
	"мэшап":   versionRemix,
	"rework":  versionRemix,

	"acoustic": versionAcoustic,
	"акустик*": versionAcoustic,
	"stripped": versionAcoustic,

	"cover":         versionCover,
	"covers":        versionCover,
	"кавер*":        versionCover,
	"tribute":       versionCover,
	"трибьют*":      versionCover,
	"трибут*":       versionCover,
	"karaoke":       versionCover,
	"караоке":       versionCover,
	"instrumental":  versionCover,
	"инструментал*": versionCover,
	"минус*":        versionCover,
	"lullaby":       versionCover,
	"lullabies":     versionCover,
	"колыбельн*":    versionCover,
	"parody":        versionCover,
	"пародия":       versionCover,
	"ringtone":      versionCover,
	"рингтон*":      versionCover,
	"emulation":     versionCover,
	"reimagined":    versionCover,
	"performs":      versionCover,

	"slowed":     versionAltered,
	"reverb":     versionAltered,
	"nightcore":  versionAltered,
	"daycore":    versionAltered,
	"8d":         versionAltered,
	"tiktok":     versionAltered,
	"замедленн*": versionAltered,
	"ускоренн*":  versionAltered,

	"demo":      versionDemo,
	"rehearsal": versionDemo,
	"репетиция": versionDemo,
}

// versionPhrases are versions named by two words in a row.
var versionPhrases = map[[2]string]version{
	{"sped", "up"}:       versionAltered,
	{"speed", "up"}:      versionAltered,
	{"bass", "boosted"}:  versionAltered,
	{"8", "bit"}:         versionCover,
	{"16", "bit"}:        versionCover,
	{"32", "bit"}:        versionCover,
	{"originally", "by"}: versionCover,
	{"made", "famous"}:   versionCover,
	{"style", "of"}:      versionCover,
	{"full", "album"}:    versionDemo,
	{"полныи", "альбом"}: versionDemo,
}

// versionPrefixes are the prefixes of versionWords that end in "*".
var versionPrefixes = func() map[string]version {
	m := map[string]version{}
	for w, v := range versionWords {
		if p, ok := strings.CutSuffix(w, "*"); ok {
			m[p] = v
		}
	}
	return m
}()

// versionsOf returns the versions named by normalized words. "mix" names a
// remix unless "original" comes before it ("Original Mix" is the studio
// recording of a dance track).
func versionsOf(words []string) version {
	var v version
	for i, w := range words {
		if x, ok := versionWords[w]; ok {
			v |= x
		} else {
			for p, x := range versionPrefixes {
				if strings.HasPrefix(w, p) {
					v |= x
					break
				}
			}
		}
		if w == "mix" && (i == 0 || words[i-1] != "original") {
			v |= versionRemix
		}
		if i > 0 {
			v |= versionPhrases[[2]string{words[i-1], w}]
		}
	}
	return v
}
