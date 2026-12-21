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
	"github.com/teamgram/teamgram-server/pkg/appearance"
)

// PlumaMusicGetLibraryIds answers the ids of the caller's saved tracks,
// albums and artists, the last saved first: what the clients mark as saved.
// plumaMusic.getLibraryIds hash:long = plumaMusic.LibraryIds;
func (c *MusicCore) PlumaMusicGetLibraryIds(in *mtproto.TLPlumaMusicGetLibraryIds) (*mtproto.PlumaMusic_LibraryIds, error) {
	me, err := c.user()
	if err != nil {
		return nil, err
	}
	tracks, albums, artists, err := c.svcCtx.Library.IDs(c.ctx, me)
	if err != nil {
		return nil, c.failLibrary("plumaMusic.getLibraryIds", err)
	}
	hash := libraryIdsHash(tracks, albums, artists)
	if in.GetHash() != 0 && in.GetHash() == hash {
		return mtproto.MakeTLPlumaMusicLibraryIdsNotModified(nil).To_PlumaMusic_LibraryIds(), nil
	}
	return mtproto.MakeTLPlumaMusicLibraryIds(&mtproto.PlumaMusic_LibraryIds{
		Hash:    hash,
		Tracks:  tracks,
		Albums:  albums,
		Artists: artists,
	}).To_PlumaMusic_LibraryIds(), nil
}

// libraryIdsHash folds the ids as core.telegram.org/api/offsets describes,
// so that a client that saved something can count the hash of its own list:
// the tracks, a 0, the albums, a 0, the artists. An empty library is 0.
func libraryIdsHash(tracks, albums, artists []int64) int64 {
	var hash int64
	for i, list := range [][]int64{tracks, albums, artists} {
		if i > 0 {
			hash = appearance.CalcHash(hash, 0)
		}
		for _, id := range list {
			hash = appearance.CalcHash(hash, id)
		}
	}
	return hash
}
