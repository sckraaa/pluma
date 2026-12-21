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

package engine

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The calls behind the charts, the radio and the lyrics (task 138). Their
// answers were read from the pinned release of the engine (docs/ops/
// music.md) on 2026-12-21: getTopChart is its own call, the others are
// Subsonic's and OpenSubsonic's.

const (
	// MaxSimilar is the most songs one radio of the engine has: its own
	// default bound (its RadioTrackCount) for every client but its apps.
	MaxSimilar = 50
	// DefaultLyricsBudget is Config.LyricsBudget when it is not set.
	DefaultLyricsBudget = 3500 * time.Millisecond
)

// TopChart returns at most count songs of the chart of what a country plays
// most, the first place first. country is an ISO 3166 code; one the
// source has no chart of answers no songs.
func (c *Client) TopChart(ctx context.Context, country string, count int) ([]Song, error) {
	var out struct {
		TopSongs *struct {
			Entries []struct {
				Song *Song `json:"song"`
			} `json:"entry"`
		} `json:"topSongs"`
	}
	if err := c.call(ctx, "getTopChart", url.Values{"country": {strings.ToLower(country)}, "count": {strconv.Itoa(count)}}, &out); err != nil {
		return nil, err
	}
	if out.TopSongs == nil {
		return nil, fmt.Errorf("%w: getTopChart answered no chart", ErrUnavailable)
	}
	songs := make([]Song, 0, len(out.TopSongs.Entries))
	for _, e := range out.TopSongs.Entries {
		if e.Song != nil {
			songs = append(songs, *e.Song)
		}
	}
	return songs, nil
}

// Similar returns at most count songs like the item of the engine's id, a
// song, an album or an artist. An id the engine forgot and an item it knows
// nothing like both answer no songs: it does not tell them apart.
func (c *Client) Similar(ctx context.Context, id string, count int) ([]Song, error) {
	var out struct {
		Similar *struct {
			Songs []Song `json:"song"`
		} `json:"similarSongs2"`
	}
	if err := c.call(ctx, "getSimilarSongs2", url.Values{"id": {id}, "count": {strconv.Itoa(min(count, MaxSimilar))}}, &out); err != nil {
		return nil, err
	}
	if out.Similar == nil {
		return nil, nil
	}
	return out.Similar.Songs, nil
}

// Lyrics are the words of a song.
type Lyrics struct {
	// Synced is whether each line has its time.
	Synced bool
	Lines  []LyricsLine
}

// LyricsLine is a line; StartMS is when it is sung, 0 in lyrics that are not
// synced.
type LyricsLine struct {
	StartMS int64  `json:"start"`
	Text    string `json:"value"`
}

// Lyrics returns the words of the song of the engine's id, synced ones when
// it has both, nil when it has none. pending tells that nil is not an
// answer yet: the engine looks for the words within a budget of its own,
// then says "none" and goes on looking for the next ask, so a "none" that
// took the whole budget (Config.LyricsBudget) may be words found late.
func (c *Client) Lyrics(ctx context.Context, id string) (l *Lyrics, pending bool, err error) {
	var out struct {
		List *struct {
			Lyrics []struct {
				Synced bool         `json:"synced"`
				Offset int64        `json:"offset"`
				Lines  []LyricsLine `json:"line"`
			} `json:"structuredLyrics"`
		} `json:"lyricsList"`
	}
	start := c.now()
	if err := c.call(ctx, "getLyricsBySongId", url.Values{"id": {id}}, &out); err != nil {
		return nil, false, err
	}
	if out.List != nil {
		for _, s := range out.List.Lyrics {
			if len(s.Lines) == 0 || (l != nil && (l.Synced || !s.Synced)) {
				continue
			}
			l = &Lyrics{Synced: s.Synced, Lines: s.Lines}
			for i := range l.Lines {
				if s.Synced {
					// A positive offset makes the words come sooner (OpenSubsonic
					// structuredLyrics).
					l.Lines[i].StartMS = max(0, l.Lines[i].StartMS-s.Offset)
				} else {
					l.Lines[i].StartMS = 0
				}
			}
		}
	}
	return l, l == nil && c.now().Sub(start) >= c.lyricsBudget, nil
}
