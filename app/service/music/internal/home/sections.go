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
	"context"
	"slices"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

// The kinds of the sections of the home screen (plumaMusicSection.kind), in
// the order they are shown. The clients title a section by its kind, in the
// language of the user, with their key PlumaMusicHome… of the kind
// (pkg/langpack own.json); a kind they do not know they leave out.
const (
	// KindMixDeeper, KindMixRecall, KindMixNew and KindMixGenre (with a
	// genre of Genres after it) are mixes: tracks to play in a row.
	KindMixDeeper = "mix_deeper"
	KindMixRecall = "mix_recall"
	KindMixNew    = "mix_new"
	KindMixGenre  = "mix_genre_"
	// KindRecent is what was listened to last: albums, and the tracks of no
	// album.
	KindRecent = "recent"
	// KindStations are artists each played as a radio (plumaMusic.getRadio
	// of the artist).
	KindStations  = "stations"
	KindNewAlbums = "new_albums"
	KindArtists   = "artists"
	// KindChart, with cis, world or pluma after it, is the head of a chart.
	KindChart = "chart_"
)

const (
	recentItems    = 20
	recentTracks   = 100
	stationArtists = 10
	artistItems    = 20
	// chartHead is how many places of a chart are on the home screen: three
	// columns of four (music-prototype App/Home.swift).
	chartHead = 12
	// artistsFor is the time whose plays choose the artists.
	artistsFor = 180 * 24 * time.Hour
)

// Kinds returns every kind a section may have.
func Kinds() []string {
	out := []string{KindMixDeeper, KindMixRecall, KindMixNew, KindRecent}
	for _, g := range Genres {
		out = append(out, KindMixGenre+g)
	}
	out = append(out, KindStations, KindNewAlbums, KindArtists)
	for _, c := range chartNames {
		out = append(out, KindChart+c)
	}
	return out
}

var chartNames = []string{ChartCIS, ChartWorld, ChartPluma}

// Section is a part of the home screen; it has at least one item.
type Section struct {
	Kind    string
	Tracks  []*registry.Track
	Albums  []*registry.Album
	Artists []*registry.Artist
}

// outline is a section by the ids of its items.
type outline struct {
	kind                    string
	tracks, albums, artists []int64
}

// Sections returns the home screen of userID from MySQL alone. A section
// without content is left out: a new listener has the charts, and as they
// listen the rest comes.
func (h *Home) Sections(ctx context.Context, userID int64) ([]Section, error) {
	personal, err := h.library.Lists(ctx, musiclibrary.Personal, userID)
	if err != nil {
		return nil, err
	}
	charts, err := h.library.Lists(ctx, musiclibrary.Chart, 0)
	if err != nil {
		return nil, err
	}
	recent, err := h.recent(ctx, userID)
	if err != nil {
		return nil, err
	}
	heard, err := h.library.TopArtists(ctx, userID, h.now().Add(-artistsFor), artistItems)
	if err != nil {
		return nil, err
	}
	_, _, artists, err := h.library.IDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	artists = artists[:min(len(artists), artistItems)]
	stations := heard
	if len(stations) == 0 {
		stations = artists
	}
	for _, id := range heard {
		if len(artists) < artistItems && !slices.Contains(artists, id) {
			artists = append(artists, id)
		}
	}

	items := func(lists map[string]*musiclibrary.List, name string) []int64 {
		if l := lists[name]; l != nil {
			return l.Items
		}
		return nil
	}
	outlines := []outline{
		{kind: KindMixDeeper, tracks: items(personal, KindMixDeeper)},
		{kind: KindMixRecall, tracks: items(personal, KindMixRecall)},
		{kind: KindMixNew, tracks: items(personal, KindMixNew)},
		recent,
	}
	var genres []string
	for name := range personal {
		if strings.HasPrefix(name, KindMixGenre) {
			genres = append(genres, name)
		}
	}
	slices.Sort(genres)
	for _, name := range genres {
		outlines = append(outlines, outline{kind: name, tracks: items(personal, name)})
	}
	outlines = append(outlines,
		outline{kind: KindStations, artists: stations[:min(len(stations), stationArtists)]},
		outline{kind: KindNewAlbums, albums: items(personal, KindNewAlbums)},
		outline{kind: KindArtists, artists: artists},
	)
	for _, name := range chartNames {
		ids := items(charts, name)
		outlines = append(outlines, outline{kind: KindChart + name, tracks: ids[:min(len(ids), chartHead)]})
	}
	return h.fill(ctx, outlines)
}

