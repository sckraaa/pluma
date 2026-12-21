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

// song is a track as a list is arranged: by its names.
type song struct {
	id        int64
	title     string
	performer string
}

func (s song) key() string { return identity.TrackKey(s.performer, s.title) }

// titleKey is what two songs of one title share, whoever performs them and
// whatever version they are.
func (s song) titleKey() string {
	core, _ := identity.SplitTitle(s.title)
	if k := identity.Normalize(core); k != "" {
		return k
	}
	return identity.Normalize(s.title)
}

// lead is the comparable name of the first performer of a line: "Miyagi",
// "Miyagi & Эндшпиль" and "Miyagi feat. X" are one act to a listener,
// though they are three performers of the catalog.
func lead(performer string) string {
	p := strings.ToLower(performer)
	end := len(p)
	for _, sep := range []string{",", ";", " & ", " / ", " feat", " ft.", " ft ", " x ", " × ", " with ", " vs"} {
		if i := strings.Index(p, sep); i > 0 {
			end = min(end, i)
		}
	}
	if k := identity.Normalize(p[:end]); k != "" {
		return k
	}
	return identity.Normalize(performer)
}

const (
	// apart is how many songs of others come between two of one act, as long
	// as there are others left.
	apart = 2
)

// arrangement is how a list of suggestions is made of candidates.
type arrangement struct {
	limit int
	// perAct bounds the songs of one act, perSeed those of the act the list
	// started from (seed, as lead tells it).
	perAct, perSeed int
	seed            string
	// known are the songs left out: the keys of what the listener has
	// already, titles the titles left out whoever performs them.
	known  map[string]bool
	titles map[string]bool
}

// arrange picks songs of candidates, the best first, into a list to listen
// to in a row. It mends what the measurement of the engine's radio found
// (music-prototype eval, no-lastfm-2026-12-21-v2: titles that come twice in
// r01 and r19; ten songs of one act in a row at the end of r08):
//
//   - no title comes twice, by whomever and in whatever version;
//   - an act has at most perAct songs;
//   - two songs of one act never follow each other, and have two others
//     between them while there are any.
//
// Otherwise the order of the candidates stays. A list that could only go on
// with the act it just played ends there: a shorter list, not a block.
func arrange(candidates []song, a arrangement) []song {
	type pick struct {
		song
		title, act string
	}
	titles := map[string]bool{}
	pool := make([]pick, 0, len(candidates))
	for _, c := range candidates {
		p := pick{song: c, title: c.titleKey(), act: lead(c.performer)}
		if p.title == "" || titles[p.title] || a.titles[p.title] || a.known[c.key()] {
			continue
		}
		titles[p.title] = true
		pool = append(pool, p)
	}
	var out []song
	var acts []string // of out
	count := map[string]int{}
	allowed := func(p pick) bool {
		most := a.perAct
		if p.act == a.seed && a.seed != "" {
			most = a.perSeed
		}
		return count[p.act] < most
	}
	for len(out) < a.limit {
		found := -1
		for gap := min(apart, len(acts)); found < 0; gap-- {
			recent := acts[len(acts)-gap:]
			for i, p := range pool {
				if allowed(p) && !contains(recent, p.act) {
					found = i
					break
				}
			}
			if gap <= 1 {
				break
			}
		}
		if found < 0 {
			break
		}
		p := pool[found]
		pool = append(pool[:found], pool[found+1:]...)
		out = append(out, p.song)
		acts = append(acts, p.act)
		count[p.act]++
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// interleave joins lists by taking one of each in turn.
func interleave[T any](lists ...[]T) []T {
	var out []T
	for i := 0; ; i++ {
		more := false
		for _, l := range lists {
			if i < len(l) {
				out = append(out, l[i])
				more = true
			}
		}
		if !more {
			return out
		}
	}
}
