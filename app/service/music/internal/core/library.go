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
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// MaxPage is the most items one page of a library, a playlist or the
// history holds, and what a request without a limit gets.
const MaxPage = 100

func pageLimit(limit int32) int {
	if limit <= 0 || limit > MaxPage {
		return MaxPage
	}
	return int(limit)
}

// user returns the id of the caller: the library is somebody's.
func (c *MusicCore) user() (int64, error) {
	id := c.MD.GetUserId()
	if id == 0 {
		c.Logger.Errorf("music: a request for a library without a user")
		return 0, mtproto.ErrInternalServerError
	}
	return id, nil
}

// failLibrary answers an error of the library.
func (c *MusicCore) failLibrary(method string, err error) error {
	for _, e := range []struct{ is, answer error }{
		{musiclibrary.ErrNotFound, mtproto.ErrMusicTrackInvalid},
		{musiclibrary.ErrPlaylist, mtproto.ErrMusicPlaylistInvalid},
		{musiclibrary.ErrTitle, mtproto.ErrTitleInvalid},
		{musiclibrary.ErrAbout, mtproto.ErrAboutTooLong},
		{musiclibrary.ErrTooMany, mtproto.ErrLimitInvalid},
		{musiclibrary.ErrTransfer, mtproto.ErrInputRequestInvalid},
	} {
		if errors.Is(err, e.is) {
			return e.answer
		}
	}
	return c.fail(method, err)
}

// contentHash is the hash of an answer, which a client sends back to learn
// whether the answer is still the same: of everything in it, so that a new
// title, a cover that has come or a track that is no longer available
// changes it as a new item does. The clients keep it and do not count it
// themselves. It is never 0, which is a client without an answer.
func contentHash(m proto.Message) (int64, error) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		return 0, fmt.Errorf("music: the hash of an answer: %w", err)
	}
	sum := sha256.Sum256(b)
	return int64(binary.LittleEndian.Uint64(sum[:8])>>1) | 1, nil
}

// items builds the answer with the items of a list in their order; next is
// the offset of the page after it, empty for the last one.
func (c *MusicCore) items(viewer int64, entries []musiclibrary.Entry, count int32, next string) (*mtproto.PlumaMusic_Items, error) {
	return c.itemsWaiting(viewer, entries, count, next, c.svcCtx.Config.CoverWait)
}

// itemsNow is items without the covers that are not stored yet: they are
// fetched for the next answer.
func (c *MusicCore) itemsNow(viewer int64, entries []musiclibrary.Entry, count int32, next string) (*mtproto.PlumaMusic_Items, error) {
	return c.itemsWaiting(viewer, entries, count, next, 0)
}

func (c *MusicCore) itemsWaiting(viewer int64, entries []musiclibrary.Entry, count int32, next string, wait time.Duration) (*mtproto.PlumaMusic_Items, error) {
	ids := map[musiclibrary.Kind][]int64{}
	for _, e := range entries {
		ids[e.Kind] = append(ids[e.Kind], e.ID)
	}
	tracks, err := c.svcCtx.Registry.Tracks(c.ctx, ids[musiclibrary.Track])
	if err != nil {
		return nil, err
	}
	albums, err := c.svcCtx.Registry.Albums(c.ctx, ids[musiclibrary.Album])
	if err != nil {
		return nil, err
	}
	artists, err := c.svcCtx.Registry.Artists(c.ctx, ids[musiclibrary.Artist])
	if err != nil {
		return nil, err
	}
	playlists, err := c.svcCtx.Library.Playlists(c.ctx, ids[musiclibrary.Playlist])
	if err != nil {
		return nil, err
	}
	covers := trackCovers(tracks)
	for _, a := range albums {
		covers = append(covers, a.Cover)
	}
	for _, a := range artists {
		covers = append(covers, a.Cover)
	}
	c.svcCtx.Registry.EnsureCovers(c.ctx, covers, wait)

	out := &mtproto.PlumaMusic_Items{
		Count:   count,
		Tracks:  c.tracks(tracks),
		Albums:  make([]*mtproto.PlumaMusicAlbum, 0, len(albums)),
		Artists: make([]*mtproto.PlumaMusicArtist, 0, len(artists)),
	}
	for _, a := range albums {
		out.Albums = append(out.Albums, c.album(a))
	}
	for _, a := range artists {
		out.Artists = append(out.Artists, c.artist(a))
	}
	if out.Playlists, err = c.playlists(viewer, playlists); err != nil {
		return nil, err
	}
	if next != "" {
		out.NextOffset = wrapperspb.String(next)
	}
	if out.Hash, err = contentHash(out); err != nil {
		return nil, err
	}
	return mtproto.MakeTLPlumaMusicItems(out).To_PlumaMusic_Items(), nil
}

