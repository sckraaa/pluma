/*
 * Created from 'scheme.tl' by 'mtprotoc'
 *
 * Copyright (c) 2021-present,  Teamgram Studio (https://teamgram.io).
 *  All rights reserved.
 *
 * Author: teamgramio (teamgram.io@gmail.com)
 */

package core

import (
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/msg/inbox/inbox"
	"github.com/teamgram/teamgram-server/app/messenger/msg/msg/msg"
	"github.com/teamgram/teamgram-server/app/messenger/msg/msg/plugin"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/pkg/mentionall"
	"github.com/teamgram/teamgram-server/pkg/userbox"
)

// MsgEditMessageV2
// msg.editMessageV2 user_id:long auth_key_id:long peer_type:int peer_id:long edit_type:int new_message:OutboxMessage dst_message:MessageBox = Updates;
//
// dst_message names the edited message; the message itself is read in the
// box transaction, the edit is applied to what is stored. EditTypeViaBot is
// a bot's edit in the name of user_id, the sender (checkViaBotEdit); it
// goes as the sender's own edit, which has no time limit here.
func (c *MsgCore) MsgEditMessageV2(in *msg.TLMsgEditMessageV2) (*mtproto.Updates, error) {
	if in.DstMessage == nil || in.NewMessage.GetMessage() == nil {
		c.Logger.Errorf("msg.editMessage - error: request{user_id: %d, peer: %d/%d} without the message", in.GetUserId(), in.GetPeerType(), in.GetPeerId())
		return nil, mtproto.ErrInputRequestInvalid
	}

	if in.EditType == msg.EditTypeViaBot {
		if err := checkViaBotEdit(in); err != nil {
			c.Logger.Errorf("msg.editMessage - error: request{user_id: %d, peer: %d/%d, id: %d}: %v", in.GetUserId(), in.GetPeerType(), in.GetPeerId(), in.DstMessage.GetMessageId(), err)
			return nil, err
		}
	}

	if in.NewMessage.GetScheduleDate() != nil {
		// An edit of a waiting message: it names the message by its queue id
		// and comes with schedule_date always (tdesktop api_editing.cpp,
		// Android SendMessagesHelper). The flag decides, not the date: id is
		// no message of the box even when the date is 0, which is invalid.
		r, err := c.editScheduled(in, in.DstMessage.MessageId)
		if err != nil {
			c.Logger.Errorf("msg.editMessage - error: %v", err)
			return nil, err
		}
		return r, nil
	}
	var (
		rUpdates *mtproto.Updates
		err      error
	)
	switch in.PeerType {
	case mtproto.PEER_USER:
		rUpdates, err = c.editUserMessage(in.UserId, in.AuthKeyId, in.PeerId, in.NewMessage, in.DstMessage.MessageId)
	case mtproto.PEER_CHAT:
		rUpdates, err = c.editChatMessage(in.UserId, in.AuthKeyId, in.PeerId, in.NewMessage, in.DstMessage)
	case mtproto.PEER_CHANNEL:
		rUpdates, err = c.editChannelMessage(in.UserId, in.AuthKeyId, in.PeerId, in.NewMessage, in.DstMessage.MessageId)
	default:
		err = mtproto.ErrPeerIdInvalid
	}
	if err != nil {
		c.Logger.Errorf("msg.editMessage - error: %v", err)
		return nil, err
	}
	return rUpdates, nil
}

// checkViaBotEdit checks an edit of EditTypeViaBot: of a message sent via
// the bot, which stays so. via_bot_id never changes after the send (the
// boxes' applyEdit keeps it), so dst_message, the message as the caller
// read it, says it; the edit names the same bot. A waiting message is
// never a bot's to edit: a bot learns only of sent ones.
func checkViaBotEdit(in *msg.TLMsgEditMessageV2) error {
	bot := in.NewMessage.GetMessage().GetViaBotId()
	switch {
	case bot == nil || bot.GetValue() == 0:
		return mtproto.ErrInputRequestInvalid
	case in.DstMessage.GetMessage().GetViaBotId().GetValue() != bot.GetValue():
		return mtproto.ErrMessageIdInvalid
	case in.NewMessage.GetScheduleDate() != nil:
		return mtproto.ErrInputRequestInvalid
	}
	return nil
}

