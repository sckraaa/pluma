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
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/msg/msg/msg"
	"github.com/teamgram/teamgram-server/pkg/channelperm"
	"github.com/teamgram/teamgram-server/pkg/mentionall"
)

// The rights of a member of a basic group (task 119). A basic group has the
// default restrictions of its members (chat.default_banned_rights) and no
// restriction of one member; its creator and admins are free of them. So
// tdesktop decides (PeerData::amRestricted, data/data_peer.cpp:1795-1800:
// the creator or an admin is allowed, anyone else is restricted by the
// chat's defaultRestrictions), and so Android (ChatObject.canUserDoAction,
// ChatObject.java:1918-1948: admin rights first, then
// chat.default_banned_rights). The rules are those of a supergroup's member
// with the same defaults, so channelperm decides them.

// chatPerm is the member p of the basic group chat as channelperm reads it.
func chatPerm(chat *mtproto.MutableChat, p *mtproto.ImmutableChatParticipant) (channelperm.Channel, channelperm.Participant) {
	// The flags of chatBannedRights are its low 32 bits; mention_all, bit
	// 31, is the sign of the int32.
	ch := channelperm.Channel{Default: int32(uint32(chat.DefaultBannedRights().ToBannedRights()) &^ uint32(channelperm.MentionAllKnown))}
	part := channelperm.Participant{Role: channelperm.RoleMember, State: channelperm.StateIn}
	switch {
	case p.IsChatMemberCreator():
		part.Role = channelperm.RoleCreator
	case p.IsChatMemberAdmin():
		part.Role = channelperm.RoleAdmin
	}
	return ch, part
}

// checkChatSend checks that the member p of chat may send the messages of
// outBoxList now, each kind of them with its own error, as a member of a
// supergroup is checked (dao.checkSend); a link preview the member may not
// embed is dropped. Service messages record what the chat's own service has
// carried out (a join, a leave) and are not checked.
func checkChatSend(chat *mtproto.MutableChat, p *mtproto.ImmutableChatParticipant, outBoxList []*msg.OutboxMessage) error {
	ch, part := chatPerm(chat, p)
	now := int32(time.Now().Unix())
	for _, outBox := range outBoxList {
		m := outBox.GetMessage()
		if m.GetPredicateName() != mtproto.Predicate_message {
			continue
		}
		for _, a := range channelperm.MessageActions(m) {
			if err := channelperm.Can(ch, part, a, now); err != nil {
				return err
			}
		}
		dropCard(chat, p, m)
	}
	return nil
}

// dropCard drops the link preview of m where the member p of chat may not
// embed links.
func dropCard(chat *mtproto.MutableChat, p *mtproto.ImmutableChatParticipant, m *mtproto.Message) {
	if m.GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaWebPage {
		return
	}
	ch, part := chatPerm(chat, p)
	if channelperm.Can(ch, part, channelperm.EmbedLinks, int32(time.Now().Unix())) != nil {
		m.Media = nil
	}
}

// chatMentionAll tells which messages of outBoxList mention every member of
// chat by "@all" (task 119, ADR 0076): their indexes, nil for none. A member
// the right is denied gets CHAT_SEND_MENTION_ALL_FORBIDDEN; a scheduled
// message (queued) goes out without the mention, as its sender is not there
// to be told (decision 7 of the brief).
func chatMentionAll(chat *mtproto.MutableChat, p *mtproto.ImmutableChatParticipant, outBoxList []*msg.OutboxMessage, queued bool) ([]int, error) {
	var idx []int
	for i, outBox := range outBoxList {
		if mentionall.In(outBox.GetMessage()) {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return nil, nil
	}
	ch, part := chatPerm(chat, p)
	if err := channelperm.Can(ch, part, channelperm.MentionAll, int32(time.Now().Unix())); err != nil {
		if queued {
			return nil, nil
		}
		return nil, err
	}
	return idx, nil
}

// mentionedByAll tells whether the "@all" of a basic group's message
// mentions the member p: one in the group now, neither a bot nor hidden (the
// support ghost, ADR 0048). The sender is not among the recipients.
func mentionedByAll(p *mtproto.ImmutableChatParticipant) bool {
	return p != nil && p.IsChatMemberStateNormal() && !p.IsBot && !p.Hidden
}
