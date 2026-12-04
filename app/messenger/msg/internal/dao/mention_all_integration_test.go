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
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/msg/internal/dao"
	"github.com/teamgram/teamgram-server/app/messenger/msg/msg/msg"
	chatpb "github.com/teamgram/teamgram-server/app/service/biz/chat/chat"
	"github.com/teamgram/teamgram-server/pkg/channelperm"
	"github.com/teamgram/teamgram-server/pkg/mentionall"
	"github.com/teamgram/teamgram-server/pkg/userbox"
)

// "@all" (task 119, ADR 0076) in msg: the mentions it writes, who it leaves
// out, the right to it and the default rights of a basic group on send.

// lastRow is the last messages row of userId with text.
func (w *world) lastRow(userId int64, text string) (messageRow, bool) {
	w.t.Helper()
	rows := w.messages(userId)
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Text == text {
			return rows[i], true
		}
	}
	return messageRow{}, false
}

// sendChatErr sends text from from to the basic group chat, and returns the
// error of the send.
func (w *world) sendChatErr(from, chat int64, text string) error {
	_, err := w.rpc.MsgSendMessageV2(context.Background(), &msg.TLMsgSendMessageV2{
		UserId: from, AuthKeyId: from * 10, PeerType: mtproto.PEER_CHAT, PeerId: chat,
		Message: []*msg.OutboxMessage{outbox(textMessage(from, mtproto.MakePeerChat(chat), text))},
	})
	return err
}

// The members' copies of a basic group's "@all" are mentions, counted in
// their dialogs; the author's own, a bot's and a hidden member's are not.
// "@allison" and a forward of "@all" mention nobody.
func TestMentionAllBasicGroup(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	a, b, c, bot, ghost := newUser(), newUser(), newUser(), newUser(), newUser()
	chat := newChat()
	w.basicGroupRows(chat, a, b, c, bot, ghost)
	w.users.bots[bot] = true
	w.chats.bots[[2]int64{chat, bot}] = true
	w.chats.hidden[[2]int64{chat, ghost}] = true

	all := fmt.Sprintf("hi @all, %d", randomId())
	w.send(a, mtproto.PEER_CHAT, chat, all)
	w.pub.drain()
	for _, u := range []int64{b, c} {
		r, ok := w.lastRow(u, all)
		if !ok || !r.Mentioned || !r.MediaUnread {
			t.Errorf("member %d: %+v", u, r)
		}
		if d := w.dialog(u, mtproto.PEER_CHAT, chat); d.UnreadMentions != 1 {
			t.Errorf("member %d: unread_mentions_count %d", u, d.UnreadMentions)
		}
	}
	for _, u := range []int64{a, bot, ghost} {
		if r, ok := w.lastRow(u, all); ok && r.Mentioned {
			t.Errorf("%d is mentioned", u)
		}
	}
	// The entity is the mention exactly over "@all", without a user.
	if r, _ := w.lastRow(b, all); !hasMention(t, r.Data, 3, 4) {
		t.Errorf("entities of the copy: %s", r.Data)
	}

	other := fmt.Sprintf("hi @allison %d", randomId())
	w.send(a, mtproto.PEER_CHAT, chat, other)
	fwd := textMessage(a, mtproto.MakePeerChat(chat), "@all from elsewhere")
	fwd.FwdFrom = mtproto.MakeTLMessageFwdHeader(&mtproto.MessageFwdHeader{FromId: mtproto.MakePeerUser(c), Date: 1}).To_MessageFwdHeader()
	w.sendChat(a, chat, fwd)
	w.pub.drain()
	for _, text := range []string{other, "@all from elsewhere"} {
		if r, ok := w.lastRow(b, text); !ok || r.Mentioned {
			t.Errorf("%q: %+v", text, r)
		}
	}
	if d := w.dialog(b, mtproto.PEER_CHAT, chat); d.UnreadMentions != 1 {
		t.Errorf("unread_mentions_count %d after @allison and the forward", d.UnreadMentions)
	}
}

// hasMention tells whether the stored message data has a
// messageEntityMention without a user at offset, of length.
func hasMention(t *testing.T, data string, offset, length int32) bool {
	t.Helper()
	var m mtproto.Message
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		t.Fatal(err)
	}
	for _, e := range m.GetEntities() {
		if e.GetPredicateName() == mtproto.Predicate_messageEntityMention && e.GetUserId_INT64() == 0 &&
			e.GetOffset() == offset && e.GetLength() == length {
			return true
		}
	}
	return false
}

