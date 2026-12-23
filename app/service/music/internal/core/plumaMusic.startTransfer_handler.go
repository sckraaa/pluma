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
	"context"
	"errors"
	"strings"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/transfer"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

// untitled is the name of a list that has none in its file.
const untitled = "Playlist"

// PlumaMusicStartTransfer moves the list a link leads to, or those of a file,
// into the library of the caller: the lists are kept and their tracks looked
// for beside the requests (package transfer). The answer has every transfer
// of the caller, the new ones first.
// plumaMusic.startTransfer flags:# link:flags.0?string file:flags.1?InputFile = Vector<PlumaMusicTransfer>;
func (c *MusicCore) PlumaMusicStartTransfer(in *mtproto.TLPlumaMusicStartTransfer) (*mtproto.Vector_PlumaMusicTransfer, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	if c.svcCtx.Transfers == nil {
		// Without the open catalog there is nowhere to look.
		return nil, mtproto.ErrMusicUnavailable
	}
	var lists []transfer.List
	switch {
	case in.GetFile() != nil:
		lists, err = c.listsOfFile(in.GetFile())
	case in.GetLink().GetValue() != "":
		lists, err = c.listOfLink(in.GetLink().GetValue())
	default:
		err = mtproto.ErrMusicLinkInvalid
	}
	if err != nil {
		return nil, err
	}
	fresh := make([]musiclibrary.NewTransfer, len(lists))
	for i, l := range lists {
		n := musiclibrary.NewTransfer{Title: title(l.Title), Favorites: l.Favorites, Listed: l.Listed, Source: l.Source, Names: make([]musiclibrary.TransferName, len(l.Tracks))}
		for j, t := range l.Tracks {
			n.Names[j] = musiclibrary.TransferName{Title: t.Title, Artist: t.Artist, Seconds: t.Seconds}
		}
		fresh[i] = n
	}
	if err := c.svcCtx.Library.AddTransfers(c.ctx, me, fresh); errors.Is(err, musiclibrary.ErrTooMany) {
		return nil, mtproto.ErrMusicTransfersTooMuch
	} else if err != nil {
		return nil, c.failLibrary("plumaMusic.startTransfer", err)
	}
	c.svcCtx.Transfers.Wake()
	return c.transfers("plumaMusic.startTransfer", me)
}

// title is a name a playlist may have.
func title(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return untitled
	}
	if r := []rune(s); len(r) > musiclibrary.MaxTitle {
		return strings.TrimSpace(string(r[:musiclibrary.MaxTitle]))
	}
	return s
}

func (c *MusicCore) listOfLink(link string) ([]transfer.List, error) {
	if c.svcCtx.Lists == nil {
		return nil, mtproto.ErrMusicUnavailable
	}
	if len(link) > 1000 {
		return nil, mtproto.ErrMusicLinkInvalid
	}
	l, err := c.svcCtx.Lists.List(c.ctx, link)
	switch {
	case errors.Is(err, clips.ErrGone):
		return nil, mtproto.ErrMusicLinkInvalid
	case err != nil:
		c.Logger.Errorf("plumaMusic.startTransfer: %v", err)
		return nil, mtproto.ErrMusicUnavailable
	case len(l.Tracks) == 0:
		return nil, mtproto.ErrMusicLinkInvalid
	}
	out := transfer.List{Title: l.Title, Listed: l.Total, Source: l.Source}
	for _, t := range l.Tracks[:min(len(l.Tracks), transfer.MaxTracks)] {
		out.Add(t.Title, t.Artist, int(t.Seconds))
	}
	return []transfer.List{out}, nil
}

// filePart is how much of a file is read at a time.
const filePart = 1 << 20

func (c *MusicCore) listsOfFile(file *mtproto.InputFile) ([]transfer.List, error) {
	var data []byte
	for {
		part, err := c.svcCtx.Dfs.DfsReadUploadedFile(c.ctx, &dfs.TLDfsReadUploadedFile{Creator: c.MD.GetPermAuthKeyId(), File: file, Offset: int64(len(data)), Limit: filePart})
		if err != nil {
			c.Logger.Errorf("plumaMusic.startTransfer: the file: %v", err)
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, mtproto.ErrMusicUnavailable
			}
			return nil, mtproto.ErrMusicFileInvalid
		}
		data = append(data, part.GetBytes()...)
		if len(data) > transfer.MaxFile {
			return nil, mtproto.ErrMusicFileInvalid
		}
		if len(part.GetBytes()) < filePart {
			break
		}
	}
	lists, err := transfer.ReadFile(file.GetName(), data)
	if errors.Is(err, transfer.ErrMany) {
		return nil, mtproto.ErrMusicTransfersTooMuch
	}
	if err != nil {
		return nil, mtproto.ErrMusicFileInvalid
	}
	for i := range lists {
		if lists[i].Source != "" {
			// What a file says does not pass for a list read by a link.
			lists[i].Source = "file:" + lists[i].Source
		}
	}
	return lists, nil
}

// transfers are those of user, the newest first.
func (c *MusicCore) transfers(method string, user int64) (*mtproto.Vector_PlumaMusicTransfer, error) {
	list, err := c.svcCtx.Library.Transfers(c.ctx, user)
	if err != nil {
		return nil, c.failLibrary(method, err)
	}
	ids := make([]int64, 0, len(list))
	for _, t := range list {
		if t.PlaylistID != 0 {
			ids = append(ids, t.PlaylistID)
		}
	}
	infos, err := c.svcCtx.Library.Playlists(c.ctx, ids)
	if err != nil {
		return nil, c.failLibrary(method, err)
	}
	// No cover is drawn of a playlist that grows while one looks.
	playlists := map[int64]*mtproto.PlumaMusicPlaylist{}
	for _, p := range c.asTheyAre(user, infos) {
		playlists[p.GetId()] = p
	}
	out := &mtproto.Vector_PlumaMusicTransfer{Datas: make([]*mtproto.PlumaMusicTransfer, 0, len(list))}
	for _, t := range list {
		if !t.Favorites && playlists[t.PlaylistID] == nil {
			continue // its playlist was deleted
		}
		out.Datas = append(out.Datas, mtproto.MakeTLPlumaMusicTransfer(&mtproto.PlumaMusicTransfer{
			Done: t.Done, Favorites: t.Favorites, Id: t.ID, Title: t.Title, Listed: t.Listed, Total: t.Total, Moved: t.Moved, Missing: t.Missing,
			Playlist: playlists[t.PlaylistID],
		}).To_PlumaMusicTransfer())
	}
	return out, nil
}
