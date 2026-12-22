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
	"slices"
	"strings"
)

// Kind is a type of result row.
type Kind int

const (
	KindSong Kind = iota
	KindAlbum
	KindArtist
)

func (k Kind) String() string {
	switch k {
	case KindSong:
		return "song"
	case KindAlbum:
		return "album"
	case KindArtist:
		return "artist"
	}
	return "unknown"
}

// The weights of a row's score. A row gains for the share of the query's
// words it carries (coverage), for how much of its own base name the query
// names (completeness: "Кино — Группа крови" over "Gruppa Kino — Gruppa
// Krovi" for "kino gruppa krovi") and for a credited artist named in full by
// the query. It loses for a version nobody asked for, for the marks of an
// upload that is not the release (a numbered artist, a hyphenated slug for a
// title, the asked artist's name in the title of somebody else's row), and a
// little for its place in the engine's answer, which breaks ties in the
// engine's favour.
const (
	weightCoverage      = 40
	weightComplete      = 20
	weightArtist        = 25
	weightArtistPartial = 10
	weightAlbumWord     = 0.5
	weightPosition      = 0.3
	// The place counts for the first rows only. The rows of a later variant
	// and of the registry come after all those of the first: "Кино — Группа
	// крови" is no worse an answer to "gruppa krovi" for being the 24th.
	maxPosition = 10

	bonusAskedVersion   = 8
	penaltyMissingAsked = 12
	penaltyNumbered     = 20
	penaltySlug         = 20
	penaltyReupload     = 20
	// A spelling of a title or of an artist that fewer rows use than
	// another spelling of the same name ("Наутилус Помпилус" next to
	// "Наутилус Помпилиус", "Хочеш" next to "Хочешь"), or a word that mixes
	// Latin and Cyrillic letters ("Zемфира"): a typo of an upload.
	penaltyTypo = 8

	// For a query that names no artist: rows that share the base title of
	// a row (the more covers, the better known the song) and rows of its
	// artist among them, or albums that name it ("Tribute to Кино").
	consensusTitleStep  = 2
	consensusTitleCap   = 8
	consensusArtistStep = 3
	consensusArtistCap  = 9

	// For the albums of such a query: the album called as the best song and
	// by its artist ("Кино — Группа крови" next to a cover's album of that
	// name), and, when the query is also the name of an artist, the album
	// called so by another artist the answer names although the query does
	// not ("Pink Floyd" for "the dark side of the moon", which is a band
	// too).
	bonusAlbumOfSong    = 6
	bonusAlbumByAnother = 10

	// Scores of artist rows.
	artistExactScore = 100
	artistInQuery    = 50
	artistQueryShare = 40
	artistOverlap    = 20
	artistCoverAct   = 30
)

// versionPenalty is what a version nobody asked for costs a row. A live
// recording named only by its album costs half.
var versionPenalty = map[version]float64{
	versionLive:     20,
	versionRemix:    20,
	versionAcoustic: 12,
	versionCover:    25,
	versionAltered:  30,
	versionDemo:     20,
}

// Token match qualities: an equal word, the start of the last word of the
// query (the person is still typing), a word with a typo.
const (
	matchExact  = 1.0
	matchPrefix = 0.8
	matchTypo   = 0.7
)

// positionCost is what the place of a row in the engine's answer costs it.
func positionCost(pos int) float64 {
	return weightPosition * float64(min(pos, maxPosition))
}

// tokenScore is how well the query word q matches the row word r.
func tokenScore(q, r string, prefix bool) float64 {
	if q == r {
		return matchExact
	}
	if prefix && len(q) >= 3 && strings.HasPrefix(r, q) {
		return matchPrefix
	}
	qr, rr := []rune(q), []rune(r)
	n := min(len(qr), len(rr))
	if n < 4 {
		return 0
	}
	d := editDistance(qr, rr, 2)
	if d <= 1 || n >= 8 && d <= 2 {
		return matchTypo
	}
	return 0
}

