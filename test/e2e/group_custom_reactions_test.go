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

//go:build e2e

package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// A custom emoji is a reaction in a group, basic or a megagroup, whose
// reactions are all of them, and both groups say so with allow_custom
// (task 125: tdesktop offers custom emoji only with the flag); a broadcast
// channel that never chose keeps the standard ones.
func TestGroupCustomReactions(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	alice, bob, _ := twoUsers(ctx, t)
	getState(ctx, t, alice)

	custom := func(u *user) []*mtproto.Reaction {
		return []*mtproto.Reaction{{Constructor: u.c.Constructor(mtproto.Predicate_reactionCustomEmoji), DocumentId: 5370870893004203704}}
	}
	react := func(u *user, peer *mtproto.InputPeer, msgId int32) error {
		_, err := u.c.Invoke(ctx, &mtproto.TLMessagesSendReaction{
			Constructor:                 u.c.Constructor(mtproto.Predicate_messages_sendReaction),
			Peer:                        peer,
			MsgId:                       msgId,
			Reaction_FLAGVECTORREACTION: custom(u),
		})
		return err
	}
	send := func(u *user, peer *mtproto.InputPeer) int32 {
		t.Helper()
		o, err := u.c.Invoke(ctx, &mtproto.TLMessagesSendMessage{
			Constructor: u.c.Constructor(mtproto.Predicate_messages_sendMessage),
			Peer:        peer, Message: "react to me", RandomId: randomID(),
		})
		if err != nil {
			t.Fatalf("messages.sendMessage: %v", err)
		}
		for _, x := range updatesOf(t, "messages.sendMessage", o).GetUpdates() {
			switch x.GetPredicateName() {
			case mtproto.Predicate_updateNewMessage, mtproto.Predicate_updateNewChannelMessage:
				return x.GetMessage_MESSAGE().GetId()
			}
		}
		t.Fatal("messages.sendMessage reply without the new message")
		return 0
	}
	allowsCustom := func(name string, r *mtproto.ChatReactions) {
		t.Helper()
		if r.GetPredicateName() != mtproto.Predicate_chatReactionsAll || !r.GetAllowCustom() {
			t.Errorf("%s: available reactions %v, want chatReactionsAll with allow_custom", name, r)
		}
	}

	t.Run("basic group", func(t *testing.T) {
		chatId := createChat(ctx, t, alice, "custom reactions", bob)
		peer := func(u *user) *mtproto.InputPeer {
			return &mtproto.InputPeer{Constructor: u.c.Constructor(mtproto.Predicate_inputPeerChat), ChatId: chatId}
		}
		msgId := send(alice, peer(alice))
		if err := react(bob, peer(bob), msgId); err != nil {
			t.Errorf("a custom emoji in a basic group: %v", err)
		}
		o, err := bob.c.Invoke(ctx, &mtproto.TLMessagesGetFullChat{
			Constructor: bob.c.Constructor(mtproto.Predicate_messages_getFullChat), ChatId: chatId,
		})
		if err != nil {
			t.Fatalf("messages.getFullChat: %v", err)
		}
		allowsCustom("messages.getFullChat", o.(interface {
			To_Messages_ChatFull() *mtproto.Messages_ChatFull
		}).To_Messages_ChatFull().GetFullChat().GetAvailableReactions_FLAGCHATREACTIONS())
	})

	t.Run("megagroup", func(t *testing.T) {
		_, ch := createChannel(ctx, t, alice, "custom reactions", true)
		peer, input := channelInputs(alice, ch)
		msgId := send(alice, peer)
		if err := react(alice, peer, msgId); err != nil {
			t.Errorf("a custom emoji in a megagroup: %v", err)
		}
		o, err := alice.c.Invoke(ctx, &mtproto.TLChannelsGetFullChannel{
			Constructor: alice.c.Constructor(mtproto.Predicate_channels_getFullChannel), Channel: input,
		})
		if err != nil {
			t.Fatalf("channels.getFullChannel: %v", err)
		}
		allowsCustom("channels.getFullChannel", o.(interface {
			To_Messages_ChatFull() *mtproto.Messages_ChatFull
		}).To_Messages_ChatFull().GetFullChat().GetAvailableReactions_FLAGCHATREACTIONS())
	})

	t.Run("broadcast channel", func(t *testing.T) {
		_, ch := createChannel(ctx, t, alice, "custom reactions", false)
		peer, _ := channelInputs(alice, ch)
		msgId := send(alice, peer)
		if err := react(alice, peer, msgId); !mtclient.IsRPCError(err, "REACTION_INVALID") {
			t.Errorf("a custom emoji in a broadcast channel that never chose: %v, want REACTION_INVALID", err)
		}
	})
}
