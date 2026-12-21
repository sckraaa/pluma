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
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
)

// PlumaMusicGetTrackFile
// plumaMusic.getTrackFile id:long quality:PlumaMusicQuality = plumaMusic.TrackFile;
//
// The document gets its file_reference here: it lets this user alone read
// the file through upload.getFile, for musicfiles.ReferenceTTL (task 135).
func (c *MusicCore) PlumaMusicGetTrackFile(in *mtproto.TLPlumaMusicGetTrackFile) (*mtproto.PlumaMusic_TrackFile, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	if c.svcCtx.FileKey == nil {
		c.Logger.Errorf("plumaMusic.getTrackFile: no MUSIC_FILE_KEY, no track can be handed out")
		return nil, mtproto.ErrMusicUnavailable
	}
	if err := c.svcCtx.Limits.Take(c.ctx, limits.TrackFile, c.MD.UserId); err != nil {
		return nil, err
	}
	r, err := c.svcCtx.Music.PlumaMusicGetTrackFile(c.ctx, in)
	if err != nil {
		return nil, c.fail("plumaMusic.getTrackFile", err)
	}
	r.Document.FileReference = c.svcCtx.FileKey.Reference(c.MD.UserId, r.GetDocument().GetId(), time.Now())
	return r, nil
}
