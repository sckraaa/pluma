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
	"fmt"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// "@all" in a group (task 119, ADR 0076): every member but the author and
// the bots gets the message as a mention of its own, which comes through a
// mute; "@allison" and a forward mention nobody; the default rights may
// leave "@all" to the admins.

// mentionAllFixture is a group of Alice (its creator) with Bob, Carol and a
// bot in privacy mode. Bob has muted the group; his phone, offline, has a
// push device.
type mentionAllFixture struct {
	alice, bob, carol, bot *user
	botName                string
	botState               *mtproto.TLUpdatesState
	bobDev                 *device
	peer                   func(u *user) *mtproto.InputPeer
	// promote makes u an admin of the group.
	promote func(u *user)
	// restrict sets u's own restriction in a supergroup.
	restrict func(u *user, r *mtproto.ChatBannedRights)
}

func newMentionAllFixture(ctx context.Context, t *testing.T, megagroup bool) *mentionAllFixture {
	t.Helper()
	phones := testPhones(t, 3)
	f := &mentionAllFixture{
		alice: login(ctx, t, phones[0], "Alice"),
		bob:   login(ctx, t, phones[1], "Bob"),
		carol: login(ctx, t, phones[2], "Carol"),
	}
	bobPhone := signedIn(ctx, t, phones[1], "Bob")
	getState(ctx, t, f.bob) // asks for pushed updates, as clients do
	f.bobDev = registerDevice(ctx, t, bobPhone.c, 2)
	f.botName = fmt.Sprintf("e2e%dbot", randomID()&0xffffff)
	f.bot = botLoggedIn(ctx, t, phones[0], f.botName)
	toBot := inputUserOfPeer(f.alice.c, resolveBot(ctx, t, f.alice, f.botName))

	title := fmt.Sprintf("all %d", randomID())
	if megagroup {
		_, ch := createChannel(ctx, t, f.alice, title, true)
		_, input := channelInputs(f.alice, ch)
		inviteToChannel(ctx, t, f.alice, input, f.bob, f.carol)
		if _, err := f.alice.c.Invoke(ctx, &mtproto.TLChannelsInviteToChannelC9E33D54{
			Constructor: f.alice.c.Constructor(mtproto.Predicate_channels_inviteToChannelC9E33D54),
			Channel:     input,
			Users:       []*mtproto.InputUser{toBot},
		}); err != nil {
			t.Fatalf("channels.inviteToChannel (bot): %v", err)
		}
		f.peer = func(u *user) *mtproto.InputPeer {
			p, _ := channelInputs(u, ch)
			return p
		}
		f.promote = func(u *user) {
			if _, err := f.alice.c.Invoke(ctx, &mtproto.TLChannelsEditAdmin{
				Constructor: f.alice.c.Constructor(mtproto.Predicate_channels_editAdmin),
				Channel:     input,
				UserId:      inputUserOf(ctx, t, f.alice, u),
				AdminRights: &mtproto.ChatAdminRights{Constructor: f.alice.c.Constructor(mtproto.Predicate_chatAdminRights), PinMessages: true},
			}); err != nil {
				t.Fatalf("channels.editAdmin: %v", err)
			}
		}
		f.restrict = func(u *user, r *mtproto.ChatBannedRights) {
			r.Constructor = f.alice.c.Constructor(mtproto.Predicate_chatBannedRights)
			who := inputUserOf(ctx, t, f.alice, u)
			if _, err := f.alice.c.Invoke(ctx, &mtproto.TLChannelsEditBanned{
				Constructor:  f.alice.c.Constructor(mtproto.Predicate_channels_editBanned),
				Channel:      input,
				Participant:  &mtproto.InputPeer{Constructor: f.alice.c.Constructor(mtproto.Predicate_inputPeerUser), UserId: who.UserId, AccessHash: who.AccessHash},
				BannedRights: r,
			}); err != nil {
				t.Fatalf("channels.editBanned: %v", err)
			}
		}
	} else {
		chatId := createChat(ctx, t, f.alice, title, f.bob, f.carol)
		if _, err := f.alice.c.Invoke(ctx, &mtproto.TLMessagesAddChatUserCBC6D107{
			Constructor: f.alice.c.Constructor(mtproto.Predicate_messages_addChatUserCBC6D107),
			ChatId:      chatId, UserId: toBot, FwdLimit: 50,
		}); err != nil {
			t.Fatalf("messages.addChatUser (bot): %v", err)
		}
		f.peer = func(u *user) *mtproto.InputPeer { return chatPeer(u, chatId) }
		f.promote = func(u *user) { editChatAdmin(ctx, t, f.alice, chatId, inputUserOf(ctx, t, f.alice, u), true) }
	}
	if _, err := f.bob.c.Invoke(ctx, &mtproto.TLAccountUpdateNotifySettings{
		Constructor: f.bob.c.Constructor(mtproto.Predicate_account_updateNotifySettings),
		Peer:        &mtproto.InputNotifyPeer{Constructor: f.bob.c.Constructor(mtproto.Predicate_inputNotifyPeer), Peer: f.peer(f.bob)},
		Settings: &mtproto.InputPeerNotifySettings{
			Constructor: f.bob.c.Constructor(mtproto.Predicate_inputPeerNotifySettings),
			MuteUntil:   wrapperspb.Int32(math.MaxInt32),
		},
	}); err != nil {
		t.Fatalf("account.updateNotifySettings: %v", err)
	}
	f.botState = getState(ctx, t, f.bot)
	offline(t, bobPhone.c)
	return f
}