// The default rights of a basic group hold its members on send (task 119):
// mention_all leaves "@all" to the admins, send_plain refuses a text with
// its own error; an admin is free of both.
func TestBasicGroupRightsOnSend(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	a, b, c := newUser(), newUser(), newUser()
	chat := newChat()
	w.basicGroupRows(chat, a, b, c)
	w.chats.admins[[2]int64{chat, c}] = true

	w.chats.defaults[chat] = mtproto.MakeTLChatBannedRights(&mtproto.ChatBannedRights{MentionAll: true, UntilDate: 1 << 30}).To_ChatBannedRights()
	if err := w.sendChatErr(b, chat, "@all please"); fmt.Sprint(err) != fmt.Sprint(channelperm.ErrChatSendMentionAllForbidden) {
		t.Errorf("a member's @all: %v", err)
	}
	if err := w.sendChatErr(b, chat, "no mention"); err != nil {
		t.Errorf("a member's text: %v", err)
	}
	if err := w.sendChatErr(c, chat, "@all from an admin"); err != nil {
		t.Errorf("an admin's @all: %v", err)
	}
	w.pub.drain()
	if r, ok := w.lastRow(b, "@all from an admin"); !ok || !r.Mentioned {
		t.Errorf("the admin's @all: %+v", r)
	}

	w.chats.defaults[chat] = mtproto.MakeTLChatBannedRights(&mtproto.ChatBannedRights{SendPlain: true, UntilDate: 1 << 30}).To_ChatBannedRights()
	if err := w.sendChatErr(b, chat, "plain"); fmt.Sprint(err) != fmt.Sprint(mtproto.ErrChatSendPlainForbidden) {
		t.Errorf("send_plain: %v", err)
	}
	w.chats.defaults[chat] = mtproto.MakeTLChatBannedRights(&mtproto.ChatBannedRights{SendMessages: true, UntilDate: 1 << 30}).To_ChatBannedRights()
	if err := w.sendChatErr(b, chat, "muted"); fmt.Sprint(err) != fmt.Sprint(mtproto.ErrChatWriteForbidden) {
		t.Errorf("send_messages: %v", err)
	}
	if err := w.sendChatErr(c, chat, "an admin writes"); err != nil {
		t.Errorf("an admin: %v", err)
	}
	if _, err := w.schedule(b, mtproto.PEER_CHAT, chat, int32(time.Now().Unix()+3600), "scheduled"); fmt.Sprint(err) != fmt.Sprint(mtproto.ErrChatWriteForbidden) {
		t.Errorf("a schedule under send_messages: %v", err)
	}
}

// A scheduled "@all" whose sender lost the right before it went out goes
// out without the mention (decision 7 of the brief): nobody is there to
// be told otherwise.
func TestMentionAllScheduledLosesRight(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	a, b := newUser(), newUser()
	chat := newChat()
	w.basicGroupRows(chat, a, b)
	text := fmt.Sprintf("later @all %d", randomId())
	ids := w.mustSchedule(a, mtproto.PEER_CHAT, chat, int32(time.Now().Unix()+3600), text)
	w.chats.defaults[chat] = mtproto.MakeTLChatBannedRights(&mtproto.ChatBannedRights{MentionAll: true, UntilDate: 1 << 30}).To_ChatBannedRights()
	w.makeDue(ids...)
	w.startWorkers(1)
	w.waitQueue(a)
	w.pub.drain()
	r, ok := w.lastRow(b, text)
	if !ok {
		t.Fatal("the scheduled message did not go out")
	}
	if r.Mentioned {
		t.Error("it mentions everyone without the right")
	}
}

// supergroup is a supergroup of creator with members, whose rows were
// written at date 1.
func (w *world) supergroup(creator int64, members ...int64) int64 {
	w.t.Helper()
	id := w.newChannelRow(creator, false)
	for _, m := range members {
		w.member(id, m, channelperm.RoleMember)
	}
	w.exec("UPDATE channels SET participants_count = ? WHERE id = ?", 1+len(members), id)
	return id
}

// sendChannelText sends text from from to the channel, queued as a
// scheduled message is when queued.
func (w *world) sendChannelText(from, channelId int64, m *mtproto.Message, queued bool) ([]dao.ChannelSent, []int32, error) {
	var (
		sent []dao.ChannelSent
		all  []int32
	)
	mentionall.Mark(m)
	_, err := w.d.RunBox(context.Background(), from, nil, func(b *userbox.Box) error {
		var err error
		sent, _, all, _, err = w.d.SendChannel(b, channelId, []dao.Outgoing{{RandomId: randomId(), Message: m}}, "", queued)
		return err
	})
	return sent, all, err
}

// mentionRows are the users with a row of channel_message_mentions of
// message id, in order.
func (w *world) mentionRows(channelId int64, id int32) []int64 {
	w.t.Helper()
	rows, err := w.check.Query("SELECT user_id FROM channel_message_mentions WHERE channel_id = ? AND message_id = ? ORDER BY user_id", channelId, id)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var u int64
		if err = rows.Scan(&u); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, u)
	}
	if err = rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