// editDistance is the optimal string alignment distance of a and b (a
// transposition of two neighbours is one edit: "raidohead"), or limit+1 when
// it is above limit.
func editDistance(a, b []rune, limit int) int {
	if d := len(a) - len(b); d > limit || -d > limit {
		return limit + 1
	}
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		lo := cur[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			lo = min(lo, v)
		}
		if lo > limit {
			return limit + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(b)]
}

// queryForm is one variant of the query as the ranking sees it.
type queryForm struct {
	keys     []string // key tokens
	optional []bool   // album words: they count when found and are ignored when not
	asked    version  // versions the query names
}

func newQueryForm(text string) queryForm {
	words := Tokens(text)
	q := queryForm{asked: versionsOf(words)}
	for _, w := range words {
		k := keyWord(w)
		if k == "" {
			continue
		}
		q.keys = append(q.keys, k)
		q.optional = append(q.optional, albumWords[w])
	}
	return q
}

// required is the number of words of q that are not optional.
func (q *queryForm) required() int {
	n := 0
	for _, o := range q.optional {
		if !o {
			n++
		}
	}
	return n
}

// matchCredit matches every token of a credit to a distinct query word. ok
// is true when all are found; used are the words taken; quality is the mean
// token quality; share is the part of the credit found.
func (q *queryForm) matchCredit(credit []string) (ok bool, used []int, quality, share float64) {
	busy := make([]bool, len(q.keys))
	var sum float64
	for _, c := range credit {
		best, bi := 0.0, -1
		for i, k := range q.keys {
			if busy[i] {
				continue
			}
			if s := tokenScore(k, c, false); s > best {
				best, bi = s, i
			}
		}
		if bi < 0 {
			continue
		}
		busy[bi] = true
		used = append(used, bi)
		sum += best
	}
	if len(credit) == 0 {
		return false, nil, 0, 0
	}
	share = float64(len(used)) / float64(len(credit))
	if len(used) == 0 {
		return false, nil, 0, 0
	}
	return len(used) == len(credit), used, sum / float64(len(used)), share
}

// match is the score of a row against a query and the facts behind it.
type match struct {
	score    float64
	coverage float64  // the part of the query's words the row carries
	complete float64  // the part of the row's base name the query names
	artist   bool     // a credited artist is named in full by the query
	penalty  float64  // what versions and upload marks cost the row
	credit   []string // the credit the query names, when artist is set
	spelling string   // and its spelling
	extra    bool     // the name has words beyond its base ("I AM 2 (Intro)")
	named    bool     // the names of the row have every word of the query
	another  bool     // an album raised by bonusAlbumByAnother
}

// rankContext is what the ranking of one variant knows about the whole
// answer.
type rankContext struct {
	q *queryForm
	// artist is the query's artist when the answer shows one: a credit
	// named in full by the query whose row's title is the rest of the
	// query. nil for a query of a title alone.
	artist []string
	// artistOnly is a query that is the name of an artist credited on a
	// song row, and nothing more. A name that is only like the query's must
	// have at least as many rows as there are songs called as the query:
	// "gruppa krovi" is the song everybody plays, not the band "Grupa
	// Krovi" with two others.
	artistOnly bool
	// groups counts song rows by base title (see consensus); nil when the
	// query shows an artist.
	groups map[string]int
	// spellings counts, for each base name of the list, the rows of each
	// spelling of it; popular counts the rows of the answer credited to
	// each artist key.
	spellings map[string]map[string]int
	popular   map[string]map[string]int
}