// send sends text from u to the group.
func (f *mentionAllFixture) send(ctx context.Context, u *user, text string) (int32, error) {
	o, err := u.c.Invoke(ctx, &mtproto.TLMessagesSendMessage{
		Constructor: u.c.Constructor(mtproto.Predicate_messages_sendMessage),
		Peer:        f.peer(u),
		Message:     text,
		RandomId:    randomID(),
	})
	if err != nil {
		return 0, err
	}
	if up, ok := o.(interface{ To_Updates() *mtproto.Updates }); ok {
		for _, x := range up.To_Updates().GetUpdates() {
			switch x.GetPredicateName() {
			case mtproto.Predicate_updateNewMessage, mtproto.Predicate_updateNewChannelMessage:
				return x.GetMessage_MESSAGE().GetId(), nil
			}
		}
	}
	return 0, fmt.Errorf("the send answered without the message: %v", o)
}

// setDefaults sets the default rights of the group by alice, as a patched
// client sends them: with mention_all_known.
func (f *mentionAllFixture) setDefaults(ctx context.Context, t *testing.T, r *mtproto.ChatBannedRights) *mtproto.Updates {
	t.Helper()
	r.Constructor = f.alice.c.Constructor(mtproto.Predicate_chatBannedRights)
	o, err := f.alice.c.Invoke(ctx, &mtproto.TLMessagesEditChatDefaultBannedRights{
		Constructor:  f.alice.c.Constructor(mtproto.Predicate_messages_editChatDefaultBannedRights),
		Peer:         f.peer(f.alice),
		BannedRights: r,
	})
	if err != nil {
		t.Fatalf("messages.editChatDefaultBannedRights %v: %v", r, err)
	}
	return updatesOf(t, "messages.editChatDefaultBannedRights", o)
}

// waitUnreadMentions waits until u's dialog with the group has want unread
// mentions: the copies of a basic group arrive with inbox events after the
// sender's answer.
func waitUnreadMentions(ctx context.Context, t *testing.T, u *user, peer *mtproto.InputPeer, want int32) {
	t.Helper()
	n := unreadMentions(ctx, t, u, peer)
	for deadline := time.Now().Add(30 * time.Second); n != want && time.Now().Before(deadline); n = unreadMentions(ctx, t, u, peer) {
		time.Sleep(200 * time.Millisecond)
	}
	if n != want {
		t.Fatalf("%s: unread_mentions_count %d, want %d", u.self.GetFirstName().GetValue(), n, want)
	}
}

// textPush matches an Android push that shows text.
func textPush(text string) func(map[string]any) bool {
	return func(p map[string]any) bool {
		args, _ := p["loc_args"].([]any)
		return slices.Contains(args, any(text))
	}
}

// mentionPush matches an Android push of a message with text that mentions
// its recipient.
func mentionPush(text string) func(map[string]any) bool {
	return func(p map[string]any) bool {
		custom, _ := p["custom"].(map[string]any)
		return custom["mention"] == float64(1) && textPush(text)(p)
	}
}

