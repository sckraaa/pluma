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

package layercompat

import (
	"strconv"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/musicmedia"

	"github.com/zeromicro/go-zero/core/jsonx"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// storedMusic is a message with a track as every read of it starts: written
// to the database and read back (task 139).
func storedMusic(t *testing.T) *mtproto.Message {
	t.Helper()
	track := mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{
		Id: 11, Title: "Song", Performer: "Band", Duration: 215, AlbumId: wrapperspb.Int64(21), Album: wrapperspb.String("LP"),
		Cover: mtproto.MakeTLPhotoEmpty(&mtproto.Photo{Id: 5}).To_Photo(),
	}).To_PlumaMusicTrack()
	data, err := jsonx.Marshal(mtproto.MakeTLMessage(&mtproto.Message{
		Id: 9, PeerId: mtproto.MakePeerUser(7), FromId: mtproto.MakePeerUser(8), Date: 1700000000, Message: "listen",
		Media: musicmedia.Track(track, wrapperspb.Int32(72)),
	}).To_Message())
	if err != nil {
		t.Fatal(err)
	}
	m := &mtproto.Message{}
	if err = jsonx.Unmarshal(data, m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Two sessions of one layer read a chat with a track on every path a message
// comes by. The one with pluma_music has the track with its second; the
// other has a body its official client reads to the end, with the same
// message and a media it does not support, on each layer served.
func TestMusicMessageOnEveryReadPath(t *testing.T) {
	reply := func() *mtproto.Message {
		m := storedMusic(t)
		m.ReplyTo = mtproto.MakeTLMessageReplyHeader(&mtproto.MessageReplyHeader{
			ReplyToMsgId: 3, ReplyMedia: storedMusic(t).Media,
		}).To_MessageReplyHeader()
		return m
	}
	list := func() []*mtproto.Message { return []*mtproto.Message{storedMusic(t)} }
	users, chats := []*mtproto.User{}, []*mtproto.Chat{}
	state := func() *mtproto.Updates_State {
		return mtproto.MakeTLUpdatesState(&mtproto.Updates_State{Pts: 5, Date: 1700000000}).To_Updates_State()
	}
	update := func(u *mtproto.Update) mtproto.TLObject { return updatesOf(u) }
	paths := map[string]func() mtproto.TLObject{
		"history": func() mtproto.TLObject {
			return mtproto.MakeTLMessagesMessages(&mtproto.Messages_Messages{Messages: list(), Users: users, Chats: chats}).To_Messages_Messages()
		},
		"search": func() mtproto.TLObject {
			return mtproto.MakeTLMessagesMessagesSlice(&mtproto.Messages_Messages{Count: 3, Messages: list(), Users: users, Chats: chats}).To_Messages_Messages()
		},
		"channel": func() mtproto.TLObject {
			return mtproto.MakeTLMessagesChannelMessages(&mtproto.Messages_Messages{Count: 3, Messages: list(), Users: users, Chats: chats}).To_Messages_Messages()
		},
		"reply": func() mtproto.TLObject {
			return mtproto.MakeTLMessagesMessages(&mtproto.Messages_Messages{Messages: []*mtproto.Message{reply()}, Users: users, Chats: chats}).To_Messages_Messages()
		},
		"top message": func() mtproto.TLObject {
			return mtproto.MakeTLMessagesDialogs(&mtproto.Messages_Dialogs{Dialogs: []*mtproto.Dialog{}, Messages: list(), Users: users, Chats: chats}).To_Messages_Dialogs()
		},
		"difference": func() mtproto.TLObject {
			return mtproto.MakeTLUpdatesDifference(&mtproto.Updates_Difference{
				NewMessages: list(), NewEncryptedMessages: []*mtproto.EncryptedMessage{}, OtherUpdates: []*mtproto.Update{}, Users: users, Chats: chats, State: state(),
			}).To_Updates_Difference()
		},
		"new": func() mtproto.TLObject {
			return update(mtproto.MakeTLUpdateNewMessage(&mtproto.Update{Message_MESSAGE: storedMusic(t), Pts_INT32: 5, PtsCount: 1}).To_Update())
		},
		"new in a channel": func() mtproto.TLObject {
			return update(mtproto.MakeTLUpdateNewChannelMessage(&mtproto.Update{Message_MESSAGE: storedMusic(t), Pts_INT32: 5, PtsCount: 1}).To_Update())
		},
		"edited": func() mtproto.TLObject {
			return update(mtproto.MakeTLUpdateEditMessage(&mtproto.Update{Message_MESSAGE: storedMusic(t), Pts_INT32: 5, PtsCount: 1}).To_Update())
		},
		"scheduled": func() mtproto.TLObject {
			return update(mtproto.MakeTLUpdateNewScheduledMessage(&mtproto.Update{Message_MESSAGE: storedMusic(t)}).To_Update())
		},
		"quick reply": func() mtproto.TLObject {
			return update(mtproto.MakeTLUpdateQuickReplyMessage(&mtproto.Update{Message_MESSAGE: storedMusic(t)}).To_Update())
		},
	}
	own := ownSchema(t)
	for _, layer := range []int32{233, 235, 236, 237} {
		schema := strict(t, layer)
		for name, make := range paths {
			name += " at layer " + strconv.Itoa(int(layer))
			b, err := EncodeFor(make(), layer, music)
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			if m := messageIn(t, b); m.GetMedia().GetTrack().GetTitle() != "Song" || m.GetMedia().GetStartTs().GetValue() != 72 || m.GetMessage() != "listen" {
				t.Errorf("%s: with the section: %v", name, m)
			}

			if b, err = EncodeFor(make(), layer, NoCaps); err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			if m := messageIn(t, b); m.GetId() != 9 || m.GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaUnsupported || m.GetMessage() != "listen" {
				t.Errorf("%s: without the section: %v", name, m)
			}
			if err = schema.CheckObject(b); err != nil {
				t.Errorf("%s: an official client cannot read it: %v", name, err)
			}
			if predicate, found := ownIDIn(own, b); found {
				t.Errorf("%s: the body has the id of %s", name, predicate)
			}
		}
	}
}

// messageIn is the first message of an encoded answer or push.
func messageIn(t *testing.T, b []byte) *mtproto.Message {
	t.Helper()
	d := mtproto.NewDecodeBuf(b)
	o := d.Object()
	if err := d.GetError(); err != nil {
		t.Fatal(err)
	}
	switch v := o.(type) {
	case interface {
		To_Messages_Messages() *mtproto.Messages_Messages
	}:
		return v.To_Messages_Messages().GetMessages()[0]
	case interface {
		To_Messages_Dialogs() *mtproto.Messages_Dialogs
	}:
		return v.To_Messages_Dialogs().GetMessages()[0]
	case interface {
		To_Updates_Difference() *mtproto.Updates_Difference
	}:
		return v.To_Updates_Difference().GetNewMessages()[0]
	case interface{ To_Updates() *mtproto.Updates }:
		return v.To_Updates().GetUpdates()[0].GetMessage_MESSAGE()
	}
	t.Fatalf("an answer of type %T", o)
	return nil
}