// scoreRow scores a song or album row at position pos of its list. support
// is the row's count from consensus, 0 for an album row or when the query
// shows an artist.
func (ctx *rankContext) scoreRow(r *row, pos int, support int) match {
	q := ctx.q
	m := match{extra: len(r.full) > len(r.base)}
	taken := make([]bool, len(q.keys))
	var artistSum float64
	bestLen := -1
	var partial float64
	for ci, c := range r.credits {
		ok, used, quality, share := q.matchCredit(c)
		if ok && len(c) > bestLen {
			bestLen = len(c)
			for i := range taken {
				taken[i] = false
			}
			for _, i := range used {
				taken[i] = true
			}
			artistSum = quality * float64(len(c))
			m.artist = true
			m.credit = c
			m.spelling = r.creditSpellings[ci]
			m.score = weightArtist * quality
		} else if !ok && share > partial {
			partial = share
		}
	}
	if !m.artist {
		m.score = weightArtistPartial * partial
	}
	artistTaken := slices.Clone(taken)

	// The rest of the query against the whole title, then the album.
	last := len(q.keys) - 1
	var titleSum float64
	rowUsed := make([]bool, len(r.full))
	for i, k := range q.keys {
		if taken[i] {
			continue
		}
		best, bj := 0.0, -1
		for j, w := range r.full {
			if rowUsed[j] {
				continue
			}
			if s := tokenScore(k, w, i == last); s > best {
				best, bj = s, j
			}
		}
		if bj >= 0 {
			rowUsed[bj] = true
			taken[i] = true
			titleSum += best
		}
	}
	m.named = true
	for i := range q.keys {
		if !taken[i] && !q.optional[i] {
			m.named = false
		}
	}
	var albumSum float64
	albumUsed := make([]bool, len(r.album))
	for i, k := range q.keys {
		if taken[i] {
			continue
		}
		best, bj := 0.0, -1
		for j, w := range r.album {
			if albumUsed[j] {
				continue
			}
			if s := tokenScore(k, w, i == last); s > best {
				best, bj = s, j
			}
		}
		if bj >= 0 {
			albumUsed[bj] = true
			taken[i] = true
			albumSum += weightAlbumWord * best
		}
	}
	denom := 0
	for i := range q.keys {
		if taken[i] || !q.optional[i] {
			denom++
		}
	}
	if denom > 0 {
		m.coverage = (artistSum + titleSum + albumSum) / float64(denom)
	}

	// How much of the base name the words outside the artist name.
	if len(r.base) > 0 {
		qUsed := slices.Clone(artistTaken)
		found := 0
		for _, b := range r.base {
			for i, k := range q.keys {
				if !qUsed[i] && tokenScore(k, b, i == last) > 0 {
					qUsed[i] = true
					found++
					break
				}
			}
		}
		m.complete = float64(found) / float64(len(r.base))
	}

	// Versions.
	for v, cost := range versionPenalty {
		switch {
		case q.asked&v != 0:
			if (r.title|r.inAlbum)&v != 0 {
				m.score += bonusAskedVersion
			} else {
				m.penalty += penaltyMissingAsked
			}
		case r.title&v != 0 || r.inArtist&v != 0:
			m.penalty += cost
		case r.inAlbum&v&versionLive != 0:
			m.penalty += cost / 2
		}
	}

	// Marks of an upload that is not the release.
	if r.numbered {
		m.penalty += penaltyNumbered
	}
	if r.slug {
		m.penalty += penaltySlug
	}
	if ctx.artist != nil {
		if !credited(r, ctx.artist) && (containsAll(r.full, ctx.artist) || containsAll(r.album, ctx.artist)) {
			m.penalty += penaltyReupload
		}
	}

	if ctx.rareSpelling(r) || m.artist && ctx.rareCredit(m.credit, m.spelling) {
		m.score -= penaltyTypo
	}
	m.score += weightCoverage*m.coverage + weightComplete*m.complete - m.penalty - positionCost(pos)
	if support > 0 && m.coverage >= 0.5 {
		g := ctx.groups[strings.Join(r.base, " ")]
		m.score += min(consensusTitleCap, consensusTitleStep*float64(g-1))
		m.score += min(consensusArtistCap, consensusArtistStep*float64(support-1))
	}
	return m
}

// rareSpelling reports a row whose base name other rows of the list spell
// differently more often (see rarer).
func (ctx *rankContext) rareSpelling(r *row) bool {
	return rarer(r.spelling, ctx.spellings[strings.Join(r.base, " ")])
}

