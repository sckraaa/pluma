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
	"errors"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// MaxTracks bounds the ids of one plumaMusic.getTracks.
const MaxTracks = 100

// MaxSuggestions is how many completions plumaMusic.getSuggestions gives.
const MaxSuggestions = 10

type MusicCore struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
	MD *metadata.RpcMetadata
}

func New(ctx context.Context, svcCtx *svc.ServiceContext) *MusicCore {
	return &MusicCore{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
		MD:     metadata.RpcMetadataFromIncoming(ctx),
	}
}

// fail answers an error of the registry: MUSIC_UNAVAILABLE when the engine
// was needed and did not answer (400: a 500 is sent again by the clients),
// an internal error for a failure of the database.
func (c *MusicCore) fail(method string, err error) error {
	if errors.Is(err, registry.ErrUnavailable) {
		c.Logger.Infof("%s: %v", method, err)
		return mtproto.ErrMusicUnavailable
	}
	c.Logger.Errorf("%s: %v", method, err)
	return mtproto.ErrInternalServerError
}

// ensureCovers waits a little for the covers of an answer that are not
// stored yet (registry.EnsureCovers).
func (c *MusicCore) ensureCovers(covers []*registry.Cover) {
	c.svcCtx.Registry.EnsureCovers(c.ctx, covers, c.svcCtx.Config.CoverWait)
}

// photo is the stored photo of a cover, nil without one.
func (c *MusicCore) photo(cover *registry.Cover) *mtproto.Photo {
	if cover == nil {
		return nil
	}
	return c.stored(cover.Photo)
}

func (c *MusicCore) stored(b []byte) *mtproto.Photo {
	if len(b) == 0 {
		return nil
	}
	p := &mtproto.Photo{}
	if err := proto.Unmarshal(b, p); err != nil {
		c.Logger.Errorf("music: a stored cover does not decode: %v", err)
		return nil
	}
	return p
}

func (c *MusicCore) track(t *registry.Track) *mtproto.PlumaMusicTrack {
	m := &mtproto.PlumaMusicTrack{
		Explicit:    t.Explicit,
		Unavailable: t.Unavailable,
		HasLyrics:   t.HasLyrics,
		HasClip:     t.HasClip && c.svcCtx.Clips != nil,
		Id:          t.ID,
		Title:       t.Title,
		Performer:   t.Performer,
		Duration:    t.Duration,
		Cover:       c.photo(t.Cover),
	}
	if t.AlbumID != 0 {
		m.AlbumId = wrapperspb.Int64(t.AlbumID)
		m.Album = wrapperspb.String(t.Album)
	}
	if t.ArtistID != 0 {
		m.ArtistId = wrapperspb.Int64(t.ArtistID)
	}
	return mtproto.MakeTLPlumaMusicTrack(m).To_PlumaMusicTrack()
}

func (c *MusicCore) tracks(list []*registry.Track) []*mtproto.PlumaMusicTrack {
	out := make([]*mtproto.PlumaMusicTrack, 0, len(list))
	for _, t := range list {
		out = append(out, c.track(t))
	}
	return out
}

func (c *MusicCore) album(a *registry.Album) *mtproto.PlumaMusicAlbum {
	m := &mtproto.PlumaMusicAlbum{
		Id:          a.ID,
		Title:       a.Title,
		Performer:   a.Performer,
		Cover:       c.photo(a.Cover),
		TracksCount: a.TracksCount,
		Duration:    a.Duration,
	}
	if a.ArtistID != 0 {
		m.ArtistId = wrapperspb.Int64(a.ArtistID)
	}
	if a.Year > 0 {
		m.Year = wrapperspb.Int32(a.Year)
	}
	return mtproto.MakeTLPlumaMusicAlbum(m).To_PlumaMusicAlbum()
}

func (c *MusicCore) artist(a *registry.Artist) *mtproto.PlumaMusicArtist {
	return mtproto.MakeTLPlumaMusicArtist(&mtproto.PlumaMusicArtist{
		Id:    a.ID,
		Name:  a.Name,
		Photo: c.photo(a.Cover),
	}).To_PlumaMusicArtist()
}

// trackCovers are the covers of tracks.
func trackCovers(list []*registry.Track) []*registry.Cover {
	out := make([]*registry.Cover, 0, len(list))
	for _, t := range list {
		out = append(out, t.Cover)
	}
	return out
}
