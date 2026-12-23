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

// Package words puts the words of a song together from what the sources have
// (task 158): YouTube Music knows when each line is sung in the very
// recording that is played, but its words are those the label lets it show,
// with some left out or starred; the open collection has them whole, often
// without times or with those of another release. The lines and the times are
// of the first, the words missing from them of the second.
package words

import (
	"slices"
	"strings"
	"unicode"
)

// Line is a line of the words; MS is when it is sung, -1 when not known.
type Line struct {
	MS   int32
	Text string
}

const (
	// sameSong is the share of the words of the shorter version that must be
	// in the longer one, in their order, for the two to be of one song.
	sameSong = 0.6
	// maxGap is how many words may be put into one place of a line.
	maxGap = 14
	// minRoom is the share of the time missing lines take at the pace of the
	// song that must be silent for them to come in.
	minRoom = 0.6
	// defaultPace is how long a word takes, in ms, when the song does not
	// tell.
	defaultPace = 400
	// maxCompared bounds the words of a version that are compared.
	maxCompared = 3000
)

// token is a word of a line.
type token struct {
	text string // as written, with its punctuation
	key  string // what is compared
	line int
}

func tokens(lines []Line) []token {
	var out []token
	for i, l := range lines {
		for _, w := range strings.Fields(l.Text) {
			if k := key(w); k != "" {
				out = append(out, token{text: w, key: k, line: i})
			} else if n := len(out); n > 0 && out[n-1].line == i {
				out[n-1].text += " " + w // a dash between words
			}
			if len(out) == maxCompared {
				return out
			}
		}
	}
	return out
}

func key(w string) string {
	return strings.Map(func(r rune) rune {
		switch r = unicode.ToLower(r); {
		case r == 'ё':
			return 'е'
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '*':
			return r
		}
		return -1
	}, w)
}

// masked reports a word with letters hidden: "б***ь", "***", "f**k".
func masked(k string) bool { return strings.Contains(k, "*") }

// Censored reports whether a version hides letters of its words.
func Censored(lines []Line) bool {
	return slices.ContainsFunc(tokens(lines), func(t token) bool { return masked(t.key) })
}

// Count is how many words lines have.
func Count(lines []Line) int { return len(tokens(lines)) }

// Synced reports whether every line has its time.
func Synced(lines []Line) bool {
	return len(lines) > 0 && !slices.ContainsFunc(lines, func(l Line) bool { return l.MS < 0 })
}

