//go:build e2e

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

package e2e

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
	"github.com/teamgram/teamgram-server/pkg/tlstrict"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// musicSong is a track of the catalog and its album.
type musicSong struct {
	id, album        int64
	title, performer string
}

// seedSong writes a track and an album that was read already into the
// catalog of the stand: they are answered without the engine.
func seedSong(t *testing.T) musicSong {
	t.Helper()
	id := 1<<40 + rand.Int64N(1<<40)
	s := musicSong{id: id, album: id + 1, title: fmt.Sprintf("Song%d", id), performer: fmt.Sprintf("Band%d", id)}
	bizStandSQL(t, fmt.Sprintf("INSERT INTO music_albums (id, title, performer, key_hash, search_key, tracks_count, loaded_at, created_at, updated_at)"+
		" VALUES (%d, 'LP', '%s', UNHEX(SHA2('album %d', 256)), 'lp', 1, UNIX_TIMESTAMP(), 1, 1)", s.album, s.performer, id))
	bizStandSQL(t, fmt.Sprintf("INSERT INTO music_tracks (id, title, performer, duration, album_id, identity_key, key_hash, search_key, created_at, updated_at)"+
		" VALUES (%d, '%s', '%s', 215, %d, 'e2e %d', UNHEX(SHA2('track %d', 256)), 'e2e', 1, 1)", s.id, s.title, s.performer, s.album, id, id))
	return s
}

func loginMusic(ctx context.Context, t *testing.T, phone, name string, layer int32, music bool) *user {
	t.Helper()
	cfg := config(t, "e2e "+name)
	cfg.Layer = layer
	if music {
		cfg.Params = musicParams()
	}
	return loginWith(ctx, t, phone, name, cfg)
}

func trackMedia(c *mtclient.Client, id int64, start *wrapperspb.Int32Value) *mtproto.InputMedia {
	return &mtproto.InputMedia{Constructor: c.Constructor(mtproto.Predicate_inputMediaPlumaTrack), Id: id, StartTs: start}
}

func sendFromMusic(ctx context.Context, t *testing.T, u *user, peer *mtproto.InputPeer, media *mtproto.InputMedia, caption string) *mtproto.Message {
	t.Helper()
	o, err := u.c.Invoke(ctx, &mtproto.TLMessagesSendMedia{
		Constructor: u.c.Constructor(mtproto.Predicate_messages_sendMedia),
		Peer:        peer,
		Media:       media,
		Message:     caption,
		RandomId:    randomID(),
	})
	if err != nil {
		t.Fatalf("messages.sendMedia: %v", err)
	}
	list := newMessages(o.(interface{ To_Updates() *mtproto.Updates }).To_Updates())
	if len(list) != 1 {
		t.Fatalf("messages.sendMedia answered with %d messages", len(list))
	}
	return list[0]
}

func musicFilter(c *mtclient.Client) *mtproto.MessagesFilter {
	return &mtproto.MessagesFilter{Constructor: c.Constructor(mtproto.Predicate_inputMessagesFilterMusic)}
}

// musicCount is the counter of music of u's chat with peer.
func musicCount(ctx context.Context, t *testing.T, u *user, peer *mtproto.InputPeer) int32 {
	t.Helper()
	raw, err := u.c.InvokeRaw(ctx, &mtproto.TLMessagesGetSearchCounters{
		Constructor: u.c.Constructor(mtproto.Predicate_messages_getSearchCounters),
		Peer:        peer,
		Filters:     []*mtproto.MessagesFilter{musicFilter(u.c)},
	})
	if err != nil {
		t.Fatalf("messages.getSearchCounters: %v", err)
	}
	list, err := mtclient.DecodeVector(raw)
	if err != nil || len(list) != 1 {
		t.Fatalf("messages.getSearchCounters: %v, %v", list, err)
	}
	return list[0].(interface {
		To_Messages_SearchCounter() *mtproto.Messages_SearchCounter
	}).To_Messages_SearchCounter().GetCount()
}