// playlists are the playlists as viewer sees them, with their own covers:
// those their owners set or those drawn of their tracks (covers.go).
func (c *MusicCore) playlists(viewer int64, list []*musiclibrary.PlaylistInfo) ([]*mtproto.PlumaMusicPlaylist, error) {
	c.drawCovers(list)
	return c.asTheyAre(viewer, list), nil
}

// asTheyAre are the playlists with the covers they have now, drawn of the
// tracks they had once.
func (c *MusicCore) asTheyAre(viewer int64, list []*musiclibrary.PlaylistInfo) []*mtproto.PlumaMusicPlaylist {
	out := make([]*mtproto.PlumaMusicPlaylist, 0, len(list))
	for _, p := range list {
		m := &mtproto.PlumaMusicPlaylist{
			Creator:     p.OwnerID == viewer,
			OwnCover:    p.OwnCover,
			Id:          p.ID,
			AccessHash:  p.AccessHash,
			OwnerId:     p.OwnerID,
			Title:       p.Title,
			Cover:       c.stored(p.Cover),
			TracksCount: p.TracksCount,
			Duration:    p.Duration,
			Date:        int32(p.CreatedAt / 1000),
		}
		if p.About != "" {
			m.About = wrapperspb.String(p.About)
		}
		out = append(out, mtproto.MakeTLPlumaMusicPlaylist(m).To_PlumaMusicPlaylist())
	}
	return out
}

// playlist answers the playlist of id, which was just written.
func (c *MusicCore) playlist(viewer, id int64) (*mtproto.PlumaMusicPlaylist, error) {
	list, err := c.svcCtx.Library.Playlists(c.ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	out, err := c.playlists(viewer, list)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, musiclibrary.ErrPlaylist // deleted meanwhile
	}
	return out[0], nil
}

// filterKind is the kind of items a filter asks for, 0 for all.
func filterKind(f *mtproto.PlumaMusicFilter) (musiclibrary.Kind, error) {
	switch f.GetPredicateName() {
	case mtproto.Predicate_plumaMusicFilterAll:
		return 0, nil
	case mtproto.Predicate_plumaMusicFilterTracks:
		return musiclibrary.Track, nil
	case mtproto.Predicate_plumaMusicFilterAlbums:
		return musiclibrary.Album, nil
	case mtproto.Predicate_plumaMusicFilterArtists:
		return musiclibrary.Artist, nil
	case mtproto.Predicate_plumaMusicFilterPlaylists:
		return musiclibrary.Playlist, nil
	}
	return 0, mtproto.ErrInputRequestInvalid
}

// libraryOffset reads the offset of getLibrary, empty for the first page.
func libraryOffset(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, mtproto.ErrOffsetInvalid
	}
	return n, nil
}

// historyOffset reads the offset of getHistory, empty for the first page.
func historyOffset(s string) (musiclibrary.HistoryOffset, error) {
	var o musiclibrary.HistoryOffset
	if s == "" {
		return o, nil
	}
	at, id, ok := strings.Cut(s, "_")
	if !ok {
		return o, mtproto.ErrOffsetInvalid
	}
	var errAt, errID error
	o.StartedAt, errAt = strconv.ParseInt(at, 10, 64)
	o.TrackID, errID = strconv.ParseInt(id, 10, 64)
	if errAt != nil || errID != nil || o.StartedAt <= 0 || o.TrackID <= 0 {
		return o, mtproto.ErrOffsetInvalid
	}
	return o, nil
}

func formatHistoryOffset(o musiclibrary.HistoryOffset) string {
	if o == (musiclibrary.HistoryOffset{}) {
		return ""
	}
	return strconv.FormatInt(o.StartedAt, 10) + "_" + strconv.FormatInt(o.TrackID, 10)
}
