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

package dao

import (
	"context"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/push/internal/core"
	channelpb "github.com/teamgram/teamgram-server/app/service/biz/channel/channel"
	channel_client "github.com/teamgram/teamgram-server/app/service/biz/channel/client"
	user_client "github.com/teamgram/teamgram-server/app/service/biz/user/client"
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
)

type recipientsChannel struct {
	channel_client.ChannelClient
	members []int64
}

func (c *recipientsChannel) ChannelGetMemberIdList(context.Context, *channelpb.TLChannelGetMemberIdList) (*channelpb.Vector_Long, error) {
	return &channelpb.Vector_Long{Datas: c.members}, nil
}

func (c *recipientsChannel) ChannelGetMutableChannel(context.Context, *channelpb.TLChannelGetMutableChannel) (*channelpb.MutableChannel, error) {
	return &channelpb.MutableChannel{Channel: &channelpb.ImmutableChannel{Id: 100, Megagroup: true}}, nil
}

// recipientsUser answers as biz user does: the rows of the ids asked for.
type recipientsUser struct {
	user_client.UserClient
}

func (recipientsUser) UserGetMutableUsersV2(_ context.Context, in *user.TLUserGetMutableUsersV2) (*mtproto.MutableUsers, error) {
	out := &mtproto.MutableUsers{}
	for _, id := range in.Id {
		out.Users = append(out.Users, mtproto.MakeTLImmutableUser(&mtproto.ImmutableUser{
			User: mtproto.MakeTLUserData(&mtproto.UserData{Id: id, AccessHash: id * 10, FirstName: "User", UserType: user.UserTypeRegular}).To_UserData(),
		}).To_ImmutableUser())
	}
	return out, nil
}

// TestRecipientsHaveTheSender: each member's push carries the sender of the
// message, whose name the notification shows.
func TestRecipientsHaveTheSender(t *testing.T) {
	const sender, member = 1, 2
	d := &Channels{Channel: &recipientsChannel{members: []int64{sender, member}}, User: recipientsUser{}}
	m := mtproto.MakeTLMessage(&mtproto.Message{Id: 7, FromId: mtproto.MakePeerUser(sender), PeerId: mtproto.MakePeerChannel(100)}).To_Message()
	events, err := d.Recipients(context.Background(), &core.ChannelEvent{
		ChannelId: 100,
		FromId:    sender,
		Updates:   mtproto.MakeUpdatesByUpdates(mtproto.MakeTLUpdateNewChannelMessage(&mtproto.Update{Message_MESSAGE: m}).To_Update()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].UserId != member {
		t.Fatalf("events %v, want one for the member", events)
	}
	users := events[0].Updates.GetUsers()
	if len(users) != 1 || users[0].GetId() != sender {
		t.Errorf("users of the push: %v, want the sender", users)
	}
}

// mentionAllChannel is a supergroup whose members joined at date 50, but
// member 4 at 200, after the message.
type mentionAllChannel struct {
	recipientsChannel
}

func (c *mentionAllChannel) ChannelGetMutableChannel(context.Context, *channelpb.TLChannelGetMutableChannel) (*channelpb.MutableChannel, error) {
	mc := &channelpb.MutableChannel{Channel: &channelpb.ImmutableChannel{Id: 100, Megagroup: true}}
	for _, id := range c.members {
		date := int64(50)
		if id == 4 {
			date = 200
		}
		mc.Participants = append(mc.Participants, &channelpb.ImmutableChannelParticipant{ChannelId: 100, UserId: id, State: channelpb.StateIn, Date: date})
	}
	return mc, nil
}

// TestRecipientsMentionAll: the "@all" of a message marks it mentioned for
// each member in the group when it was written (task 119), which lets its
// notification through a mute (core.go, n.Mention); one who joined later is
// not mentioned.
func TestRecipientsMentionAll(t *testing.T) {
	const sender = 1
	d := &Channels{Channel: &mentionAllChannel{recipientsChannel{members: []int64{sender, 2, 3, 4}}}, User: recipientsUser{}}
	m := mtproto.MakeTLMessage(&mtproto.Message{Id: 7, Date: 100, FromId: mtproto.MakePeerUser(sender), PeerId: mtproto.MakePeerChannel(100), Message: "@all"}).To_Message()
	events, err := d.Recipients(context.Background(), &core.ChannelEvent{
		ChannelId:  100,
		FromId:     sender,
		MentionAll: []int32{7},
		Updates:    mtproto.MakeUpdatesByUpdates(mtproto.MakeTLUpdateNewChannelMessage(&mtproto.Update{Message_MESSAGE: m}).To_Update()),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]bool{}
	for _, e := range events {
		got[e.UserId] = e.Updates.GetUpdates()[0].GetMessage_MESSAGE().GetMentioned()
	}
	if want := map[int64]bool{2: true, 3: true, 4: false}; len(got) != len(want) || got[2] != want[2] || got[3] != want[3] || got[4] != want[4] {
		t.Fatalf("mentioned by recipient %v, want %v", got, want)
	}
}