// A supergroup's "@all" writes a mention row for each member in it but the
// author, a bot, a hidden member and one who left; the push names the
// message. A forward, "@allison" and the comments of a post write none.
func TestMentionAllSupergroup(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	a, b, c, bot, ghost, gone := newUser(), newUser(), newUser(), newUser(), newUser(), newUser()
	ch := w.supergroup(a, b, c, bot, ghost, gone)
	w.exec("INSERT INTO users (id, access_hash, phone, country_code, first_name, is_bot) VALUES (?, 1, ?, 'US', 'Bot', 1)", bot, fmt.Sprint("1999", bot))
	w.exec("UPDATE channel_participants SET hidden = 1 WHERE channel_id = ? AND user_id = ?", ch, ghost)
	w.exec("UPDATE channel_participants SET state = ? WHERE channel_id = ? AND user_id = ?", channelperm.StateLeft, ch, gone)

	sent, all, err := w.sendChannelText(a, ch, textMessage(a, mtproto.MakePeerChannel(ch), "hi @all"), false)
	if err != nil {
		t.Fatal(err)
	}
	id := sent[0].Message.GetId()
	want := []int64{b, c}
	slices.Sort(want)
	if got := w.mentionRows(ch, id); !slices.Equal(got, want) {
		t.Errorf("mention rows %v, want %v", got, want)
	}
	if !slices.Equal(all, []int32{id}) {
		t.Errorf("mention_all of the push %v, want [%d]", all, id)
	}

	for _, m := range []*mtproto.Message{
		textMessage(a, mtproto.MakePeerChannel(ch), "hi @allison"),
		func() *mtproto.Message {
			m := textMessage(a, mtproto.MakePeerChannel(ch), "@all forwarded")
			m.FwdFrom = mtproto.MakeTLMessageFwdHeader(&mtproto.MessageFwdHeader{FromId: mtproto.MakePeerUser(c), Date: 1}).To_MessageFwdHeader()
			return m
		}(),
	} {
		sent, all, err := w.sendChannelText(a, ch, m, false)
		if err != nil {
			t.Fatal(err)
		}
		if rows := w.mentionRows(ch, sent[0].Message.GetId()); len(rows) != 0 || len(all) != 0 {
			t.Errorf("%q: rows %v, mention_all %v", m.GetMessage(), rows, all)
		}
	}
}

// The comments of a post are no group of their own: "@all" there mentions
// nobody (owner's decision 3), while in the discussion group itself it does.
func TestMentionAllNotInComments(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	owner, member := newUser(), newUser()
	channelId := w.newChannelOf(owner)
	groupId := w.supergroup(owner, member)
	_, copyId := w.linkedPost(owner, channelId, groupId)

	reply := textMessage(owner, mtproto.MakePeerChannel(groupId), "@all look")
	reply.ReplyTo = mtproto.MakeTLMessageReplyHeader(&mtproto.MessageReplyHeader{
		ReplyToMsgId:           copyId,
		ReplyToMsgId_INT32:     copyId,
		ReplyToMsgId_FLAGINT32: mtproto.MakeFlagsInt32(copyId),
	}).To_MessageReplyHeader()
	sent, all, err := w.sendChannelText(owner, groupId, reply, false)
	if err != nil {
		t.Fatal(err)
	}
	if rows := w.mentionRows(groupId, sent[0].Message.GetId()); len(rows) != 0 || len(all) != 0 {
		t.Errorf("a comment's @all: rows %v, mention_all %v", rows, all)
	}
	sent, all, err = w.sendChannelText(owner, groupId, textMessage(owner, mtproto.MakePeerChannel(groupId), "@all in the group"), false)
	if err != nil {
		t.Fatal(err)
	}
	if rows := w.mentionRows(groupId, sent[0].Message.GetId()); !slices.Equal(rows, []int64{member}) || len(all) != 1 {
		t.Errorf("the group's @all: rows %v, mention_all %v", rows, all)
	}
}

