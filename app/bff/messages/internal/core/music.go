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
	musicclient "github.com/teamgram/teamgram-server/app/service/music/client"
	"github.com/teamgram/teamgram-server/pkg/msgsearch"
	"github.com/teamgram/teamgram-server/pkg/musicmedia"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// musicWait bounds how long a send waits for the music service. A track is
// read from its registry; an album that was never opened is asked of the
// engine first, and the requests of the key behind the send wait with it.
const musicWait = 8 * time.Second

// makeMusicMedia makes the media of an item of the Music section (task 139,
// ADR 0077 §7): a snapshot of the catalog as it is now, of the client's
// message only the id and the second to start from. The section is the
// users': a bot, or a bot that writes for an account, sends none of it; and
// one the section is off for does not either (ADR 0077 §11), whose client
// does not show the section. A message sent before
// that stays, and is forwarded as any other.
func (c *MessagesCore) makeMusicMedia(in *mtproto.InputMedia) (*mtproto.MessageMedia, error) {
	if c.MD.IsBot {
		return nil, mtproto.ErrMediaInvalid
	}
	if !c.svcCtx.Config.Music.On(c.MD.UserId) {
		return nil, mtproto.ErrMusicUnavailable
	}
	switch in.GetPredicateName() {
	case mtproto.Predicate_inputMediaPlumaTrack:
		return c.trackMedia(in.GetId(), in.GetStartTs())
	case mtproto.Predicate_inputMediaPlumaAlbum:
		ctx, cancel := context.WithTimeout(c.ctx, musicWait)
		defer cancel()
		r, err := c.svcCtx.Music.PlumaMusicGetAlbum(ctx, &mtproto.TLPlumaMusicGetAlbum{Id: in.GetId()})
		if err != nil {
			return nil, c.musicFailed("album", err)
		}
		if r.GetAlbum() == nil {
			return nil, mtproto.ErrMusicAlbumInvalid
		}
		return musicmedia.Album(r.GetAlbum()), nil
	case mtproto.Predicate_inputMediaPlumaPlaylist:
		ctx, cancel := context.WithTimeout(c.ctx, musicWait)
		defer cancel()
		// Whether the sender may open the playlist is the service's to say,
		// by its owner or its access_hash.
		r, err := c.svcCtx.Music.PlumaMusicGetPlaylist(ctx, &mtproto.TLPlumaMusicGetPlaylist{Playlist: in.GetPlaylist(), Limit: 1})
		if err != nil {
			return nil, c.musicFailed("playlist", err)
		}
		if r.GetPlaylist() == nil {
			return nil, mtproto.ErrMusicUnavailable
		}
		return musicmedia.Playlist(r.GetPlaylist()), nil
	}
	return nil, mtproto.ErrMediaInvalid
}

// trackMedia is the media of the track of id.
func (c *MessagesCore) trackMedia(id int64, startTs *wrapperspb.Int32Value) (*mtproto.MessageMedia, error) {
	ctx, cancel := context.WithTimeout(c.ctx, musicWait)
	defer cancel()
	r, err := c.svcCtx.Music.PlumaMusicGetTracks(ctx, &mtproto.TLPlumaMusicGetTracks{Id: []int64{id}})
	if err != nil {
		return nil, c.musicFailed("track", err)
	}
	if len(r.GetDatas()) == 0 {
		// The service leaves out the ids it does not have.
		return nil, mtproto.ErrMusicTrackInvalid
	}
	return musicmedia.Track(r.GetDatas()[0], startTs), nil
}

// trackOfCopy is the media of the track that the document of documentId is a
// copy of, nil for one that is no copy. document is what media has of it: a
// copy is not in its table, so a document that is there is not asked about,
// and the files of the chats do not depend on the music tables. The players of the clients can share the file
// they play (iOS OverlayAudioPlayerControlsNode.swift:1092-1105, Android
// AudioPlayerAlert.java:2849-2951), and a copy is a cache that goes: the
// message carries the track instead. When it cannot be told, the send
// fails: a message with the file would lose it.
func (c *MessagesCore) trackOfCopy(documentId int64, document *mtproto.Document, startTs *wrapperspb.Int32Value) (*mtproto.MessageMedia, error) {
	if document.GetPredicateName() == mtproto.Predicate_document {
		return nil, nil
	}
	id, err := c.svcCtx.MusicCopies.TrackOfDocument(c.ctx, documentId)
	if err != nil {
		c.Logger.Errorf("the track of document %d: %v", documentId, err)
		return nil, mtproto.ErrInternalServerError
	}
	if id == 0 {
		return nil, nil
	}
	if !c.svcCtx.Config.Music.On(c.MD.UserId) {
		return nil, mtproto.ErrMusicUnavailable
	}
	return c.trackMedia(id, startTs)
}

func (c *MessagesCore) musicFailed(what string, err error) error {
	out := musicclient.ForClient(err)
	c.Logger.Errorf("music for a message - %s: %v", what, err)
	return out
}

// readsMusic tells whether the client of the caller's key reads the messages
// of the Music section. When it cannot be told it does not: a list of music
// without the section's tracks is short, one with them may be broken in a
// client that does not know them.
func (c *MessagesCore) readsMusic() bool {
	caps, err := c.svcCtx.Clients.Caps(c.ctx, c.MD.PermAuthKeyId)
	if err != nil {
		c.Logger.Errorf("the client of the key: %v", err)
		return false
	}
	return caps.Music > 0
}

// searchKind is the kind of messages the filter asks for (msgsearch.KindOf),
// for the caller's client: the music of a chat has the tracks of the Music
// section for a client that reads them, and the audio files alone for the
// others. In every other list and search such a client finds
// messageMediaUnsupported where the track is (pkg/layercompat).
func (c *MessagesCore) searchKind(f *mtproto.MessagesFilter) (int32, bool) {
	kind, ok := msgsearch.KindOf(f)
	if kind == mtproto.MEDIA_MUSIC && !c.readsMusic() {
		kind = msgsearch.KindMusicFiles
	}
	return kind, ok
}
