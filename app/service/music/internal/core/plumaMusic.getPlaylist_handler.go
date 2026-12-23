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
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

// PlumaMusicGetPlaylist answers a playlist with a page of its tracks to
// anyone who has its access hash. bff adds the owner to users, which the
// hash does not cover: a changed user reaches the clients by updateUser.
// plumaMusic.getPlaylist playlist:InputPlumaMusicPlaylist offset:int limit:int hash:long = plumaMusic.PlaylistFull;
func (c *MusicCore) PlumaMusicGetPlaylist(in *mtproto.TLPlumaMusicGetPlaylist) (*mtproto.PlumaMusic_PlaylistFull, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	if in.GetOffset() < 0 {
		return nil, mtproto.ErrOffsetInvalid
	}
	fail := func(err error) (*mtproto.PlumaMusic_PlaylistFull, error) {
		return nil, c.failLibrary("plumaMusic.getPlaylist", err)
	}
	p, err := c.svcCtx.Library.Playlist(c.ctx, in.GetPlaylist().GetId(), in.GetPlaylist().GetAccessHash())
	if err != nil {
		return fail(err)
	}
	ids, err := c.svcCtx.Library.PlaylistTracks(c.ctx, p.ID, int(in.GetOffset()), pageLimit(in.GetLimit()))
	if err != nil {
		return fail(err)
	}
	tracks, err := c.svcCtx.Registry.Tracks(c.ctx, ids)
	if err != nil {
		return fail(err)
	}
	if in.GetOffset() == 0 && len(tracks) > 0 {
		c.svcCtx.Files.Soon(tracks[0].ID)
	}
	c.ensureCovers(trackCovers(tracks))
	playlists, err := c.playlists(me, []*musiclibrary.PlaylistInfo{p})
	if err != nil {
		return fail(err)
	}
	out := &mtproto.PlumaMusic_PlaylistFull{
		Playlist: playlists[0],
		Count:    p.TracksCount,
		Tracks:   c.tracks(tracks),
	}
	if out.Hash, err = contentHash(out); err != nil {
		return fail(err)
	}
	if in.GetHash() == out.Hash {
		return mtproto.MakeTLPlumaMusicPlaylistFullNotModified(nil).To_PlumaMusic_PlaylistFull(), nil
	}
	return mtproto.MakeTLPlumaMusicPlaylistFull(out).To_PlumaMusic_PlaylistFull(), nil
}
