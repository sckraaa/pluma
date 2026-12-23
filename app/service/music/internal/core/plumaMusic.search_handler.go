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

package core

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/search"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicquery"
)

// PlumaMusicSearch answers a page of what is found by q in the catalog, the
// caller's own library first (task 136, ADR 0077 §5). A page has at most
// limit items of each kind the filter asks for, from the same place of each
// list; the offset is that place. Playlists are those of the caller's
// library: others are opened by who has their access hash and are not
// searched. With the engine down or slow what is known already is found, and
// MUSIC_UNAVAILABLE answers when that is nothing.
// plumaMusic.search q:string filter:PlumaMusicFilter offset:string limit:int = plumaMusic.Items;
func (c *MusicCore) PlumaMusicSearch(in *mtproto.TLPlumaMusicSearch) (*mtproto.PlumaMusic_Items, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	kind, err := filterKind(in.GetFilter())
	if err != nil {
		return nil, err
	}
	from, err := searchOffset(in.GetOffset())
	if err != nil {
		return nil, err
	}
	found, err := c.search(me, in.GetQ(), kind)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.search", err)
	}
	var (
		page  []musiclibrary.Entry
		count int
		next  string
		to    = from + pageLimit(in.GetLimit())
	)
	for k, ids := range found {
		count += len(ids)
		for _, id := range ids[min(from, len(ids)):min(to, len(ids))] {
			page = append(page, musiclibrary.Entry{Kind: k, ID: id})
		}
		if to < len(ids) {
			next = strconv.Itoa(to)
		}
	}
	if from == 0 {
		// Whoever looks for a song most often plays the first.
		tracks := found[musiclibrary.Track]
		c.svcCtx.Files.Soon(tracks[:min(len(tracks), 1)]...)
	}
	out, err := c.items(me, page, int32(count), next)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.search", err)
	}
	return out, nil
}

// search returns the ids found of kind, 0 for every kind, the best first.
func (c *MusicCore) search(user int64, query string, kind musiclibrary.Kind) (map[musiclibrary.Kind][]int64, error) {
	out := map[musiclibrary.Kind][]int64{}
	if kind == 0 || kind == musiclibrary.Playlist {
		playlists, err := c.searchPlaylists(user, query)
		if err != nil {
			return nil, err
		}
		out[musiclibrary.Playlist] = playlists
		if kind != 0 {
			return out, nil
		}
	}
	found, err := c.svcCtx.Search.Find(c.ctx, query)
	if errors.Is(err, registry.ErrUnavailable) && len(out[musiclibrary.Playlist]) > 0 {
		c.Logger.Infof("plumaMusic.search: the playlists alone: %v", err)
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	own, err := c.svcCtx.Search.Own(c.ctx, user, query)
	if err != nil {
		return nil, err
	}
	tracks, albums, artists, err := c.svcCtx.Library.IDs(c.ctx, user)
	if err != nil {
		return nil, err
	}
	out[musiclibrary.Track] = search.Before(own.Tracks, found.Tracks, tracks)
	out[musiclibrary.Album] = search.Before(own.Albums, found.Albums, albums)
	out[musiclibrary.Artist] = search.Before(own.Artists, found.Artists, artists)
	if kind != 0 {
		return map[musiclibrary.Kind][]int64{kind: out[kind]}, nil
	}
	return out, nil
}

// searchPlaylists returns the playlists of the user's library whose titles
// have the words of a variant of query: those that start with it first, then
// the last saved.
func (c *MusicCore) searchPlaylists(user int64, query string) ([]int64, error) {
	variants := musicquery.Variants(query)
	if len(variants) == 0 {
		return nil, nil
	}
	titles, err := c.svcCtx.Library.PlaylistTitles(c.ctx, user)
	if err != nil {
		return nil, err
	}
	var starting, others []int64
	for _, p := range titles {
		key := musicquery.SearchKey(p.Title)
		switch {
		case slices.ContainsFunc(variants, func(v musicquery.Variant) bool {
			return strings.HasPrefix(key, musicquery.SearchKey(v.Text))
		}):
			starting = append(starting, p.ID)
		case slices.ContainsFunc(variants, func(v musicquery.Variant) bool {
			return musicquery.Named(key, musicquery.KeyWords(v.Text))
		}):
			others = append(others, p.ID)
		}
	}
	return append(starting, others...), nil
}

// searchOffset reads the offset of search, empty for the first page.
func searchOffset(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n <= 0 || n > math.MaxInt32-MaxPage {
		return 0, mtproto.ErrOffsetInvalid
	}
	return int(n), nil
}
