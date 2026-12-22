//go:build integration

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

package dao_test

import (
	"errors"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/msg/internal/dao"
	"github.com/teamgram/teamgram-server/pkg/channelperm"
	"github.com/teamgram/teamgram-server/pkg/musicmedia"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// TestSendMusicSection: a message with a track is kept whole, the music of
// its chat and of the statistics; an album is another kind of message. All
// of it goes under the right to send music (task 139).
func TestSendMusicSection(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	creator, member := newUser(), newUser()
	group := w.newChannelRow(creator, false)
	w.member(group, member, channelperm.RoleMember)
	with := func(media *mtproto.MessageMedia) dao.Outgoing {
		o := channelText(member, group, 0)
		o.Message.Message, o.Message.Media = "listen", media
		return o
	}
	track := with(musicmedia.Track(mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{
		Id: 11, Title: "Song", Performer: "Band", Duration: 215,
	}).To_PlumaMusicTrack(), wrapperspb.Int32(72)))
	album := with(musicmedia.Album(mtproto.MakeTLPlumaMusicAlbum(&mtproto.PlumaMusicAlbum{Id: 21, Title: "LP", Performer: "Band"}).To_PlumaMusicAlbum()))

	sent, err := w.sendOutgoing(member, group, track, album)
	if err != nil {
		t.Fatal(err)
	}
	text, _, m := w.channelMessage(group, sent[0].Message.GetId())
	if text != "listen" || m.GetMedia().GetTrack().GetTitle() != "Song" || m.GetMedia().GetStartTs().GetValue() != 72 {
		t.Errorf("the stored track: %q %v", text, m.GetMedia())
	}
	for i, want := range []struct{ filter, stats int }{{mtproto.MEDIA_MUSIC, 8}, {mtproto.MEDIA_EMPTY, 9}} {
		if n := w.countRows("SELECT COUNT(*) FROM channel_messages WHERE channel_id = ? AND id = ? AND message_filter_type = ? AND stats_kind = ?",
			group, sent[i].Message.GetId(), want.filter, want.stats); n != 1 {
			t.Errorf("message %d is not of the kind %d, %d in the statistics", i, want.filter, want.stats)
		}
	}

	w.exec("UPDATE channels SET default_banned_rights = ? WHERE id = ?", mtproto.BANNED_SEND_AUDIOS, group)
	for name, o := range map[string]dao.Outgoing{"a track": with(track.Message.Media), "an album": with(album.Message.Media)} {
		if _, err = w.sendOutgoing(member, group, o); !errors.Is(err, mtproto.ErrChatSendAudiosForbidden) {
			t.Errorf("%s without the right: %v, want %v", name, err, mtproto.ErrChatSendAudiosForbidden)
		}
	}
	if _, err = w.sendOutgoing(member, group, channelText(member, group, 0)); err != nil {
		t.Errorf("a text without the right to send music: %v", err)
	}
}