// rarer reports whether another spelling in counts has more rows than s and
// is written in the same script: "Vladivostok 2000" is not a typo of
// "Владивосток 2000", but a word mixing scripts ("Zемфира") is compared with
// every spelling.
func rarer(s string, counts map[string]int) bool {
	script := ScriptOf(s)
	for other, c := range counts {
		if c > counts[s] && other != s && (script == ScriptMixed || ScriptOf(other) == script) {
			return true
		}
	}
	return false
}

// rareCredit reports a credit that the answer credits fewer rows to than a
// credit of the same name with a typo's difference, or a spelling of it
// fewer rows use than another (see rarer).
func (ctx *rankContext) rareCredit(credit []string, spelling string) bool {
	key := strings.Join(credit, " ")
	own := ctx.popular[key]
	if rarer(spelling, own) {
		return true
	}
	n := total(own)
	for k, spellings := range ctx.popular {
		if k != key && total(spellings) > n && sameName(strings.Fields(k), credit) {
			return true
		}
	}
	return false
}

func total(m map[string]int) int {
	n := 0
	for _, c := range m {
		n += c
	}
	return n
}

// sameName reports two names of the same words in the same order, up to a
// typo in each.
func sameName(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if tokenScore(a[i], b[i], false) == 0 {
			return false
		}
	}
	return true
}

// spellingsOf counts the spellings of each base name of rows.
func spellingsOf(rows []row) map[string]map[string]int {
	m := make(map[string]map[string]int, len(rows))
	for i := range rows {
		k := strings.Join(rows[i].base, " ")
		if m[k] == nil {
			m[k] = map[string]int{}
		}
		m[k][rows[i].spelling]++
	}
	return m
}

// popularity counts, for each artist key and each spelling of it, the rows
// credited to it: song and album rows, each credit of a row once, and
// artist rows.
func popularity(songs, albums []row, artists []Artist) map[string]map[string]int {
	m := map[string]map[string]int{}
	count := func(key, spelling string) {
		if m[key] == nil {
			m[key] = map[string]int{}
		}
		m[key][spelling]++
	}
	for _, list := range [][]row{songs, albums} {
		for i := range list {
			for ci, c := range list[i].credits {
				count(strings.Join(c, " "), list[i].creditSpellings[ci])
			}
		}
	}
	for _, a := range artists {
		if k := SearchKey(a.Name); k != "" {
			count(k, Normalize(a.Name))
		}
	}
	return m
}

// credited reports whether one of the row's credits is the artist.
func credited(r *row, artist []string) bool {
	for _, c := range r.credits {
		if len(c) == len(artist) && containsAll(c, artist) {
			return true
		}
	}
	return false
}

