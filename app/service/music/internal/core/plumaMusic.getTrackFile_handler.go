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
	"strings"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/renditions"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
)

// PlumaMusicGetTrackFile
// plumaMusic.getTrackFile id:long quality:PlumaMusicQuality = plumaMusic.TrackFile;
//
// The file of a track as a document. There is one quality in this release,
// the one the source gives, and it is what the answer names whatever was
// asked for (ADR 0077 §4).
func (c *MusicCore) PlumaMusicGetTrackFile(in *mtproto.TLPlumaMusicGetTrackFile) (*mtproto.PlumaMusic_TrackFile, error) {
	if in.GetId() <= 0 {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	list, err := c.svcCtx.Registry.Tracks(c.ctx, []int64{in.GetId()})
	if err != nil {
		return nil, c.fail("plumaMusic.getTrackFile", err)
	}
	if len(list) == 0 {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	track := list[0]
	if c.svcCtx.Clips != nil && !track.HasClip {
		c.svcCtx.Clips.Playing(track.ID)
	}

	// The cover is fetched beside the sound: it is the thumbnail of the
	// document, without which Android looks for one at Apple
	// (MessageObject.java, getArtworkUrl).
	covered := make(chan struct{})
	go func() {
		defer close(covered)
		c.ensureCovers(trackCovers(list))
	}()
	file, err := c.svcCtx.Files.Get(c.ctx, track.ID)
	<-covered
	switch {
	case errors.Is(err, renditions.ErrPreparing):
		return nil, mtproto.ErrMusicTrackPreparing
	case errors.Is(err, renditions.ErrGone):
		return nil, mtproto.ErrMusicTrackUnavailable
	case errors.Is(err, renditions.ErrUnavailable), errors.Is(err, renditions.ErrNoSpace):
		c.Logger.Infof("plumaMusic.getTrackFile: %v", err)
		return nil, mtproto.ErrMusicUnavailable
	case err != nil:
		return nil, c.fail("plumaMusic.getTrackFile", err)
	}
	// It has a recording: the mark, if the track had one, is gone.
	track.Unavailable = false
	if c.svcCtx.Clips != nil && !track.HasClip {
		// Found while the sound was fetched, for a track played for the
		// first time.
		if track.HasClip, err = c.svcCtx.Clips.Known(c.ctx, track.ID); err != nil {
			return nil, c.fail("plumaMusic.getTrackFile", err)
		}
	}

	cover := c.photo(track.Cover)
	if cover.GetId() != 0 && file.CoverPhotoID != cover.GetId() {
		if file.CoverPhotoID == 0 {
			if err := c.svcCtx.Files.SetCover(c.ctx, file.DocumentID, cover.GetId()); err != nil {
				return nil, c.fail("plumaMusic.getTrackFile", err)
			}
		} else {
			// The thumbnails of a document do not change with the album.
			cover = nil
		}
	}
	return mtproto.MakeTLPlumaMusicTrackFile(&mtproto.PlumaMusic_TrackFile{
		Track:    c.track(track),
		Document: document(track, file, cover),
		Quality:  mtproto.MakeTLPlumaMusicQualityHigh(nil).To_PlumaMusicQuality(),
	}).To_PlumaMusic_TrackFile(), nil
}

// maxThumbSide is the largest side of a size of the cover that is a
// thumbnail of the document; the whole cover is in the track.
const maxThumbSide = 800

// document is the document of a file. It has no file_reference yet.
func document(t *registry.Track, r *renditions.Rendition, cover *mtproto.Photo) *mtproto.Document {
	duration := r.Duration
	if duration == 0 {
		duration = t.Duration
	}
	d := &mtproto.Document{
		Id:            r.DocumentID,
		AccessHash:    r.AccessHash,
		FileReference: []byte{},
		Date:          int32(r.CreatedAt.Unix()),
		MimeType:      musicfiles.MimeType,
		Size2:         r.Size,
		Size2_INT32:   int32(r.Size),
		Size2_INT64:   r.Size,
		DcId:          1,
		Attributes: []*mtproto.DocumentAttribute{
			mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{
				Duration_INT32: duration,
				Title:          mtproto.MakeFlagsString(t.Title),
				Performer:      mtproto.MakeFlagsString(t.Performer),
			}).To_DocumentAttribute(),
			mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{
				FileName: fileName(t, musicfiles.Ext),
			}).To_DocumentAttribute(),
		},
	}
	for _, s := range cover.GetSizes() {
		if s.GetPredicateName() == mtproto.Predicate_photoStrippedSize || (s.GetW() <= maxThumbSide && s.GetH() <= maxThumbSide) {
			d.Thumbs = append(d.Thumbs, s)
		}
	}
	return mtproto.MakeTLDocument(d).To_Document()
}

// fileName is the name a client saves the file under: "Performer - Title",
// without the characters file systems refuse.
func fileName(t *registry.Track, ext string) string {
	name := t.Title
	if t.Performer != "" {
		name = t.Performer + " - " + t.Title
	}
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	const maxName = 200 // bytes: a file name has 255 on most systems
	if len(name) > maxName {
		name = strings.ToValidUTF8(name[:maxName], "")
	}
	return name + ext
}