func (c *MsgCore) editUserMessage(fromUserId, fromAuthKeyId, toUserId int64, editBox *msg.OutboxMessage, id int32) (*mtproto.Updates, error) {
	idHelper := mtproto.NewIDListHelper(fromUserId, toUserId)
	idHelper.PickByMessage(editBox.GetMessage())
	users, err := c.svcCtx.Dao.UserClient.UserGetMutableUsers(c.ctx, &userpb.TLUserGetMutableUsers{
		Id: idHelper.UserIdList,
		To: []int64{fromUserId, toUserId},
	})
	if err != nil {
		return nil, err
	}
	if sender, _ := users.GetImmutableUser(fromUserId); sender == nil || sender.Deleted() {
		return nil, mtproto.ErrInputUserDeactivated
	}
	if peerUser, _ := users.GetImmutableUser(toUserId); peerUser == nil || peerUser.Deleted() {
		return nil, mtproto.ErrInputUserDeactivated
	}
	blocked, err := c.isBlockedBy(fromUserId, toUserId)
	if err != nil {
		return nil, err
	}
	// The connected bot of Telegram Business that serves the chat is told
	// of the edit (task 105).
	businessChat, err := c.svcCtx.Dao.BusinessChatOf(c.ctx, fromUserId, toUserId, users)
	if err != nil {
		return nil, err
	}
	editBox.Message = plugin.RemakeMessage(c.ctx, c.svcCtx.MsgPlugin, editBox.Message, fromUserId, editBox.NoWebpage, func() bool {
		hasBot := false
		users.Visit(func(it *mtproto.ImmutableUser) {
			if it.IsBot() {
				hasBot = true
			}
		})
		return hasBot
	})

	var update *mtproto.Update
	_, err = c.svcCtx.Dao.RunBox(c.ctx, fromUserId, nil, func(b *userbox.Box) error {
		box, edited, err := c.svcCtx.Dao.EditOutgoing(b, mtproto.PEER_USER, toUserId, id, editBox.Message)
		if err != nil {
			return err
		}
		update = edited
		if err = c.svcCtx.Dao.EmitUpdatesNotMe(b, fromUserId, fromAuthKeyId,
			mtproto.MakeUpdatesByUpdatesUsersChats(users.GetUserListByIdList(fromUserId, idHelper.UserIdList...), nil, update)); err != nil {
			return err
		}
		bot, err := c.svcCtx.Dao.BusinessBotTx(b, businessChat)
		if err != nil {
			return err
		}
		if err = c.svcCtx.Dao.EmitBusinessMessages(b, bot, toUserId, true, box.GetMessage()); err != nil {
			return err
		}
		if toUserId == fromUserId || blocked {
			return nil
		}
		return c.svcCtx.Dao.EmitInbox(b, &inbox.TLInboxEditMessageToInboxV2{
			UserId:     toUserId,
			FromId:     fromUserId,
			PeerType:   mtproto.PEER_USER,
			PeerId:     toUserId,
			NewMessage: box,
			Users:      users.GetUserListByIdList(toUserId, idHelper.UserIdList...),
		})
	})
	if err != nil {
		return nil, err
	}
	return mtproto.MakeReplyUpdates(
		func(idList []int64) []*mtproto.User { return users.GetUserListByIdList(fromUserId, idList...) },
		func([]int64) []*mtproto.Chat { return []*mtproto.Chat{} },
		func([]int64) []*mtproto.Chat { return []*mtproto.Chat{} },
		update), nil
}

// editChatMessage edits a message of a basic group; dst is the message as the
// caller read it.
func (c *MsgCore) editChatMessage(fromUserId, fromAuthKeyId, peerChatId int64, editBox *msg.OutboxMessage, dst *mtproto.MessageBox) (*mtproto.Updates, error) {
	id := dst.GetMessageId()
	idHelper := mtproto.NewIDListHelper(fromUserId)
	idHelper.PickByMessage(editBox.GetMessage())
	chat, users, err := c.chatAndUsers(peerChatId, idHelper)
	if err != nil {
		return nil, err
	}
	editor, ok := chat.GetImmutableChatParticipant(fromUserId)
	if !ok {
		return nil, mtproto.ErrChatWriteForbidden
	}
	editBox.Message = plugin.RemakeMessage(c.ctx, c.svcCtx.MsgPlugin, editBox.Message, fromUserId, editBox.NoWebpage, func() bool {
		hasBot := false
		chat.Walk(func(userId int64, participant *mtproto.ImmutableChatParticipant) error {
			if participant.IsBot {
				hasBot = true
			}
			return nil
		})
		return hasBot
	})
	// "@all" an edit adds mentions nobody, as an edit's mention of a user
	// does not, but a member it is denied may not add it (task 119, ADR
	// 0076, p. 5).
	mentionall.Mark(editBox.Message)
	if !mentionall.In(dst.GetMessage()) {
		if _, err = chatMentionAll(chat, editor, []*msg.OutboxMessage{editBox}, false); err != nil {
			return nil, err
		}
	}
	dropCard(chat, editor, editBox.Message)
	recipients := chatRecipients(chat, fromUserId, false)

	var update *mtproto.Update
	_, err = c.svcCtx.Dao.RunBox(c.ctx, fromUserId, nil, func(b *userbox.Box) error {
		box, edited, err := c.svcCtx.Dao.EditOutgoing(b, mtproto.PEER_CHAT, peerChatId, id, editBox.Message)
		if err != nil {
			return err
		}
		update = edited
		if err = c.svcCtx.Dao.EmitUpdatesNotMe(b, fromUserId, fromAuthKeyId,
			mtproto.MakeUpdatesByUpdatesUsersChats(users.For(fromUserId), []*mtproto.Chat{chat.ToUnsafeChat(fromUserId)}, update)); err != nil {
			return err
		}
		for _, userId := range recipients {
			if err = c.svcCtx.Dao.EmitInbox(b, &inbox.TLInboxEditMessageToInboxV2{
				UserId:     userId,
				FromId:     fromUserId,
				PeerType:   mtproto.PEER_CHAT,
				PeerId:     peerChatId,
				NewMessage: box,
				Users:      users.For(userId),
				Chats:      []*mtproto.Chat{chat.ToUnsafeChat(userId)},
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return mtproto.MakeReplyUpdates(
		func(idList []int64) []*mtproto.User { return users.users.GetUserListByIdList(fromUserId, idList...) },
		func([]int64) []*mtproto.Chat { return []*mtproto.Chat{chat.ToUnsafeChat(fromUserId)} },
		func([]int64) []*mtproto.Chat { return nil },
		update), nil
}
