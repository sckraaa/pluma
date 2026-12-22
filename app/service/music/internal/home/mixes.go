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
	"cmp"
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// mixSize and genreSize are how many tracks a mix and a mix of a genre
	// have at most: every one of them is in the answer of plumaMusic.getHome.
	// mixMin is the fewest: a shorter one is no mix.
	mixSize   = 30
	genreSize = 20
	mixMin    = 8
	// genreMixes is how many mixes of genres a user has at most, genreMin
	// how many tracks of a genre the user must have for one.
	genreMixes = 6
	genreMin   = 5
	// recallAfter is how long a track was not listened to for "Recall",
	// tasteFor how long a play counts as the taste of now.
	recallAfter = 30 * 24 * time.Hour
	tasteFor    = 60 * 24 * time.Hour
	// deeperSeeds is how many tracks of the user "Deeper" starts from.
	deeperSeeds = 4
	// newArtists bounds the artists of each kind, listened to and saved,
	// whose new releases are looked for, newPerArtist the albums of each,
	// newAlbums the albums of the section, newMixAlbums those the mix takes
	// tracks of.
	newArtists   = 15
	newPerArtist = 2
	newAlbums    = 20
	newMixAlbums = 12
	// readTracks bounds the tracks of a history, a library and playlists
	// that are looked at, tasteTracks those whose genres are.
	readTracks  = 5000
	tasteTracks = 300
	// albumReads bounds the albums read from the engine for their genres at
	// one time; the others wait for the next day.
	albumReads = 25
	// retryAfter is when lists the engine did not answer for, or a user with
	// too little for any, are looked at again.
	retryAfter = time.Hour
)

// asker asks the engine for the lists of one user and gives up when it does
// not answer: three failures in a row and a ping that fails too. A failure
// alone is an item the engine forgot, which is passed over.
type asker struct {
	h     *Home
	fails int
	down  bool
}

const askerFails = 3

// failed takes the error of a call; it returns one that is not of the
// engine.
func (a *asker) failed(ctx context.Context, err error) error {
	if err == nil {
		a.fails = 0
		return nil
	}
	if !errors.Is(err, registry.ErrUnavailable) {
		return err
	}
	if a.fails++; a.fails >= askerFails {
		if a.h.engine.Ping(ctx) != nil {
			a.down = true
		}
		a.fails = 0
	}
	return nil
}

func (a *asker) like(ctx context.Context, n *registry.Name) ([]song, error) {
	if a.down {
		return nil, nil
	}
	list, err := a.h.like(ctx, n)
	return list, a.failed(ctx, err)
}

func (a *asker) album(ctx context.Context, id int64) (*registry.Album, []*registry.Track, error) {
	if a.down {
		return nil, nil, nil
	}
	al, tracks, err := a.h.registry.AlbumFull(ctx, id)
	return al, tracks, a.failed(ctx, err)
}

func (a *asker) artistAlbums(ctx context.Context, id int64) ([]*registry.Album, error) {
	if a.down {
		return nil, nil
	}
	_, _, albums, err := a.h.registry.ArtistFull(ctx, id)
	return albums, a.failed(ctx, err)
}

// taste is what a user has: the library, the playlists and the history.
type taste struct {
	played []musiclibrary.PlayedTrack // the last played first
	saved  []int64                    // the last saved first
	names  map[int64]*registry.Name
	// known are the keys of all of it, which a list of new songs leaves out.
	known        map[string]bool
	savedArtists []int64
	// ranked are the tracks the user listens to and saved, the closest to
	// the taste of now first, score by the id.
	ranked []int64
	score  map[int64]float64
}