// TestMusicMessages: a track sent to a chat is read by two sessions of one
// account on one layer: the one with pluma_music has the track with its
// second, the other, a build without the section, a message it does not
// support, in every answer readable by the schema of its layer alone. The
// music of the chat and its counter have the track for the first one only.
// After the app is updated its next session has the track (task 139).
func TestMusicMessages(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	layers := []int32{233, 235, 236, 237}
	phones := testPhones(t, len(layers)+1)
	song := seedSong(t)
	alice := loginMusic(ctx, t, phones[0], "Alice", 237, true)

	for i, layer := range layers {
		t.Run(fmt.Sprint(layer), func(t *testing.T) {
			schema, err := tlstrict.Load(layer)
			if err != nil {
				t.Fatal(err)
			}
			bob := loginMusic(ctx, t, phones[i+1], "Bob", layer, true)
			old := loginMusic(ctx, t, phones[i+1], "Bob", layer, false)
			getState(ctx, t, bob)
			before := getState(ctx, t, old)
			toBob, toAlice, oldToAlice := peerOf(ctx, t, alice, bob), peerOf(ctx, t, bob, alice), peerOf(ctx, t, old, alice)

			sent := sendFromMusic(ctx, t, alice, toBob, trackMedia(alice.c, song.id, wrapperspb.Int32(72)), "listen")
			if md := sent.GetMedia(); md.GetTrack().GetTitle() != song.title || md.GetTrack().GetPerformer() != song.performer || md.GetStartTs().GetValue() != 72 {
				t.Errorf("the sender's answer: %v", md)
			}
			pushed := func(u *user, media string) {
				t.Helper()
				waitUpdate(ctx, t, u, mtproto.Predicate_updateNewMessage, func(up *mtproto.Update) bool {
					m := up.GetMessage_MESSAGE()
					return m.GetMessage() == "listen" && m.GetMedia().GetPredicateName() == media
				})
			}
			pushed(bob, mtproto.Predicate_messageMediaPlumaTrack)
			pushed(old, mtproto.Predicate_messageMediaUnsupported)

			history := historyMessages(ctx, t, bob, toAlice)
			if len(history) == 0 || history[0].GetMedia().GetTrack().GetId() != song.id || history[0].GetMedia().GetStartTs().GetValue() != 72 {
				t.Fatalf("the history of the client with the section: %v", history)
			}
			id := history[0].GetId()

			// Every answer of the old client, by the schema of its layer.
			c := old.c
			for method, req := range map[string]mtproto.TLObject{
				"messages.getHistory": &mtproto.TLMessagesGetHistory{
					Constructor: c.Constructor(mtproto.Predicate_messages_getHistory), Peer: oldToAlice, Limit: 10},
				"messages.getMessages": &mtproto.TLMessagesGetMessages{
					Constructor: c.Constructor(mtproto.Predicate_messages_getMessages), Id_VECTORINPUTMESSAGE: []*mtproto.InputMessage{
						{Constructor: c.Constructor(mtproto.Predicate_inputMessageID), Id: id}}},
				"messages.search": &mtproto.TLMessagesSearch{
					Constructor: c.Constructor(mtproto.Predicate_messages_search), Peer: oldToAlice, Q: song.performer, Filter: emptyFilter(c), Limit: 10},
				"messages.getDialogs": &mtproto.TLMessagesGetDialogs{
					Constructor: c.Constructor(mtproto.Predicate_messages_getDialogs), OffsetPeer: &mtproto.InputPeer{Constructor: c.Constructor(mtproto.Predicate_inputPeerEmpty)}, Limit: 10},
				"updates.getDifference": &mtproto.TLUpdatesGetDifference{
					Constructor: c.Constructor(mtproto.Predicate_updates_getDifference), Pts: before.GetPts(), Date: before.GetDate(), Qts: before.GetQts()},
			} {
				raw, err := c.InvokeRaw(ctx, req)
				if err != nil {
					t.Errorf("%s: %v", method, err)
					continue
				}
				if err = schema.CheckResult(method, raw); err != nil {
					t.Errorf("%s: a client of layer %d cannot read it: %v", method, layer, err)
				}
			}
			if list := historyMessages(ctx, t, old, oldToAlice); len(list) == 0 || list[0].GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaUnsupported || list[0].GetMessage() != "listen" {
				t.Errorf("the history of the client without the section: %v", list)
			}

			if r := searchIn(ctx, t, bob, toAlice, song.performer, nil); ids(r) != fmt.Sprint([]int32{id}) {
				t.Errorf("a search by the performer: %s, want [%d]", ids(r), id)
			}
			if n := musicCount(ctx, t, bob, toAlice); n != 1 {
				t.Errorf("the music of the client with the section: %d, want 1", n)
			}
			if n := musicCount(ctx, t, old, oldToAlice); n != 0 {
				t.Errorf("the music of the client without the section: %d, want 0", n)
			}
			o, err := bob.c.Invoke(ctx, &mtproto.TLMessagesSearch{
				Constructor: bob.c.Constructor(mtproto.Predicate_messages_search), Peer: toAlice, Q: song.title, Filter: musicFilter(bob.c), Limit: 10})
			if err != nil {
				t.Fatalf("messages.search of music: %v", err)
			}
			if r := messagesOf(t, o); ids(r) != fmt.Sprint([]int32{id}) {
				t.Errorf("the music by title: %s, want [%d]", ids(r), id)
			}

			// The app is updated: the same key, a new session with
			// pluma_music.
			cfg := config(t, "e2e Bob")
			cfg.Layer, cfg.Params = layer, musicParams()
			nc, err := mtclient.DialKey(ctx, cfg, old.c.AuthKey())
			if err != nil {
				t.Fatal(err)
			}
			closeChecked(t, "the updated app", nc)
			if _, err = nc.InitConnection(ctx); err != nil {
				t.Fatalf("initConnection of the updated app: %v", err)
			}
			updated := &user{c: nc, phone: old.phone, self: old.self}
			if list := historyMessages(ctx, t, updated, oldToAlice); len(list) == 0 || list[0].GetMedia().GetTrack().GetId() != song.id {
				t.Errorf("the history after the update: %v", list)
			}
			if n := musicCount(ctx, t, updated, oldToAlice); n != 1 {
				t.Errorf("the music after the update: %d, want 1", n)
			}
		})
	}
}

