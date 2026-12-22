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

// Package musicmedia is the media of the Music section in messages (task
// 139, ADR 0077 §7): a track, an album or a playlist a message carries as a
// snapshot of the catalog. The bubble is drawn from the snapshot alone, so a
// message stays whole while the music service or its engine is down; the
// sound is asked for when it is played, and no document is in the message.
package musicmedia

import (
	"context"

	"github.com/teamgram/proto/mtproto"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Copies tells the files the server keeps of the tracks of the section from
// the documents of the users (*musicfiles.Store). Such a file is a cache that
// comes and goes: a message or a profile must not keep it. It has no row in
// documents, so media answers documentEmpty for it.
type Copies interface {
	// TrackOfDocument is the track the document is a copy of, 0 when it is
	// no copy.
	TrackOfDocument(ctx context.Context, documentId int64) (int64, error)
}

// Is tells whether media is of the Music section.
func Is(media *mtproto.MessageMedia) bool {
	switch media.GetPredicateName() {
	case mtproto.Predicate_messageMediaPlumaTrack,
		mtproto.Predicate_messageMediaPlumaAlbum,
		mtproto.Predicate_messageMediaPlumaPlaylist:
		return true
	}
	return false
}

// Track is the media of a message with track, to be played from startTs.
// The snapshot has what the track is, not what the server can do with it
// now: "unavailable" would stay in the message after the track came back.
func Track(track *mtproto.PlumaMusicTrack, startTs *wrapperspb.Int32Value) *mtproto.MessageMedia {
	t := proto.Clone(track).(*mtproto.PlumaMusicTrack)
	t.Unavailable = false
	return mtproto.MakeTLMessageMediaPlumaTrack(&mtproto.MessageMedia{
		Track:   t,
		StartTs: startOf(startTs, t.GetDuration()),
	}).To_MessageMedia()
}

// Album is the media of a message with album.
func Album(album *mtproto.PlumaMusicAlbum) *mtproto.MessageMedia {
	return mtproto.MakeTLMessageMediaPlumaAlbum(&mtproto.MessageMedia{
		Album: proto.Clone(album).(*mtproto.PlumaMusicAlbum),
	}).To_MessageMedia()
}

// Playlist is the media of a message with playlist. Its access_hash goes
// with the message, which is what lets the readers open it. "creator" is
// about who asks and not about the playlist: one message is read by many, so
// it is left out, and owner_id tells the owner.
func Playlist(playlist *mtproto.PlumaMusicPlaylist) *mtproto.MessageMedia {
	p := proto.Clone(playlist).(*mtproto.PlumaMusicPlaylist)
	p.Creator = false
	return mtproto.MakeTLMessageMediaPlumaPlaylist(&mtproto.MessageMedia{Playlist: p}).To_MessageMedia()
}

// Forward sets on media, the media of a message that is forwarded, the
// second messages.forwardMessages came with (video_timestamp, as for a
// video: pkg/videotimestamp). A forward without one, or with one the track
// does not have, keeps the second of the source; zero, the beginning, is a
// track without one.
func Forward(media *mtproto.MessageMedia, ts *wrapperspb.Int32Value) {
	if media.GetPredicateName() != mtproto.Predicate_messageMediaPlumaTrack {
		return
	}
	if v := startOf(ts, media.GetTrack().GetDuration()); v != nil {
		media.StartTs = v
		if v.GetValue() == 0 {
			media.StartTs = nil
		}
	}
}

// startOf is the second ts of a track of duration seconds (0: not known),
// nil for one the track does not have.
func startOf(ts *wrapperspb.Int32Value, duration int32) *wrapperspb.Int32Value {
	if ts == nil || ts.GetValue() < 0 || (duration > 0 && ts.GetValue() >= duration) {
		return nil
	}
	return wrapperspb.Int32(ts.GetValue())
}

// Name is what media is called in a line of text: "performer — title" of a
// track or an album, the title of a playlist; empty for other media.
func Name(media *mtproto.MessageMedia) string {
	switch media.GetPredicateName() {
	case mtproto.Predicate_messageMediaPlumaTrack:
		return byPerformer(media.GetTrack().GetPerformer(), media.GetTrack().GetTitle())
	case mtproto.Predicate_messageMediaPlumaAlbum:
		return byPerformer(media.GetAlbum().GetPerformer(), media.GetAlbum().GetTitle())
	case mtproto.Predicate_messageMediaPlumaPlaylist:
		return media.GetPlaylist().GetTitle()
	}
	return ""
}

func byPerformer(performer, title string) string {
	if performer == "" || title == "" {
		return performer + title
	}
	return performer + " — " + title
}