// matches pairs the words of a and b that are the same, in their order: the
// longest common subsequence.
func matches(a, b []token) [][2]int {
	width := len(b) + 1
	table := make([]uint16, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i].key == b[j].key {
				table[i*width+j] = table[(i+1)*width+j+1] + 1
			} else {
				table[i*width+j] = max(table[(i+1)*width+j], table[i*width+j+1])
			}
		}
	}
	var out [][2]int
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i].key == b[j].key:
			out = append(out, [2]int{i, j})
			i, j = i+1, j+1
		case table[(i+1)*width+j] >= table[i*width+j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// Same tells how much two versions agree: the share of the words of the
// shorter one the longer one has in the same order.
func Same(a, b []Line) float64 {
	ta, tb := tokens(a), tokens(b)
	n := min(len(ta), len(tb))
	if n == 0 {
		return 0
	}
	return float64(len(matches(ta, tb))) / float64(n)
}

// Restore returns timed with the words it leaves out or hides taken from
// full, another version of the same song; ok is false when they are not of
// one song, and timed is returned as it is. length is that of the recording,
// 0 when not known.
//
// Lines that are missing whole are those a label cut out and left the beat
// for: they come in where timed is silent long enough for them to be sung at
// the pace of the rest. Without that silence they are of another
// arrangement of the song, a verse this recording has not.
func Restore(timed, full []Line, length int32) (out []Line, ok bool) {
	a, b := tokens(timed), tokens(full)
	if len(a) == 0 || len(b) == 0 {
		return timed, false
	}
	pairs := matches(a, b)
	if float64(len(pairs)) < sameSong*float64(min(len(a), len(b))) {
		return timed, false
	}
	r := restoring{timed: timed, full: full, a: a, b: b, texts: make([][]string, len(timed)), missing: map[int][]int{},
		matchedA: map[int]bool{}, matchedB: map[int]bool{}}
	for _, p := range pairs {
		r.matchedA[a[p[0]].line], r.matchedB[b[p[1]].line] = true, true
	}
	pa, pb := 0, 0
	for _, p := range pairs {
		r.gap(pa, p[0], pb, p[1])
		r.put(a[p[0]].line, a[p[0]])
		pa, pb = p[0]+1, p[1]+1
	}
	r.gap(pa, len(a), pb, len(b))
	return r.lines(length), true
}

type restoring struct {
	timed, full []Line
	a, b        []token
	texts       [][]string
	// missing are the lines of full that timed has not, by the line of timed
	// they follow, -1 before the first.
	missing            map[int][]int
	matchedA, matchedB map[int]bool // the lines with a word of a pair
}

func (r *restoring) put(line int, list ...token) {
	for _, t := range list {
		r.texts[line] = append(r.texts[line], t.text)
	}
}

// gap takes the words between two pairs: ours a[pa:ea], theirs b[pb:eb].
func (r *restoring) gap(pa, ea, pb, eb int) {
	ours, theirs := r.a[pa:ea], r.b[pb:eb]
	hides := func(t token) bool { return masked(t.key) }
	hidden, foreign := slices.ContainsFunc(ours, hides), false
	for _, t := range ours {
		foreign = foreign || !r.matchedA[t.line]
	}
	// Theirs by lines: the parts of the lines ours has, and whole lines.
	var before, after, whole []token
	var lines []int
	for _, t := range theirs {
		switch {
		case !r.matchedB[t.line]:
			whole = append(whole, t)
			if n := len(lines); n == 0 || lines[n-1] != t.line {
				lines = append(lines, t.line)
			}
		case pb > 0 && r.b[pb-1].line == t.line:
			before = append(before, t)
		default:
			after = append(after, t)
		}
	}
	usable := func(l []token) bool { return len(l) <= maxGap && !slices.ContainsFunc(l, hides) }
	switch {
	case hidden && len(theirs) > 0 && usable(theirs):
		r.put(ours[0].line, theirs...)
		return
	case len(ours) > 0:
		r.keep(ours)
	default:
		if pa > 0 && usable(before) {
			r.put(r.a[pa-1].line, before...)
		}
		if ea < len(r.a) && usable(after) {
			r.put(r.a[ea].line, after...)
		}
	}
	// A line of ours without a word in common may be the same line in
	// another spelling: then nothing is known to be missing.
	if foreign || slices.ContainsFunc(whole, hides) {
		return
	}
	at := -1
	if ea > 0 {
		at = r.a[ea-1].line
	}
	r.missing[at] = append(r.missing[at], lines...)
}

func (r *restoring) keep(list []token) {
	for _, t := range list {
		r.put(t.line, t)
	}
}

// pace is how long a word takes in timed, in ms: the median of its lines.
func (r *restoring) pace() float64 {
	var all []float64
	for i := range r.timed[:len(r.timed)-1] {
		n := len(strings.Fields(r.timed[i].Text))
		if d := r.timed[i+1].MS - r.timed[i].MS; n > 0 && d > 0 && r.timed[i].MS >= 0 {
			all = append(all, float64(d)/float64(n))
		}
	}
	if len(all) == 0 {
		return defaultPace
	}
	slices.Sort(all)
	return all[len(all)/2]
}

// lines puts the version together.
func (r *restoring) lines(length int32) []Line {
	pace := r.pace()
	synced := Synced(r.timed)
	var out []Line
	insert := func(at int) int {
		// The silence after the line at: the pauses timed marks are a part
		// of it. Returned is the line that follows.
		next := at + 1
		for next < len(r.timed) && strings.TrimSpace(r.timed[next].Text) == "" {
			next++
		}
		lines := r.missing[at]
		if len(lines) == 0 {
			return at + 1
		}
		var count int
		for _, l := range lines {
			count += len(strings.Fields(r.full[l].Text))
		}
		if !synced {
			for _, l := range lines {
				out = append(out, Line{MS: -1, Text: r.full[l].Text})
			}
			return at + 1
		}
		from, to := float64(0), float64(length)
		if at >= 0 {
			from = float64(r.timed[at].MS) + pace*float64(len(r.texts[at]))
			// A pause that is marked tells when the line before it ends.
			if at+1 < next {
				from = float64(r.timed[at+1].MS)
			}
		}
		if next < len(r.timed) {
			to = float64(r.timed[next].MS)
		}
		need := pace * float64(count)
		if to-from < need*minRoom {
			return at + 1
		}
		// A long silence is not all theirs: they are sung at the pace of the
		// song, next to the line that follows, as an intro or a solo is
		// before the words; between two lines they start after the first.
		step := min(need, to-from) / float64(count)
		if at < 0 {
			from = to - need
			from = max(from, 0)
		}
		for _, l := range lines {
			out = append(out, Line{MS: int32(from), Text: r.full[l].Text})
			from += step * float64(len(strings.Fields(r.full[l].Text)))
		}
		return next
	}
	i := insert(-1)
	for i < len(r.timed) {
		l := r.timed[i]
		if len(r.texts[i]) > 0 {
			l.Text = strings.Join(r.texts[i], " ")
		}
		out = append(out, l)
		i = insert(i)
	}
	return out
}

// Coverage is the share of the words of query that lines have next to each
// other in its order: how surely the query is a line of this song.
func Coverage(query string, lines []Line) float64 {
	q, all := tokens([]Line{{Text: query}}), tokens(lines)
	if len(q) == 0 {
		return 0
	}
	best := 0
	window := len(q) + len(q)/2 + 1
	for i := range all {
		if all[i].key != q[0].key && (len(q) < 2 || all[i].key != q[1].key) {
			continue
		}
		best = max(best, len(matches(q, all[i:min(len(all), i+window)])))
	}
	return float64(best) / float64(len(q))
}
