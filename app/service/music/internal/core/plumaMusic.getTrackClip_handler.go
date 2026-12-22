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
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/renditions"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"google.golang.org/protobuf/proto"
)

// PlumaMusicGetTrackClip
// plumaMusic.getTrackClip id:long = Document;
//
// The music video of a track as an ordinary video document, whole on the
// server before it is answered (ADR 0077 §10).
func (c *MusicCore) PlumaMusicGetTrackClip(in *mtproto.TLPlumaMusicGetTrackClip) (*mtproto.Document, error) {
	if in.GetId() <= 0 {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	if c.svcCtx.Clips == nil {
		return nil, mtproto.ErrMusicUnavailable
	}
	list, err := c.svcCtx.Registry.Tracks(c.ctx, []int64{in.GetId()})
	if err != nil {
		return nil, c.fail("plumaMusic.getTrackClip", err)
	}
	if len(list) == 0 {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	file, err := c.svcCtx.Clips.Get(c.ctx, in.GetId())
	switch {
	case errors.Is(err, renditions.ErrPreparing):
		return nil, mtproto.ErrMusicTrackPreparing
	case errors.Is(err, renditions.ErrGone):
		return nil, mtproto.ErrMusicTrackUnavailable
	case errors.Is(err, renditions.ErrUnavailable), errors.Is(err, renditions.ErrNoSpace):
		c.Logger.Infof("plumaMusic.getTrackClip: %v", err)
		return nil, mtproto.ErrMusicUnavailable
	case err != nil:
		return nil, c.fail("plumaMusic.getTrackClip", err)
	}
	return c.clipDocument(list[0], file), nil
}

// clipDocument is the document of a music video. It has no file_reference
// yet.
func (c *MusicCore) clipDocument(t *registry.Track, r *renditions.Rendition) *mtproto.Document {
	d := &mtproto.Document{
		Id:            r.DocumentID,
		AccessHash:    r.AccessHash,
		FileReference: []byte{},
		Date:          int32(r.CreatedAt.Unix()),
		MimeType:      musicfiles.ClipMimeType,
		Size2:         r.Size,
		Size2_INT32:   int32(r.Size),
		Size2_INT64:   r.Size,
		DcId:          1,
		Attributes: []*mtproto.DocumentAttribute{
			mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{
				// Its index comes first (renditions.inspectClip): it plays
				// while it still comes.
				SupportsStreaming: true,
				Duration_FLOAT64:  float64(r.Duration),
				Duration_INT32:    r.Duration,
				W:                 r.Width,
				H:                 r.Height,
			}).To_DocumentAttribute(),
			mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{
				FileName: fileName(t, musicfiles.ClipExt),
			}).To_DocumentAttribute(),
		},
	}
	if len(r.Preview) != 0 {
		photo := &mtproto.Photo{}
		if err := proto.Unmarshal(r.Preview, photo); err != nil {
			c.Logger.Errorf("plumaMusic.getTrackClip: the stored picture of document %d does not decode: %v", r.DocumentID, err)
		} else {
			d.Thumbs = photo.GetSizes()
		}
	}
	return mtproto.MakeTLDocument(d).To_Document()
}
