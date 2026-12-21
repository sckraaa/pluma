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
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

// PlumaMusicSaveToLibrary puts an item into the caller's library or takes
// it out. Doing it again changes nothing and is no error. The caller's own
// playlists are in the library while they exist: taking one out is
// MUSIC_PLAYLIST_INVALID.
// plumaMusic.saveToLibrary flags:# unsave:flags.0?true item:InputPlumaMusicItem = Bool;
func (c *MusicCore) PlumaMusicSaveToLibrary(in *mtproto.TLPlumaMusicSaveToLibrary) (*mtproto.Bool, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	var (
		kind    musiclibrary.Kind
		id      = in.GetItem().GetId()
		unknown error
	)
	switch in.GetItem().GetPredicateName() {
	case mtproto.Predicate_inputPlumaMusicTrack:
		kind, unknown = musiclibrary.Track, mtproto.ErrMusicTrackInvalid
	case mtproto.Predicate_inputPlumaMusicAlbum:
		kind, unknown = musiclibrary.Album, mtproto.ErrMusicAlbumInvalid
	case mtproto.Predicate_inputPlumaMusicArtist:
		kind, unknown = musiclibrary.Artist, mtproto.ErrMusicArtistInvalid
	case mtproto.Predicate_inputPlumaMusicItemPlaylist:
		kind, unknown = musiclibrary.Playlist, mtproto.ErrMusicPlaylistInvalid
		id = in.GetItem().GetPlaylist().GetId()
	default:
		return nil, mtproto.ErrInputRequestInvalid
	}
	switch {
	case in.GetUnsave():
		err = c.svcCtx.Library.Unsave(c.ctx, me, kind, id)
	case kind == musiclibrary.Playlist:
		err = c.svcCtx.Library.SavePlaylist(c.ctx, me, id, in.GetItem().GetPlaylist().GetAccessHash())
	default:
		err = c.svcCtx.Library.Save(c.ctx, me, kind, id)
	}
	if errors.Is(err, musiclibrary.ErrNotFound) {
		return nil, unknown
	}
	if err != nil {
		return nil, c.failLibrary("plumaMusic.saveToLibrary", err)
	}
	return mtproto.BoolTrue, nil
}