// TestMusicMessageActions: a forward keeps the second or takes the one it
// names, the caption is edited with the media kept, an album is a card,
// tracks sent together are messages of their own, an unknown track is
// refused, and a chat without the right to send music takes none.
func TestMusicMessageActions(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	phones := testPhones(t, 2)
	song := seedSong(t)
	alice := loginMusic(ctx, t, phones[0], "Alice", 237, true)
	bob := loginMusic(ctx, t, phones[1], "Bob", 237, true)
	c := alice.c
	self := &mtproto.InputPeer{Constructor: c.Constructor(mtproto.Predicate_inputPeerSelf)}
	toBob := peerOf(ctx, t, alice, bob)

	sent := sendFromMusic(ctx, t, alice, toBob, trackMedia(c, song.id, wrapperspb.Int32(72)), "listen")
	forward := func(to *mtproto.InputPeer, ts *wrapperspb.Int32Value) *mtproto.Message {
		t.Helper()
		o, err := c.Invoke(ctx, &mtproto.TLMessagesForwardMessages{
			Constructor: c.Constructor(mtproto.Predicate_messages_forwardMessages),
			FromPeer:    toBob, Id: []int32{sent.GetId()}, RandomId: []int64{randomID()}, ToPeer: to, VideoTimestamp: ts,
		})
		if err != nil {
			t.Fatalf("messages.forwardMessages: %v", err)
		}
		return newMessages(o.(interface{ To_Updates() *mtproto.Updates }).To_Updates())[0]
	}
	if m := forward(self, nil); m.GetMedia().GetStartTs().GetValue() != 72 || m.GetFwdFrom() == nil {
		t.Errorf("a forward to Saved Messages: %v", m)
	}
	if m := forward(self, wrapperspb.Int32(10)); m.GetMedia().GetStartTs().GetValue() != 10 {
		t.Errorf("a forward with a second: %v", m.GetMedia())
	}

	editText(ctx, t, alice, toBob, sent.GetId(), "loud")
	if m := historyMessages(ctx, t, alice, toBob)[0]; m.GetMessage() != "loud" || m.GetMedia().GetStartTs().GetValue() != 72 {
		t.Errorf("the edited caption: %v", m)
	}

	album := sendFromMusic(ctx, t, alice, toBob, &mtproto.InputMedia{Constructor: c.Constructor(mtproto.Predicate_inputMediaPlumaAlbum), Id: song.album}, "")
	if album.GetMedia().GetAlbum().GetTitle() != "LP" {
		t.Errorf("an album: %v", album.GetMedia())
	}

	single := func() *mtproto.InputSingleMedia {
		return &mtproto.InputSingleMedia{Constructor: c.Constructor(mtproto.Predicate_inputSingleMedia), Media: trackMedia(c, song.id, nil), RandomId: randomID()}
	}
	o, err := c.Invoke(ctx, &mtproto.TLMessagesSendMultiMedia{
		Constructor: c.Constructor(mtproto.Predicate_messages_sendMultiMedia), Peer: toBob, MultiMedia: []*mtproto.InputSingleMedia{single(), single()},
	})
	if err != nil {
		t.Fatalf("messages.sendMultiMedia: %v", err)
	}
	if list := newMessages(o.(interface{ To_Updates() *mtproto.Updates }).To_Updates()); len(list) != 2 || list[0].GetGroupedId() != nil || list[1].GetGroupedId() != nil {
		t.Errorf("two tracks together: %v", list)
	}

	send := func(u *user, peer *mtproto.InputPeer, id int64) error {
		_, err := u.c.Invoke(ctx, &mtproto.TLMessagesSendMedia{
			Constructor: u.c.Constructor(mtproto.Predicate_messages_sendMedia), Peer: peer, Media: trackMedia(u.c, id, nil), RandomId: randomID(),
		})
		return err
	}
	if err = send(alice, toBob, song.id+1000); !mtclient.IsRPCError(err, "MUSIC_TRACK_INVALID") {
		t.Errorf("an unknown track: %v", err)
	}

	chat := createChat(ctx, t, alice, "no music", bob)
	inChat := func(u *user) *mtproto.InputPeer {
		return &mtproto.InputPeer{Constructor: u.c.Constructor(mtproto.Predicate_inputPeerChat), ChatId: chat}
	}
	if _, err = c.Invoke(ctx, &mtproto.TLMessagesEditChatDefaultBannedRights{
		Constructor: c.Constructor(mtproto.Predicate_messages_editChatDefaultBannedRights), Peer: inChat(alice),
		BannedRights: &mtproto.ChatBannedRights{Constructor: c.Constructor(mtproto.Predicate_chatBannedRights), SendAudios: true},
	}); err != nil {
		t.Fatalf("messages.editChatDefaultBannedRights: %v", err)
	}
	if err = send(bob, inChat(bob), song.id); !mtclient.IsRPCError(err, "CHAT_SEND_AUDIOS_FORBIDDEN") {
		t.Errorf("a member without the right to send music: %v", err)
	}
	if err = send(alice, inChat(alice), song.id); err != nil {
		t.Errorf("the creator: %v", err)
	}
}