// The right to "@all" in a supergroup: the default rights and a member's own
// restriction forbid it, an admin is free of them, a group above
// mentionall.MaxMembers refuses it to all; a queued message goes out
// without the mention instead.
func TestMentionAllSupergroupRights(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	a, b, c := newUser(), newUser(), newUser()
	ch := w.supergroup(a, b, c)
	text := func(from int64) *mtproto.Message { return textMessage(from, mtproto.MakePeerChannel(ch), "@all") }
	forbidden := fmt.Sprint(channelperm.ErrChatSendMentionAllForbidden)

	w.exec("UPDATE channels SET default_banned_rights = ? WHERE id = ?", channelperm.MentionAllBanned, ch)
	if _, _, err := w.sendChannelText(b, ch, text(b), false); fmt.Sprint(err) != forbidden {
		t.Errorf("default rights: %v", err)
	}
	if sent, all, err := w.sendChannelText(b, ch, text(b), true); err != nil || len(all) != 0 || len(w.mentionRows(ch, sent[0].Message.GetId())) != 0 {
		t.Errorf("queued without the right: %v, mention_all %v", err, all)
	}
	w.exec("UPDATE channel_participants SET role = ?, admin_rights = ? WHERE channel_id = ? AND user_id = ?", channelperm.RoleAdmin, mtproto.ADMIN_PIN_MESSAGES, ch, c)
	if _, all, err := w.sendChannelText(c, ch, text(c), false); err != nil || len(all) != 1 {
		t.Errorf("an admin: %v, mention_all %v", err, all)
	}

	w.exec("UPDATE channels SET default_banned_rights = 0 WHERE id = ?", ch)
	w.exec("UPDATE channel_participants SET banned_rights = ?, until_date = 0 WHERE channel_id = ? AND user_id = ?", channelperm.MentionAllBanned, ch, b)
	if _, _, err := w.sendChannelText(b, ch, text(b), false); fmt.Sprint(err) != forbidden {
		t.Errorf("own restriction: %v", err)
	}

	w.exec("UPDATE channels SET participants_count = ? WHERE id = ?", mentionall.MaxMembers+1, ch)
	if _, _, err := w.sendChannelText(a, ch, text(a), false); fmt.Sprint(err) != forbidden {
		t.Errorf("above the limit: %v", err)
	}
}

// An edit may not add "@all" without the right, but a message that has it
// already stays its author's to correct.
func TestMentionAllEdit(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	a, b := newUser(), newUser()
	ch := w.supergroup(a, b)
	send := func(text string) int32 {
		sent, _, err := w.sendChannelText(b, ch, textMessage(b, mtproto.MakePeerChannel(ch), text), false)
		if err != nil {
			t.Fatal(err)
		}
		return sent[0].Message.GetId()
	}
	with, without := send("at 5 @all"), send("at 5")
	w.exec("UPDATE channels SET default_banned_rights = ? WHERE id = ?", channelperm.MentionAllBanned, ch)
	edit := func(id int32, text string) error {
		_, err := w.d.RunBox(t.Context(), b, nil, func(box *userbox.Box) error {
			_, err := w.d.EditChannel(box, ch, id, textMessage(b, mtproto.MakePeerChannel(ch), text))
			return err
		})
		return err
	}
	if err := edit(with, "at 6 @all"); err != nil {
		t.Errorf("a correction: %v", err)
	}
	if err := edit(without, "at 6 @all"); fmt.Sprint(err) != fmt.Sprint(channelperm.ErrChatSendMentionAllForbidden) {
		t.Errorf("an added @all: %v", err)
	}
}

// A supergroup made of a basic group keeps its default rights, mention_all
// (bit 31, the sign of the int column) with them.
func TestMigratedChatKeepsMentionAll(t *testing.T) {
	w := newWorld(t, boxDSN(""), 0)
	ctx := context.Background()
	a, b := newUser(), newUser()
	chatId := newChat()
	w.chats.members[chatId] = []int64{a, b}
	w.chats.defaults[chatId] = mtproto.MakeTLChatBannedRights(&mtproto.ChatBannedRights{MentionAll: true, SendPolls: true, UntilDate: math.MaxInt32}).To_ChatBannedRights()
	w.exec("INSERT INTO chats (id, creator_user_id, access_hash, random_id, participant_count, title) VALUES (?, ?, 1, ?, 2, 'chat')", chatId, a, randomId())
	chat, err := w.chats.ChatGetMutableChat(ctx, &chatpb.TLChatGetMutableChat{ChatId: chatId})
	if err != nil {
		t.Fatal(err)
	}
	var channelId int64
	if _, err = w.d.RunBox(ctx, a, nil, func(box *userbox.Box) error {
		m, err := w.d.MigrateChat(box, chat, randomId())
		if err != nil {
			return err
		}
		channelId = m.ChannelId
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var rights int32
	if err = w.check.QueryRow("SELECT default_banned_rights FROM channels WHERE id = ?", channelId).Scan(&rights); err != nil {
		t.Fatal(err)
	}
	if want := channelperm.MentionAllBanned | mtproto.BANNED_SEND_POLLS; rights != want {
		t.Errorf("default_banned_rights %x, want %x", uint32(rights), uint32(want))
	}
}
