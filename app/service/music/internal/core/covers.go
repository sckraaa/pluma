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
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/rings"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/strippedjpeg"

	"golang.org/x/sync/singleflight"
)

const (
	// drawnBy starts the key of a drawn cover: another one when they are
	// drawn another way, and all are drawn anew.
	drawnBy = "1:"
	// drawWait is how long an answer waits for the covers being drawn; a
	// playlist whose cover is late has the one before, or none.
	drawWait = 1500 * time.Millisecond
	// drawTimeout bounds the drawing of one, coversWait of that the waiting
	// for the covers its colours are of.
	drawTimeout = 40 * time.Second
	coversWait  = 15 * time.Second
	// drawnTracks bounds the tracks a cover is drawn of.
	drawnTracks = 2000
)

// drawCovers has the covers drawn of the playlists whose tracks are not
// those they were drawn of, and puts them into list.
func (c *MusicCore) drawCovers(list []*musiclibrary.PlaylistInfo) {
	waiting := map[*musiclibrary.PlaylistInfo]<-chan singleflight.Result{}
	for _, p := range list {
		if p.OwnCover {
			continue
		}
		if p.ContentKey == "" {
			p.Cover = nil
			continue
		}
		key := drawnBy + p.ContentKey
		if p.CoverKey == key {
			continue
		}
		waiting[p] = c.svcCtx.Drawing.DoChan(key, func() (any, error) {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(c.ctx), drawTimeout)
			defer cancel()
			photo, err := c.drawCover(ctx, p.ID, key)
			if err != nil {
				c.Logger.Errorf("music: the cover of playlist %d: %v", p.ID, err)
			}
			return photo, err
		})
	}
	t := time.NewTimer(drawWait)
	defer t.Stop()
	for p, ch := range waiting {
		select {
		case r := <-ch:
			if photo, ok := r.Val.([]byte); ok && r.Err == nil && photo != nil {
				p.Cover = photo
			}
		case <-t.C:
			return
		case <-c.ctx.Done():
			return
		}
	}
}

// drawCover draws the cover of the playlist of id for the tracks key names.
// It may have been drawn since key was read, or the tracks may be others by
// now: it is not drawn twice, and a late one does not replace that of newer
// tracks.
func (c *MusicCore) drawCover(ctx context.Context, id int64, key string) ([]byte, error) {
	now, err := c.playlistOf(ctx, id, key)
	if err != nil || now == nil {
		return nil, err
	}
	if now.CoverKey == key {
		return now.Cover, nil
	}
	ids, err := c.svcCtx.Library.PlaylistTracks(ctx, id, 0, drawnTracks)
	if err != nil {
		return nil, err
	}
	tracks, err := c.svcCtx.Registry.Tracks(ctx, ids)
	if err != nil || len(tracks) == 0 {
		return nil, err
	}
	c.svcCtx.Registry.EnsureCovers(ctx, trackCovers(tracks), coversWait)
	list := make([]rings.Track, len(tracks))
	for i, t := range tracks {
		list[i] = rings.Track{ID: t.ID, Seconds: t.Duration, Colors: palette(c.photo(t.Cover))}
	}
	jpeg, err := rings.Draw(list)
	if err != nil {
		return nil, err
	}
	photo, err := c.svcCtx.Photos.UploadPhoto(ctx, jpeg)
	if err != nil {
		return nil, err
	}
	if now, err = c.playlistOf(ctx, id, key); err != nil || now == nil {
		return photo, err
	}
	return photo, c.svcCtx.Library.SetDrawnCover(ctx, id, key, photo)
}

// playlistOf is the playlist of id while a cover drawn for key is still
// wanted: its tracks are those, and its owner has set none.
func (c *MusicCore) playlistOf(ctx context.Context, id int64, key string) (*musiclibrary.PlaylistInfo, error) {
	list, err := c.svcCtx.Library.Playlists(ctx, []int64{id})
	if err != nil || len(list) == 0 || list[0].OwnCover || drawnBy+list[0].ContentKey != key {
		return nil, err
	}
	return list[0], nil
}

// palette are the colours of a photo, read from its smallest size.
func palette(p *mtproto.Photo) []rings.Color {
	for _, s := range p.GetSizes() {
		if s.GetPredicateName() == mtproto.Predicate_photoStrippedSize {
			if img, err := strippedjpeg.Decode(s.GetBytes()); err == nil {
				return rings.Palette(img)
			}
		}
	}
	return nil
}
