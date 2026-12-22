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

package bff_proxy_client

import (
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/pkg/translate"
)

// TestInvokeTimeout: a translation is given longer than bff waits for the
// engine, so that bff answers FLOOD_WAIT_X before the deadline answers 500;
// the other requests keep their deadlines.
func TestInvokeTimeout(t *testing.T) {
	for _, o := range []mtproto.TLObject{&mtproto.TLMessagesTranslateText{}, &mtproto.TLMessagesComposeMessageWithAI{}} {
		if d := invokeTimeout(o); d <= translate.MaxSyncWait {
			t.Errorf("%T: %v, not longer than the wait of a translation %v", o, d, translate.MaxSyncWait)
		}
	}
	// The requests that wait for a bot or another host: past the 15 s a
	// widget waits for its bot and the 30 s of a web file.
	for _, o := range []mtproto.TLObject{&mtproto.TLMessagesGetBotCallbackAnswer{}, &mtproto.TLMessagesGetInlineBotResults{}, &mtproto.TLMessagesGetBotWidgetQueryAnswer{}, &mtproto.TLUploadGetWebFile{}} {
		if d := invokeTimeout(o); d <= 30*time.Second {
			t.Errorf("%T: %v", o, d)
		}
	}
	// The album, the artist, the file and the video of a track of the Music section: past the 20 s bff
	// waits for the music service (MusicClient.Timeout), so that its
	// MUSIC_UNAVAILABLE reaches the client and not a 500.
	for _, o := range []mtproto.TLObject{&mtproto.TLPlumaMusicGetAlbum{}, &mtproto.TLPlumaMusicGetArtist{}, &mtproto.TLPlumaMusicGetTrackFile{}, &mtproto.TLPlumaMusicGetTrackClip{}, &mtproto.TLPlumaMusicSearch{}} {
		if d := invokeTimeout(o); d <= 20*time.Second {
			t.Errorf("%T: %v", o, d)
		}
	}
	if d := invokeTimeout(&mtproto.TLMessagesSendMedia{}); d != time.Minute {
		t.Errorf("messages.sendMedia: %v", d)
	}
	if d := invokeTimeout(&mtproto.TLHelpGetConfig{}); d != 5*time.Second {
		t.Errorf("help.getConfig: %v", d)
	}
}

// TestRewriteLegacyAndroidRequest: Android's old join constructors become
// the ones whose reply it reads, messages.ChatInviteJoinResult; other
// clients and other requests pass as they are.
func TestRewriteLegacyAndroidRequest(t *testing.T) {
	android := &metadata.RpcMetadata{Client: "android", Layer: 228}
	channel := mtproto.MakeTLInputChannel(&mtproto.InputChannel{ChannelId: 7, AccessHash: 9}).To_InputChannel()

	got := rewriteLegacyAndroidRequest(android, &mtproto.TLMessagesImportChatInvite6C50051C{Hash: "abc"})
	if r, ok := got.(*mtproto.TLMessagesImportChatInviteDE91436E); !ok || r.Hash != "abc" || r.Constructor != mtproto.CRC32_messages_importChatInviteDE91436E {
		t.Errorf("importChatInvite: %T %+v", got, got)
	}
	got = rewriteLegacyAndroidRequest(android, &mtproto.TLChannelsJoinChannel24B524C5{Channel: channel})
	if r, ok := got.(*mtproto.TLChannelsJoinChannel7F6A1E22); !ok || r.Channel.GetChannelId() != 7 || r.Constructor != mtproto.CRC32_channels_joinChannel7F6A1E22 {
		t.Errorf("joinChannel: %T %+v", got, got)
	}
	// The rewrites of task 017 stay.
	if _, ok := rewriteLegacyAndroidRequest(android, &mtproto.TLMessagesCreateChat34A818{Title: "t"}).(*mtproto.TLMessagesCreateChat92CEDDD4); !ok {
		t.Error("createChat is not rewritten")
	}
	// Each reply type is served by a registered route.
	for _, o := range []mtproto.TLObject{
		&mtproto.TLMessagesImportChatInviteDE91436E{Constructor: mtproto.CRC32_messages_importChatInviteDE91436E},
		&mtproto.TLChannelsJoinChannel7F6A1E22{Constructor: mtproto.CRC32_channels_joinChannel7F6A1E22},
	} {
		if mtproto.FindRPCContextTuple(o) == nil {
			t.Errorf("%T has no route", o)
		}
	}

	for _, md := range []*metadata.RpcMetadata{{Client: "ios", Layer: 228}, {Client: "android", Layer: 227}, nil} {
		in := &mtproto.TLMessagesImportChatInvite6C50051C{Hash: "abc"}
		if got := rewriteLegacyAndroidRequest(md, in); got != in {
			t.Errorf("%+v: rewritten to %T", md, got)
		}
	}
}