func testMentionAll(t *testing.T, megagroup bool) {
	if fakePushAddr == "" {
		t.Skip("PLUMA_E2E_FAKEPUSH is not set: the stand pushes to the real providers")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	f := newMentionAllFixture(ctx, t, megagroup)
	bobPeer, carolPeer := f.peer(f.bob), f.peer(f.carol)

	quiet := fmt.Sprintf("quiet %d", randomID())
	if _, err := f.send(ctx, f.alice, quiet); err != nil {
		t.Fatalf("send: %v", err)
	}
	all := fmt.Sprintf("hi @all %d", randomID())
	id, err := f.send(ctx, f.alice, all)
	if err != nil {
		t.Fatalf("send @all: %v", err)
	}
	command := "/help@" + f.botName
	if _, err = f.send(ctx, f.alice, command); err != nil {
		t.Fatalf("send the command: %v", err)
	}

	var carolAllId int32 // Carol's id of the message
	t.Run("every member is mentioned", func(t *testing.T) {
		for _, c := range []struct {
			u    *user
			peer *mtproto.InputPeer
		}{{f.bob, bobPeer}, {f.carol, carolPeer}} {
			waitUnreadMentions(ctx, t, c.u, c.peer, 1)
			ids := unreadMentionIds(ctx, t, c.u, c.peer)
			if len(ids) != 1 {
				t.Fatalf("%s: messages.getUnreadMentions %v", c.u.self.GetFirstName().GetValue(), ids)
			}
			if c.u == f.carol {
				carolAllId = ids[0]
			}
			if !megagroup {
				continue // the ids of a basic group are each member's own
			}
			if ids[0] != id {
				t.Fatalf("%s: messages.getUnreadMentions %v, want %d", c.u.self.GetFirstName().GetValue(), ids, id)
			}
		}
		if n := unreadMentions(ctx, t, f.alice, f.peer(f.alice)); n != 0 {
			t.Errorf("the author has %d unread mentions", n)
		}
	})

	t.Run("the push comes through the mute", func(t *testing.T) {
		waitPush(ctx, t, f.bobDev, "the @all message", mentionPush(all))
		// The message before it, which mentions nobody, stays muted.
		noPush(t, f.bobDev, "a message of the muted group without a mention", textPush(quiet))
	})

	t.Run("not the bots", func(t *testing.T) {
		if megagroup {
			rows := stackSQL(t, "SELECT user_id FROM channel_message_mentions WHERE channel_id = "+
				strconv.FormatInt(bobPeer.GetChannelId(), 10)+" AND message_id = "+strconv.Itoa(int(id))+" ORDER BY user_id")
			want := []int64{f.bob.self.GetId(), f.carol.self.GetId()}
			slices.Sort(want)
			if rows != strconv.FormatInt(want[0], 10)+"\n"+strconv.FormatInt(want[1], 10) {
				t.Fatalf("mention rows %q, want Bob and Carol", rows)
			}
		}
		if megagroup {
			return
		}
		// A bot in privacy mode gets the command for it and not the @all,
		// which does not mention it.
		waitUpdate(ctx, t, f.bot, mtproto.Predicate_updateNewMessage, func(u *mtproto.Update) bool {
			return u.GetMessage_MESSAGE().GetMessage() == command
		})
		seen := map[string]bool{}
		for _, m := range differenceOnce(ctx, t, f.bot, f.botState).GetNewMessages() {
			seen[m.GetMessage()] = true
		}
		if !seen[command] || seen[all] {
			t.Fatalf("the bot's messages: %v", seen)
		}
	})

	t.Run("@allison and a forward mention nobody", func(t *testing.T) {
		if _, err := f.send(ctx, f.alice, fmt.Sprintf("hi @allison %d", randomID())); err != nil {
			t.Fatalf("send: %v", err)
		}
		if _, err := f.carol.c.Invoke(ctx, &mtproto.TLMessagesForwardMessages{
			Constructor: f.carol.c.Constructor(mtproto.Predicate_messages_forwardMessages),
			FromPeer:    carolPeer,
			Id:          []int32{carolAllId},
			RandomId:    []int64{randomID()},
			ToPeer:      carolPeer,
		}); err != nil {
			t.Fatalf("messages.forwardMessages: %v", err)
		}
		last := fmt.Sprintf("last %d", randomID())
		if _, err := f.send(ctx, f.carol, last); err != nil {
			t.Fatalf("send: %v", err)
		}
		kind := mtproto.Predicate_updateNewMessage
		if megagroup {
			kind = mtproto.Predicate_updateNewChannelMessage
		}
		waitUpdate(ctx, t, f.bob, kind, func(u *mtproto.Update) bool { return u.GetMessage_MESSAGE().GetMessage() == last })
		waitUnreadMentions(ctx, t, f.bob, bobPeer, 1)
	})

	t.Run("admins only", func(t *testing.T) {
		u := f.setDefaults(ctx, t, &mtproto.ChatBannedRights{MentionAllKnown: true, MentionAll: true})
		for _, c := range u.GetChats() {
			if r := c.GetDefaultBannedRights(); r != nil && (!r.GetMentionAll() || r.GetMentionAllKnown()) {
				t.Fatalf("the group's default rights %v, want mention_all without the marker", r)
			}
		}
		if _, err := f.send(ctx, f.carol, "@all please"); !mtclient.IsRPCError(err, "CHAT_SEND_MENTION_ALL_FORBIDDEN") {
			t.Fatalf("a member's @all: %v, want CHAT_SEND_MENTION_ALL_FORBIDDEN", err)
		}
		if _, err := f.send(ctx, f.carol, "no mention, fine"); err != nil {
			t.Fatalf("a member's plain message: %v", err)
		}
		if _, err := f.send(ctx, f.alice, "@all from the creator"); err != nil {
			t.Fatalf("the creator's @all: %v", err)
		}
		f.promote(f.bob)
		if _, err := f.send(ctx, f.bob, "@all from an admin"); err != nil {
			t.Fatalf("an admin's @all: %v", err)
		}
		// A client that does not know the flag keeps it as it is.
		f.setDefaults(ctx, t, &mtproto.ChatBannedRights{SendPolls: true})
		if _, err := f.send(ctx, f.carol, "@all again"); !mtclient.IsRPCError(err, "CHAT_SEND_MENTION_ALL_FORBIDDEN") {
			t.Fatalf("after an edit without the marker: %v, want CHAT_SEND_MENTION_ALL_FORBIDDEN", err)
		}
		f.setDefaults(ctx, t, &mtproto.ChatBannedRights{MentionAllKnown: true})
		if _, err := f.send(ctx, f.carol, "@all allowed again"); err != nil {
			t.Fatalf("@all allowed again: %v", err)
		}
		if f.restrict == nil {
			return // a basic group has no restriction of one member
		}
		f.restrict(f.carol, &mtproto.ChatBannedRights{MentionAllKnown: true, MentionAll: true})
		if _, err := f.send(ctx, f.carol, "@all restricted"); !mtclient.IsRPCError(err, "CHAT_SEND_MENTION_ALL_FORBIDDEN") {
			t.Fatalf("a restricted member's @all: %v, want CHAT_SEND_MENTION_ALL_FORBIDDEN", err)
		}
	})
}

func TestMentionAllBasicGroup(t *testing.T) { testMentionAll(t, false) }

func TestMentionAllSupergroup(t *testing.T) { testMentionAll(t, true) }

// A basic group's default rights hold its members to them, as a
// supergroup's do (task 119): send_plain refuses a text, send_messages any
// message; the creator and the admins are free of them.
func TestBasicGroupDefaultRightsOnSend(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	phones := testPhones(t, 3)
	alice := login(ctx, t, phones[0], "Alice")
	bob := login(ctx, t, phones[1], "Bob")
	carol := login(ctx, t, phones[2], "Carol")
	chatId := createChat(ctx, t, alice, fmt.Sprintf("rights %d", randomID()), bob, carol)
	editChatAdmin(ctx, t, alice, chatId, inputUserOf(ctx, t, alice, carol), true)
	send := func(u *user, text string) error {
		_, err := u.c.Invoke(ctx, &mtproto.TLMessagesSendMessage{
			Constructor: u.c.Constructor(mtproto.Predicate_messages_sendMessage),
			Peer:        chatPeer(u, chatId), Message: text, RandomId: randomID(),
		})
		return err
	}
	defaults := func(r *mtproto.ChatBannedRights) {
		r.Constructor = alice.c.Constructor(mtproto.Predicate_chatBannedRights)
		if _, err := alice.c.Invoke(ctx, &mtproto.TLMessagesEditChatDefaultBannedRights{
			Constructor:  alice.c.Constructor(mtproto.Predicate_messages_editChatDefaultBannedRights),
			Peer:         chatPeer(alice, chatId),
			BannedRights: r,
		}); err != nil {
			t.Fatalf("messages.editChatDefaultBannedRights: %v", err)
		}
	}

	if err := send(bob, "free"); err != nil {
		t.Fatalf("a member without restrictions: %v", err)
	}
	defaults(&mtproto.ChatBannedRights{SendPlain: true})
	if err := send(bob, "plain"); !mtclient.IsRPCError(err, "CHAT_SEND_PLAIN_FORBIDDEN") {
		t.Errorf("send_plain: %v, want CHAT_SEND_PLAIN_FORBIDDEN", err)
	}
	defaults(&mtproto.ChatBannedRights{SendMessages: true})
	if err := send(bob, "muted"); !mtclient.IsRPCError(err, "CHAT_WRITE_FORBIDDEN") {
		t.Errorf("send_messages: %v, want CHAT_WRITE_FORBIDDEN", err)
	}
	if err := send(carol, "an admin writes"); err != nil {
		t.Errorf("an admin: %v", err)
	}
	if err := send(alice, "the creator writes"); err != nil {
		t.Errorf("the creator: %v", err)
	}
}
