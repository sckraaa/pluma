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

package transfer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
)

const (
	// lookEvery is how often the worker looks for lists by itself; a new
	// list wakes it at once.
	lookEvery = time.Minute
	// turn is how many names of a list are looked for before the next list
	// has its turn.
	turn = 12
	// Gap is the least time between two searches of the open catalog, which
	// counts the requests of an address (50 in 5 seconds, those of people
	// among them). The engine is not asked: each search of it asks YouTube
	// too, and on 2026-12-23 some 600 of them in a few minutes closed the
	// search of YouTube to the address.
	Gap = 250 * time.Millisecond
	// restAfter is how long the worker leaves the catalog alone when it does
	// not answer.
	restAfter = 30 * time.Second
	// findTimeout bounds the search of a name.
	findTimeout = time.Minute
	// near is by how many seconds a recording may be longer or shorter than
	// the one asked for and still be taken before the others.
	near = 12
	// stuckAfter is after how many turns in a row without one answer the
	// names of a turn count as failed: half an hour of a catalog that is
	// away is waited out, a list of names it never answers is not kept
	// forever.
	stuckAfter = 60
)

var metricTracks = metric.NewCounterVec(&metric.CounterVecOpts{
	Namespace: "music",
	Name:      "transfer_tracks_total",
	Help:      "Tracks of the lists moved from other services, by result: moved, missing, failed.",
	Labels:    []string{"result"},
})

// Known finds in the registry alone (*search.Searcher).
type Known interface {
	Known(ctx context.Context, query string) ([]int64, error)
}

// Catalog is the open catalog of tracks (*clips.Client).
type Catalog interface {
	Tracks(ctx context.Context, query string) ([]clips.Track, error)
}

// Registry reads tracks and registers those of the open catalog
// (*registry.Registry).
type Registry interface {
	Tracks(ctx context.Context, ids []int64) ([]*registry.Track, error)
	RegisterListed(ctx context.Context, t clips.Track) (int64, error)
	RegisterUpload(ctx context.Context, v clips.Video) (int64, error)
}

// Mover moves the lists.
type Mover struct {
	library  *musiclibrary.Store
	known    Known
	catalog  Catalog
	registry Registry
	wake     chan struct{}
	rest     time.Duration
	gap      time.Duration
	// asked is when the catalog was asked last; Run's alone.
	asked time.Time
	// stuck counts the turns in a row a list got no answer in; Run's alone.
	stuck map[int64]int
}

// New returns a Mover that asks the catalog once in gap; Run makes it work.
func New(library *musiclibrary.Store, k Known, c Catalog, r Registry, gap time.Duration) *Mover {
	return &Mover{library: library, known: k, catalog: c, registry: r, wake: make(chan struct{}, 1), rest: restAfter, gap: gap, stuck: map[int64]int{}}
}

// Wake tells that there is a new list.
func (m *Mover) Wake() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Run moves the lists people gave until ctx ends, also those a restart of the
// service broke off.
func (m *Mover) Run(ctx context.Context) {
	for ctx.Err() == nil {
		busy, err := m.round(ctx)
		wait := lookEvery
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			logx.Errorf("music: moving lists: %v", err)
			wait = m.rest
		case busy:
			continue
		}
		if err := m.library.DropOldTransfers(ctx); err != nil && ctx.Err() == nil {
			logx.Errorf("music: %v", err)
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-t.C:
		case <-m.wake:
		}
		t.Stop()
	}
}

// round gives each waiting list of each user a turn and tells whether there
// was one. The users take turns too: of each only the oldest list goes on.
func (m *Mover) round(ctx context.Context) (bool, error) {
	list, err := m.library.WaitingTransfers(ctx)
	if err != nil {
		return false, err
	}
	served := map[int64]bool{}
	for _, t := range list {
		if served[t.UserID] {
			continue
		}
		served[t.UserID] = true
		if err := m.serve(ctx, t); err != nil {
			return true, err
		}
	}
	return len(list) > 0, nil
}