func (h *Home) readTaste(ctx context.Context, user int64) (*taste, error) {
	t := &taste{known: map[string]bool{}, score: map[int64]float64{}}
	var err error
	if t.played, err = h.library.PlayedTracks(ctx, user, readTracks); err != nil {
		return nil, err
	}
	if t.saved, _, t.savedArtists, err = h.library.IDs(ctx, user); err != nil {
		return nil, err
	}
	t.saved = t.saved[:min(len(t.saved), readTracks)]
	listed, err := h.library.OwnPlaylistTracks(ctx, user, readTracks)
	if err != nil {
		return nil, err
	}
	ids := append(slices.Clone(t.saved), listed...)
	for _, p := range t.played {
		ids = append(ids, p.TrackID)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if t.names, err = h.registry.Names(ctx, ids); err != nil {
		return nil, err
	}
	for _, n := range t.names {
		t.known[song{title: n.Title, performer: n.Performer}.key()] = true
	}
	add := func(id int64, points float64) {
		if n := t.names[id]; n == nil || n.Unavailable {
			return
		}
		if _, ok := t.score[id]; !ok {
			t.ranked = append(t.ranked, id)
		}
		t.score[id] += points
	}
	now := h.now()
	for _, p := range t.played {
		points := float64(p.Plays)
		if now.Sub(p.LastAt) > tasteFor {
			points /= 4 // liked once
		}
		add(p.TrackID, points)
	}
	for i, id := range t.saved {
		// A saved track weighs as some plays, the last saved ones more.
		add(id, 1+2*float64(len(t.saved)-i)/float64(len(t.saved)))
	}
	slices.SortStableFunc(t.ranked, func(a, b int64) int { return cmp.Compare(t.score[b], t.score[a]) })
	return t, nil
}

func (t *taste) songs(ids []int64) []song { return namedSongs(ids, t.names) }

// makeFor makes the personal lists of a user and keeps them; false when the
// engine did not answer: the lists it is needed for then stay as they were,
// and are due soon again.
func (h *Home) makeFor(ctx context.Context, user int64) (bool, error) {
	p := musiclibrary.PersonalLists{ReadAt: h.now()}
	t, err := h.readTaste(ctx, user)
	if err != nil {
		return false, err
	}
	// Another order every day, the same one if the day's lists are made
	// again.
	random := rand.New(rand.NewPCG(uint64(user), uint64(p.ReadAt.Unix()/86400))) //nolint:gosec // an order of songs, not a secret
	ask := &asker{h: h}
	add := func(name string, ids []int64) {
		if len(ids) > 0 {
			p.Lists = append(p.Lists, musiclibrary.List{Name: name, Items: ids})
		}
	}

	add(KindMixRecall, songIDs(h.recall(t, random)))
	deeper, err := h.deeper(ctx, ask, t, random)
	if err != nil {
		return false, err
	}
	add(KindMixDeeper, songIDs(deeper))
	albums, news, err := h.newReleases(ctx, ask, user, t)
	if err != nil {
		return false, err
	}
	add(KindNewAlbums, albums)
	add(KindMixNew, songIDs(news))
	genres, err := h.genreMixes(ctx, ask, t, random)
	if err != nil {
		return false, err
	}
	for _, g := range genres {
		add(KindMixGenre+g.genre, songIDs(g.songs))
	}

	p.Next = p.ReadAt.Add(chartEvery)
	if len(p.Lists) == 0 {
		p.Next = p.ReadAt.Add(retryAfter)
	}
	if ask.down {
		// What was made without the engine, or before it went, is not what
		// the lists would be: only "Recall" needs nothing of it.
		p.Next = p.ReadAt.Add(retryAfter)
		p.Lists = slices.DeleteFunc(p.Lists, func(l musiclibrary.List) bool { return l.Name != KindMixRecall })
		before, err := h.library.Lists(ctx, musiclibrary.Personal, user)
		if err != nil {
			return false, err
		}
		for name := range before {
			if name != KindMixRecall {
				p.Keep = append(p.Keep, name)
			}
		}
		logx.WithContext(ctx).Infof("music: personal lists: the engine does not answer, the last ones stay")
	}
	if err := h.library.SavePersonalLists(ctx, user, p); err != nil {
		return false, err
	}
	for _, l := range p.Lists {
		if l.Name == KindNewAlbums {
			err = h.storeAlbumCovers(ctx, l.Items)
		} else {
			err = h.storeCovers(ctx, l.Items)
		}
		if err != nil {
			return false, err
		}
	}
	return !ask.down, nil
}

func (h *Home) storeAlbumCovers(ctx context.Context, ids []int64) error {
	albums, err := h.registry.Albums(ctx, ids)
	if err != nil {
		return err
	}
	covers := make([]*registry.Cover, 0, len(albums))
	for _, a := range albums {
		covers = append(covers, a.Cover)
	}
	h.ensureCovers(ctx, covers)
	return nil
}

// recall is "Recall": what the user listened to more than once, or saved,
// and has not for a while.
func (h *Home) recall(t *taste, random *rand.Rand) []song {
	saved := make(map[int64]bool, len(t.saved))
	for _, id := range t.saved {
		saved[id] = true
	}
	var ids []int64
	for _, p := range t.played {
		if h.now().Sub(p.LastAt) >= recallAfter && (p.Plays > 1 || saved[p.TrackID]) {
			ids = append(ids, p.TrackID)
		}
	}
	shuffle(random, ids)
	return enough(arrange(t.songs(ids), arrangement{limit: mixSize, perAct: 4}), mixMin)
}

// deeper is "Deeper": songs the user does not have, like those listened to
// most lately.
func (h *Home) deeper(ctx context.Context, ask *asker, t *taste, random *rand.Rand) ([]song, error) {
	seeds := slices.Clone(t.ranked[:min(len(t.ranked), 5*deeperSeeds)])
	shuffle(random, seeds)
	acts := map[string]bool{}
	var lists [][]song
	for _, id := range seeds {
		if len(acts) == deeperSeeds {
			break
		}
		n := t.names[id]
		if act := lead(n.Performer); !acts[act] {
			acts[act] = true
			list, err := ask.like(ctx, n)
			if err != nil {
				return nil, err
			}
			lists = append(lists, list)
		}
	}
	return enough(arrange(interleave(lists...), arrangement{limit: mixSize, perAct: 2, known: t.known}), mixMin), nil
}

// newReleases are the albums of this year of the artists the user listens to
// and saved, and "New releases", the first songs of them. The catalog dates
// an album by its year alone: at the start of a year those of the last one
// are new too.
func (h *Home) newReleases(ctx context.Context, ask *asker, user int64, t *taste) ([]int64, []song, error) {
	now := h.now()
	artists, err := h.library.TopArtists(ctx, user, now.Add(-3*tasteFor), newArtists)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range t.savedArtists[:min(len(t.savedArtists), newArtists)] {
		if !slices.Contains(artists, id) {
			artists = append(artists, id)
		}
	}
	from, to := now.AddDate(0, -2, 0).Year(), now.Year()
	var lists [][]int64
	for _, id := range artists {
		albums, err := ask.artistAlbums(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		var list []int64
		for _, a := range albums { // the newest first
			if int(a.Year) >= from && int(a.Year) <= to && !reissue(a.Title) && len(list) < newPerArtist {
				list = append(list, a.ID)
			}
		}
		lists = append(lists, list)
	}
	var albums []int64
	for _, id := range interleave(lists...) {
		if !slices.Contains(albums, id) && len(albums) < newAlbums {
			albums = append(albums, id)
		}
	}
	var tracks [][]song
	for _, id := range albums[:min(len(albums), newMixAlbums)] {
		_, list, err := ask.album(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		var songs []song
		for _, tr := range list {
			if !tr.Unavailable && len(songs) < 3 {
				songs = append(songs, song{id: tr.ID, title: tr.Title, performer: tr.Performer})
			}
		}
		tracks = append(tracks, songs)
	}
	return albums, enough(arrange(interleave(tracks...), arrangement{limit: mixSize, perAct: 4, known: t.known}), mixMin), nil
}

// genreMix is the mix of a genre of Genres.
type genreMix struct {
	genre string
	songs []song
}

// genreMixes are the mixes of the genres the user has most of: the user's
// own songs of the genre with new ones like them in between.
func (h *Home) genreMixes(ctx context.Context, ask *asker, t *taste, random *rand.Rand) ([]genreMix, error) {
	ids := t.ranked[:min(len(t.ranked), tasteTracks)]
	if err := h.readGenres(ctx, ask, t, ids); err != nil {
		return nil, err
	}
	own := map[string][]int64{}
	points := map[string]float64{}
	for _, id := range ids {
		if g := genreOf(t.names[id].Genre); g != "" {
			own[g] = append(own[g], id)
			points[g] += t.score[id]
		}
	}
	var genres []string
	for g, list := range own {
		if len(list) >= genreMin {
			genres = append(genres, g)
		}
	}
	slices.SortFunc(genres, func(a, b string) int { return cmp.Or(cmp.Compare(points[b], points[a]), strings.Compare(a, b)) })
	var out []genreMix
	for _, g := range genres[:min(len(genres), genreMixes)] {
		list := own[g]
		shuffle(random, list)
		similar, err := ask.like(ctx, t.names[list[0]])
		if err != nil {
			return nil, err
		}
		similar = slices.DeleteFunc(similar, func(s song) bool { return t.known[s.key()] })
		songs := arrange(interleave(t.songs(list), similar), arrangement{limit: genreSize, perAct: 3})
		if songs = enough(songs, mixMin); songs != nil {
			out = append(out, genreMix{genre: g, songs: songs})
		}
	}
	return out, nil
}

// readGenres reads the albums of the tracks of ids that were not read yet,
// albumReads at most: the engine names the genre of a song by its album
// alone.
func (h *Home) readGenres(ctx context.Context, ask *asker, t *taste, ids []int64) error {
	read := map[int64]bool{}
	for _, id := range ids {
		n := t.names[id]
		if n.AlbumID == 0 || n.AlbumRead || read[n.AlbumID] {
			continue
		}
		if len(read) == albumReads || ask.down {
			break
		}
		read[n.AlbumID] = true
		if _, _, err := ask.album(ctx, n.AlbumID); err != nil {
			return err
		}
	}
	if len(read) == 0 {
		return nil
	}
	names, err := h.registry.Names(ctx, ids)
	if err != nil {
		return err
	}
	for id, n := range names {
		t.names[id] = n
	}
	return nil
}

func shuffle(random *rand.Rand, ids []int64) {
	random.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
}

// enough is list, or nothing when it is shorter than least.
func enough(list []song, least int) []song {
	if len(list) < least {
		return nil
	}
	return list
}