// containsAll reports whether every word of want has a match among words.
func containsAll(words, want []string) bool {
	if len(want) == 0 || len(words) < len(want) {
		return false
	}
	used := make([]bool, len(words))
	for _, w := range want {
		found := false
		for j, x := range words {
			if !used[j] && tokenScore(w, x, false) > 0 {
				used[j] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// queryArtist finds the artist the query names: a credit that the query
// names in full, on a row whose base name the rest of the query names while
// the rest is all in the row ("Queen" in "Queen Bohemian Rhapsody", but not
// "Gruppa Kino" in "kino gruppa krovi": the rest, "krovi", is not all of its
// title "Gruppa Krovi"). Of several, the one the answer credits more rows to
// wins, then the longer: a row with artist and title swapped ("Страсть к
// курению — Буерак") does not outvote the artist's own rows.
func queryArtist(q *queryForm, rows []row, popular map[string]map[string]int) []string {
	var best []string
	bestRows := 0
	for i := range rows {
		r := &rows[i]
		for _, c := range r.credits {
			ok, used, _, _ := q.matchCredit(c)
			if !ok {
				continue
			}
			rest := make([]string, 0, len(q.keys))
			taken := make([]bool, len(q.keys))
			for _, u := range used {
				taken[u] = true
			}
			for k, w := range q.keys {
				if !taken[k] && !q.optional[k] {
					rest = append(rest, w)
				}
			}
			if len(rest) == 0 {
				continue
			}
			hay := append(slices.Clone(r.full), r.album...)
			if !containsAll(rest, r.base) || !containsAll(hay, rest) {
				continue
			}
			n := total(popular[strings.Join(c, " ")])
			if n > bestRows || n == bestRows && len(c) > len(best) {
				best, bestRows = c, n
			}
		}
	}
	return best
}

// artistMatch scores an artist row's name.
func artistMatch(q *queryForm, name string, pos int) match {
	var m match
	tokens := keyTokens(name)
	if len(tokens) == 0 || len(q.keys) == 0 {
		m.score = -weightPosition * float64(pos)
		return m
	}
	ok, used, quality, share := q.matchCredit(tokens)
	required := q.required()
	switch {
	case ok && len(used) >= required:
		m.score = artistExactScore * quality
		m.artist, m.named, m.coverage, m.complete = true, true, 1, 1
	case ok:
		m.score = artistInQuery + artistOverlap*float64(len(used))/float64(required)
		m.artist, m.complete = true, 1
		m.coverage = float64(len(used)) / float64(required)
	default:
		// The query inside a longer name ("radiohead" for "Radiohead
		// Tribute Band"), or the start of a name being typed.
		found := 0
		last := len(q.keys) - 1
		usedName := make([]bool, len(tokens))
		for i, k := range q.keys {
			for j, w := range tokens {
				if !usedName[j] && tokenScore(k, w, i == last) > 0 {
					usedName[j] = true
					found++
					break
				}
			}
		}
		m.coverage = float64(found) / float64(len(q.keys))
		m.complete = share
		if found == len(q.keys) {
			m.named = true
			m.score = artistQueryShare * float64(found) / float64(len(tokens))
		} else {
			m.score = artistOverlap * m.coverage
		}
	}
	if versionsOf(Tokens(name))&versionCover&^q.asked != 0 {
		m.penalty += artistCoverAct
	}
	m.score -= m.penalty + positionCost(pos)
	return m
}

// bestOf keeps for each row the best of its matches against the variants; a
// row named by one of them stays named.
func bestOf(dst []match, src []match) {
	for i := range dst {
		named := dst[i].named || src[i].named
		if src[i].score > dst[i].score {
			dst[i] = src[i]
		}
		dst[i].named = named
	}
}

// ranked are the matches of each list, in the order of the lists.
type ranked struct {
	songs, albums, artists []match
	// titleOnly: no variant shows an artist of the query.
	titleOnly bool
	// lone: the best song of a query of a title alone is one that no other
	// release or cover of the answer speaks for.
	lone bool
}

// rank scores every row of r against every variant and keeps each row's
// best score.
func rank(forms []queryForm, r Results) ranked {
	songs := make([]row, len(r.Songs))
	for i, s := range r.Songs {
		songs[i] = newSongRow(s)
	}
	albums := make([]row, len(r.Albums))
	for i, a := range r.Albums {
		albums[i] = newAlbumRow(a)
	}
	out := ranked{
		songs:     make([]match, len(songs)),
		albums:    make([]match, len(albums)),
		artists:   make([]match, len(r.Artists)),
		titleOnly: true,
	}
	for i := range out.songs {
		out.songs[i].score = -1e9
	}
	for i := range out.albums {
		out.albums[i].score = -1e9
	}
	for i := range out.artists {
		out.artists[i].score = -1e9
	}
	all := append(slices.Clone(songs), albums...)
	songSpellings, albumSpellings := spellingsOf(songs), spellingsOf(albums)
	popular := popularity(songs, albums, r.Artists)
	for fi := range forms {
		q := &forms[fi]
		if len(q.keys) == 0 {
			continue
		}
		ctx := rankContext{q: q, artist: queryArtist(q, all, popular), popular: popular, spellings: songSpellings}
		if ctx.artist != nil {
			out.titleOnly = false
		}
		am := make([]match, len(r.Artists))
		for i, a := range r.Artists {
			am[i] = artistMatch(q, a.Name, i)
		}
		// The query is an artist whose songs the answer has: their own
		// order stands, the consensus of covers is not needed.
		called := 0
		for i := range songs {
			if m := songs[i].base; len(m) == len(q.keys) && containsAll(m, q.keys) {
				called++
			}
		}
		for i := range songs {
			for _, c := range songs[i].credits {
				if ok, used, quality, _ := q.matchCredit(c); ok && len(used) >= q.required() &&
					(quality == matchExact || total(popular[strings.Join(c, " ")]) >= called) {
					ctx.artistOnly = true
				}
			}
		}
		if ctx.artistOnly {
			out.titleOnly = false
		}
		var support []int
		if ctx.artist == nil && !ctx.artistOnly {
			ctx.groups, support = consensus(songs)
		}
		sm := make([]match, len(songs))
		for i := range songs {
			s := 0
			if support != nil {
				s = support[i]
			}
			sm[i] = ctx.scoreRow(&songs[i], i, s)
		}
		ctx.spellings = albumSpellings
		alm := make([]match, len(albums))
		for i := range albums {
			alm[i] = ctx.scoreRow(&albums[i], i, 0)
		}
		if ctx.artist == nil {
			ctx.preferAlbums(songs, sm, albums, alm, r.Artists)
		}
		if support != nil && len(sm) > 0 {
			if best := bestIndex(sm); support[best] < 2 {
				out.lone = true
			}
		}
		bestOf(out.songs, sm)
		bestOf(out.albums, alm)
		bestOf(out.artists, am)
	}
	return out
}

// preferAlbums raises the album that a query without an artist means among
// those called so (bonusAlbumOfSong, bonusAlbumByAnother).
func (ctx *rankContext) preferAlbums(songs []row, sm []match, albums []row, alm []match, artists []Artist) {
	var song *row
	if !ctx.artistOnly && len(sm) > 0 {
		if best := bestIndex(sm); full(&sm[best]) {
			song = &songs[best]
		}
	}
	for i := range albums {
		a := &albums[i]
		if !full(&alm[i]) || alm[i].artist {
			continue
		}
		if song != nil && slices.Equal(a.base, song.base) && sharesArtist(a, song) {
			alm[i].score += bonusAlbumOfSong
		}
		if !ctx.artistOnly {
			continue
		}
		for _, x := range artists {
			if credited(a, keyTokens(x.Name)) {
				alm[i].score += bonusAlbumByAnother
				alm[i].another = true
				break
			}
		}
	}
}

func bestIndex(ms []match) int {
	best := 0
	for i := range ms {
		if ms[i].score > ms[best].score {
			best = i
		}
	}
	return best
}

func sharesArtist(a, b *row) bool {
	for _, c := range a.credits {
		if credited(b, c) {
			return true
		}
	}
	return false
}

// consensus counts song rows by base title and, for each row, the releases
// of its title group that are credited to one of its artists or whose album
// names one of them. The rows of one release count once: a cover that comes
// with its slowed and sped up versions speaks for nobody but itself.
func consensus(songs []row) (map[string]int, []int) {
	groups := make(map[string]int, len(songs))
	keys := make([]string, len(songs))
	for i := range songs {
		keys[i] = strings.Join(songs[i].base, " ")
		groups[keys[i]]++
	}
	support := make([]int, len(songs))
	for i := range songs {
		releases := map[string]bool{}
		for j := range songs {
			if keys[i] == keys[j] && (j == i || sharesCredit(&songs[i], &songs[j])) {
				releases[releaseOf(&songs[j])] = true
			}
		}
		support[i] = len(releases)
	}
	return groups, support
}

// sharesCredit reports whether row b is credited to one of a's artists
// ("Шура Би-2" to "Би-2", "Шатунов Юрий" to "Юрий Шатунов") or is on an
// album that names one of them ("Мой ласковый май").
func sharesCredit(a, b *row) bool {
	for _, c := range a.credits {
		for _, d := range b.credits {
			if containsAll(d, c) {
				return true
			}
		}
		if containsAll(b.album, c) {
			return true
		}
	}
	return false
}

// releaseOf names the release of a song: its artist and its album.
func releaseOf(r *row) string {
	artist := ""
	if len(r.credits) > 0 {
		artist = strings.Join(r.credits[0], " ")
	}
	return artist + "|" + strings.Join(r.album, " ")
}