func (m *Mover) serve(ctx context.Context, t *musiclibrary.Transfer) error {
	names, err := m.library.NextNames(ctx, t.ID, turn)
	if err != nil {
		return err
	}
	found := make([]musiclibrary.TransferFound, len(names))
	for i, n := range names {
		found[i] = musiclibrary.TransferFound{Position: n.Position, Failed: true}
	}
	var failed error
	answered := 0
	for i, n := range names {
		id, err := m.find(ctx, Track{Title: n.Title, Artist: n.Artist, Seconds: n.Seconds, Video: n.Video})
		if ctx.Err() != nil {
			return ctx.Err() // of a stop, nothing is written
		}
		if err == nil {
			found[i].Track, found[i].Failed = id, false
			answered++
		} else if failed = err; answered == 0 {
			break // it is away; the names after this one would fail too
		}
	}
	if failed != nil && answered == 0 {
		if m.stuck[t.ID]++; m.stuck[t.ID] < stuckAfter {
			return failed
		}
	}
	delete(m.stuck, t.ID)
	if err := m.library.MoveFound(ctx, t, found); errors.Is(err, musiclibrary.ErrTransfer) {
		// The playlist was deleted: its owner does not want the list.
		if err := m.library.DeleteTransfer(ctx, t.UserID, t.ID); err != nil && !errors.Is(err, musiclibrary.ErrTransfer) {
			return err
		}
		return nil
	} else if err != nil {
		return err
	}
	for _, f := range found {
		switch {
		case f.Failed:
			metricTracks.Inc("failed")
		case f.Track == 0:
			metricTracks.Inc("missing")
		default:
			metricTracks.Inc("moved")
		}
	}
	return nil
}

// find returns the track of the catalog that t is, 0 without one.
func (m *Mover) find(ctx context.Context, t Track) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, findTimeout)
	defer cancel()
	id, err := m.findNamed(ctx, t)
	if id != 0 || err != nil {
		return id, err
	}
	if v, ok := upload(t); ok && altered(v.Title) == altered(t.Title) {
		if id, err := m.findNamed(ctx, v); id != 0 || err != nil {
			return id, err
		}
	}
	if t.Video == "" {
		return 0, nil
	}
	// The catalog does not have it, or not under this name: a remix somebody
	// made, a song slowed down, one whose names YouTube tells in other
	// letters. Its video is the very recording the person chose.
	return m.registry.RegisterUpload(ctx, clips.Video{ID: t.Video, Title: t.Title, Artists: []string{t.Artist}, Seconds: t.Seconds})
}

// upload is the track an upload of a video names in its title: "Artist -
// Title | Official Video" by the channel that put it there.
func upload(t Track) (Track, bool) {
	name, _, _ := strings.Cut(t.Title, " | ")
	artist, title, ok := strings.Cut(name, " - ")
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	return Track{Title: title, Artist: artist, Seconds: t.Seconds, Video: t.Video}, ok && artist != "" && title != ""
}

func (m *Mover) findNamed(ctx context.Context, t Track) (int64, error) {
	artists := performers(t.Artist)
	core, version := identity.SplitTitle(t.Title)
	if core == "" {
		core = t.Title
	}
	query := core
	if len(artists) > 0 {
		query = artists[0] + " " + core
	}
	if version != identity.VersionNone {
		query += " " + string(version)
	}
	queries := []string{query}
	if whole := strings.TrimSpace(t.Artist + " " + t.Title); !strings.EqualFold(whole, query) {
		queries = append(queries, whole)
	}
	ids, err := m.known.Known(ctx, queries[0])
	if err != nil {
		return 0, err
	}
	tracks, err := m.registry.Tracks(ctx, ids)
	if err != nil {
		return 0, err
	}
	if id := choose(t, tracks); id != 0 {
		return id, nil
	}
	for _, q := range queries {
		if err := m.wait(ctx); err != nil {
			return 0, err
		}
		found, err := m.catalog.Tracks(ctx, q)
		if err != nil {
			return 0, err
		}
		list := make([]*registry.Track, len(found))
		for i, f := range found {
			// ID is the place in found: the registry has none of them yet.
			list[i] = &registry.Track{ID: int64(i + 1), Title: f.Title, Performer: f.Artist, Duration: f.Seconds}
		}
		i := choose(t, list)
		if i == 0 {
			i = chooseSpelled(t, list)
		}
		if i != 0 {
			return m.registry.RegisterListed(ctx, found[i-1])
		}
	}
	return 0, nil
}

// wait returns when the catalog may be asked again.
func (m *Mover) wait(ctx context.Context) error {
	t := time.NewTimer(time.Until(m.asked.Add(m.gap)))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		m.asked = time.Now()
		return nil
	}
}

// choose returns the track of list that is t: of the same name, the same take
// and an artist of t (akin). Among those the first one of about its length, or the
// one nearest to it; of a track whose video is known only one of about its
// length, for the video is the recording itself.
func choose(t Track, list []*registry.Track) int64 {
	core, version := identity.SplitTitle(t.Title)
	speed := altered(t.Title)
	artists := performers(t.Artist)
	var best int64
	var bestOff int32
	for _, c := range list {
		name, take := identity.SplitTitle(c.Title)
		if take != version || !same(name, core) || altered(c.Title) != speed {
			continue
		}
		off := int32(0)
		if t.Seconds > 0 && c.Duration > 0 {
			if off = max(c.Duration-t.Seconds, t.Seconds-c.Duration); off <= near {
				off = 0
			}
		}
		if off > 0 && t.Video != "" {
			continue
		}
		theirs := performers(c.Performer)
		if !share(artists, theirs, same) && (t.Seconds <= 0 || c.Duration <= 0 || off > 0 || !share(artists, theirs, akin)) {
			continue
		}
		if best == 0 || off < bestOff {
			best, bestOff = c.ID, off
		}
	}
	return best
}