// recent are the albums of the last tracks listened to and the tracks of no
// album, the last first.
func (h *Home) recent(ctx context.Context, userID int64) (outline, error) {
	o := outline{kind: KindRecent}
	played, err := h.library.PlayedTracks(ctx, userID, recentTracks)
	if err != nil {
		return o, err
	}
	ids := make([]int64, 0, len(played))
	for _, p := range played {
		ids = append(ids, p.TrackID)
	}
	names, err := h.registry.Names(ctx, ids)
	if err != nil {
		return o, err
	}
	for _, id := range ids {
		n := names[id]
		switch {
		case n == nil || len(o.albums)+len(o.tracks) == recentItems:
		case n.AlbumID == 0:
			o.tracks = append(o.tracks, id)
		case !slices.Contains(o.albums, n.AlbumID):
			o.albums = append(o.albums, n.AlbumID)
		}
	}
	return o, nil
}

// fill reads the items of the outlines, each once, and leaves out the
// sections without any.
func (h *Home) fill(ctx context.Context, outlines []outline) ([]Section, error) {
	var tracks, albums, artists []int64
	for _, o := range outlines {
		tracks = append(tracks, o.tracks...)
		albums = append(albums, o.albums...)
		artists = append(artists, o.artists...)
	}
	trackByID, err := byID(ctx, h.registry.Tracks, tracks, func(t *registry.Track) int64 { return t.ID })
	if err != nil {
		return nil, err
	}
	albumByID, err := byID(ctx, h.registry.Albums, albums, func(a *registry.Album) int64 { return a.ID })
	if err != nil {
		return nil, err
	}
	artistByID, err := byID(ctx, h.registry.Artists, artists, func(a *registry.Artist) int64 { return a.ID })
	if err != nil {
		return nil, err
	}
	var out []Section
	for _, o := range outlines {
		s := Section{Kind: o.kind, Tracks: pick(trackByID, o.tracks), Albums: pick(albumByID, o.albums), Artists: pick(artistByID, o.artists)}
		if len(s.Tracks)+len(s.Albums)+len(s.Artists) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

func byID[T any](ctx context.Context, read func(context.Context, []int64) ([]*T, error), ids []int64, id func(*T) int64) (map[int64]*T, error) {
	list, err := read(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]*T, len(list))
	for _, v := range list {
		out[id(v)] = v
	}
	return out, nil
}

func pick[T any](from map[int64]*T, ids []int64) []*T {
	var out []*T
	for _, id := range ids {
		if v, ok := from[id]; ok {
			out = append(out, v)
		}
	}
	return out
}

// Chart returns a part of a chart, at most limit tracks from the place
// offset on, and how many places the chart has: none while it was not made.
func (h *Home) Chart(ctx context.Context, name string, offset, limit int) ([]*registry.Track, int, error) {
	charts, err := h.library.Lists(ctx, musiclibrary.Chart, 0)
	if err != nil {
		return nil, 0, err
	}
	l := charts[name]
	if l == nil || offset >= len(l.Items) {
		count := 0
		if l != nil {
			count = len(l.Items)
		}
		return nil, count, nil
	}
	tracks, err := h.registry.Tracks(ctx, l.Items[offset:min(offset+limit, len(l.Items))])
	return tracks, len(l.Items), err
}