// TestMusicPush: the notification of a track names it for a client that
// reads the Music section, and says there is a message for one that does not.
func TestMusicPush(t *testing.T) {
	if fakePushAddr == "" {
		t.Skip("PLUMA_E2E_FAKEPUSH is not set: the stand pushes to the real providers")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	phones := testPhones(t, 2)
	song := seedSong(t)
	alice := loginMusic(ctx, t, phones[0], "Alice", 237, true)
	bob := loginMusic(ctx, t, phones[1], "Bob", 237, true)
	old := loginMusic(ctx, t, phones[1], "Bob", 237, false)
	getState(ctx, t, bob)
	getState(ctx, t, old)
	newDevice, oldDevice := registerDevice(ctx, t, bob.c, 2), registerDevice(ctx, t, old.c, 2)
	toBob := peerOf(ctx, t, alice, bob)
	offline(t, bob.c)
	offline(t, old.c)

	sendFromMusic(ctx, t, alice, toBob, trackMedia(alice.c, song.id, nil), "")
	waitPush(ctx, t, newDevice, "the track", androidText("🎵 "+song.performer+" — "+song.title))
	waitPush(ctx, t, oldDevice, "a message without the section", func(p map[string]any) bool { return p["loc_key"] == "MESSAGE_NOTEXT" })
}