// spelledNear is by how many seconds a recording may differ whose artist is
// told by the catalog alone.
const spelledNear = 2

// chooseSpelled returns the track of list that is t with its artist in other
// letters: Apple Music has "Skryptonite" and "Allj" where the catalog has
// "Скриптонит" and "Элджей". No rule of spelling leads from one to the other,
// but the catalog, asked for the artist and the title, knows whom it is asked
// for: its answer is taken when the title, the take and the length agree.
func chooseSpelled(t Track, list []*registry.Track) int64 {
	if t.Artist == "" || t.Seconds <= 0 {
		return 0
	}
	core, version := identity.SplitTitle(t.Title)
	speed := altered(t.Title)
	latin, other := letters(performers(t.Artist)[0])
	for _, c := range list {
		if c.Performer == "" || c.Duration <= 0 {
			continue
		}
		name, take := identity.SplitTitle(c.Title)
		if take != version || !same(name, core) || altered(c.Title) != speed || max(c.Duration-t.Seconds, t.Seconds-c.Duration) > spelledNear {
			continue
		}
		theirLatin, theirOther := letters(performers(c.Performer)[0])
		if latin && !other && theirOther && !theirLatin || other && !latin && theirLatin && !theirOther {
			return c.ID
		}
	}
	return 0
}

// altered tells which way the speed of a recording was changed, as its title
// says: "slowed", "sped" or "" of one that plays as it was made. The names of
// such a one and of the original are the same but for this, and people keep
// them for it. A word that is of the name of the song itself ("Slow Dancing")
// is in both titles.
func altered(title string) string {
	name := " " + strings.ToLower(identity.Normalize(title)) + " "
	for _, w := range []string{" slowed", " slow ", " slowly ", " s l o w e d ", " zamedl", " daycore "} {
		if strings.Contains(name, w) {
			return "slowed"
		}
	}
	for _, w := range []string{" sped ", " speed up ", " speedup ", " speeded ", " s p e d ", " nightcore ", " uskoren"} {
		if strings.Contains(name, w) {
			return "sped"
		}
	}
	return ""
}

// letters tells whether s has Latin letters and whether it has others.
func letters(s string) (latin, other bool) {
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Latin, r):
			latin = true
		case unicode.IsLetter(r):
			other = true
		}
	}
	return latin, other
}

// same tells whether two names are one, however they are spelled.
func same(a, b string) bool {
	if x, y := identity.Normalize(a), identity.Normalize(b); x == y && x != "" {
		return true
	}
	x, y := musicquery.SearchKey(a), musicquery.SearchKey(b)
	return x == y && x != ""
}

// akin tells whether one name is the other said shorter, or the same written
// apart: "The Black Eyed Peas" and "Black Eyed Peas", "Jung Kook" and
// "Jungkook". It is enough only for a recording of the same length.
func akin(a, b string) bool {
	x, y := strings.Fields(identity.Normalize(a)), strings.Fields(identity.Normalize(b))
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	if strings.Join(x, "") == strings.Join(y, "") {
		return true
	}
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) == 1 && len([]rune(x[0])) < 4 {
		return false // "the", "a": said of too many
	}
	return slices.Equal(x, y[:len(x)]) || slices.Equal(x, y[len(y)-len(x):])
}

// share tells whether a and b have a name in common as is says.
func share(a, b []string, is func(a, b string) bool) bool {
	if len(a) == 0 {
		return true // the list names no artist
	}
	for _, x := range a {
		for _, y := range b {
			if is(x, y) {
				return true
			}
		}
	}
	return false
}

// apart are what services put between the performers of a track.
var apart = strings.NewReplacer(";", "\n", ", ", "\n", " & ", "\n", " x ", "\n", " X ", "\n", " и ", "\n", " and ", "\n", " feat. ", "\n", " ft. ", "\n", " feat ", "\n")

// performers are everybody s names, and s itself: "Simon & Garfunkel" are
// one.
func performers(s string) []string {
	var out []string
	for _, p := range strings.Split(apart.Replace(s), "\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) > 1 {
		out = append(out, strings.TrimSpace(s))
	}
	return out
}
