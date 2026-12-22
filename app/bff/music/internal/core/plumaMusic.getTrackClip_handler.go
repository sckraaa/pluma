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

// PlumaMusicGetTrackClip
// plumaMusic.getTrackClip id:long = Document;
//
// The document gets a file_reference as that of getTrackFile does: the user
// who asked reads the file through upload.getFile (task 155).
func (c *MusicCore) PlumaMusicGetTrackClip(in *mtproto.TLPlumaMusicGetTrackClip) (*mtproto.Document, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	if c.svcCtx.FileKey == nil {
		c.Logger.Errorf("plumaMusic.getTrackClip: no MUSIC_FILE_KEY, no video can be handed out")
		return nil, mtproto.ErrMusicUnavailable
	}
	if err := c.svcCtx.Limits.Take(c.ctx, limits.TrackClip, c.MD.UserId); err != nil {
		return nil, err
	}
	d, err := c.svcCtx.Music.PlumaMusicGetTrackClip(c.ctx, in)
	if err != nil {
		return nil, c.fail("plumaMusic.getTrackClip", err)
	}
	d.FileReference = c.svcCtx.FileKey.Reference(c.MD.UserId, d.GetId(), time.Now())
	return d, nil
}
