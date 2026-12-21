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
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
)

// PlumaMusicGetArtist
// plumaMusic.getArtist id:long = plumaMusic.ArtistFull;
func (c *MusicCore) PlumaMusicGetArtist(in *mtproto.TLPlumaMusicGetArtist) (*mtproto.PlumaMusic_ArtistFull, error) {
	if in.GetId() <= 0 {
		return nil, mtproto.ErrMusicArtistInvalid
	}
	artist, top, albums, err := c.svcCtx.Registry.ArtistFull(c.ctx, in.GetId())
	if err != nil {
		return nil, c.fail("plumaMusic.getArtist", err)
	}
	if artist == nil {
		return nil, mtproto.ErrMusicArtistInvalid
	}
	covers := append([]*registry.Cover{artist.Cover}, trackCovers(top)...)
	for _, a := range albums {
		covers = append(covers, a.Cover)
	}
	c.ensureCovers(covers)
	out := &mtproto.PlumaMusic_ArtistFull{
		Artist:    c.artist(artist),
		TopTracks: c.tracks(top),
		Albums:    make([]*mtproto.PlumaMusicAlbum, 0, len(albums)),
	}
	for _, a := range albums {
		out.Albums = append(out.Albums, c.album(a))
	}
	return mtproto.MakeTLPlumaMusicArtistFull(out).To_PlumaMusic_ArtistFull(), nil
}
