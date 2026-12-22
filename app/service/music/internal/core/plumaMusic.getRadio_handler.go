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

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/home"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// playlistSeedBase is where the seeds of playlists begin (radioSeed).
const playlistSeedBase = 1_000_000_000_000

// radioSeed reads what a radio starts from out of the track_id of
// plumaMusic.getRadio, the one number the method has: a track by its id, an
// artist by -id, a playlist by -(1000000000000 + id). It is how the Bot API
// puts users, groups and channels in one number (core.telegram.org/api/
// bots/ids).
func radioSeed(n int64) (home.SeedKind, int64, bool) {
	switch {
	case n > 0:
		return home.SeedTrack, n, true
	case n < -playlistSeedBase:
		return home.SeedPlaylist, -(n + playlistSeedBase), true
	case n < 0 && n > -playlistSeedBase:
		return home.SeedArtist, -n, true
	}
	return 0, 0, false
}

// PlumaMusicGetRadio answers tracks to play after a track, an artist or a
// playlist of the caller's library (radioSeed), without the seed. To go on,
// a client asks again from the last track.
// plumaMusic.getRadio track_id:long limit:int = plumaMusic.Items;
func (c *MusicCore) PlumaMusicGetRadio(in *mtproto.TLPlumaMusicGetRadio) (*mtproto.PlumaMusic_Items, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	kind, id, ok := radioSeed(in.GetTrackId())
	if !ok {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	tracks, err := c.svcCtx.Home.Radio(c.ctx, me, kind, id, int(in.GetLimit()))
	switch {
	case errors.Is(err, home.ErrNotFound) && kind == home.SeedArtist:
		return nil, mtproto.ErrMusicArtistInvalid
	case errors.Is(err, home.ErrNotFound) && kind == home.SeedPlaylist:
		return nil, mtproto.ErrMusicPlaylistInvalid
	case errors.Is(err, home.ErrNotFound):
		return nil, mtproto.ErrMusicTrackInvalid
	case err != nil:
		return nil, c.fail("plumaMusic.getRadio", err)
	}
	out, err := c.trackItems(tracks, int32(len(tracks)), "")
	if err != nil {
		return nil, c.fail("plumaMusic.getRadio", err)
	}
	return out, nil
}

// trackItems builds an answer of tracks alone; next is the offset of the
// page after it, empty for the last one.
func (c *MusicCore) trackItems(tracks []*registry.Track, count int32, next string) (*mtproto.PlumaMusic_Items, error) {
	c.ensureCovers(trackCovers(tracks))
	out := &mtproto.PlumaMusic_Items{Count: count, Tracks: c.tracks(tracks)}
	if next != "" {
		out.NextOffset = wrapperspb.String(next)
	}
	var err error
	if out.Hash, err = contentHash(out); err != nil {
		return nil, err
	}
	return mtproto.MakeTLPlumaMusicItems(out).To_PlumaMusic_Items(), nil
}
