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
	"github.com/teamgram/teamgram-server/pkg/botprivacy"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"
	"math/rand"
	"slices"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/messenger/msg/inbox/inbox"
	"github.com/teamgram/teamgram-server/app/messenger/msg/internal/dao"
	"github.com/teamgram/teamgram-server/app/messenger/msg/msg/msg"
	"github.com/teamgram/teamgram-server/app/messenger/msg/msg/plugin"
	chatpb "github.com/teamgram/teamgram-server/app/service/biz/chat/chat"
	"github.com/teamgram/teamgram-server/app/service/biz/dialog/dialog"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/pkg/historyttl"
	"github.com/teamgram/teamgram-server/pkg/mentionall"
	"github.com/teamgram/teamgram-server/pkg/premium"
	"github.com/teamgram/teamgram-server/pkg/userbox"
)

// MsgSendMessageV2
// msg.sendMessageV2 user_id:long auth_key_id:long peer_type:int peer_id:long message:Vector<OutboxMessage> = Updates;
func (c *MsgCore) MsgSendMessageV2(in *msg.TLMsgSendMessageV2) (*mtproto.Updates, error) {
	outBoxList := in.GetMessage()
	if len(outBoxList) == 0 {
		c.Logger.Errorf("msg.sendMessageV2: {user_id: %d, peer: %d/%d} - error: no messages", in.GetUserId(), in.GetPeerType(), in.GetPeerId())
		return nil, mtproto.ErrInputRequestInvalid
	}
	if err := checkIncomingActions(in); err != nil {
		c.Logger.Errorf("msg.sendMessageV2: user %d, peer %d/%d: %v", in.GetUserId(), in.GetPeerType(), in.GetPeerId(), err)
		return nil, err
	}
	if err := c.checkRestriction(in); err != nil {
		c.Logger.Errorf("msg.sendMessageV2: user %d, peer %d/%d: %v", in.GetUserId(), in.GetPeerType(), in.GetPeerId(), err)
		return nil, err
	}
	date, err := scheduleDateOf(outBoxList)
	if err != nil {
		return nil, err
	}
	var rUpdates *mtproto.Updates
	if date != 0 {
		rUpdates, err = c.scheduleMessages(in, date)
	} else {
		rUpdates, err = c.send(in, sendOptions{})
	}
	if err != nil {
		c.Logger.Errorf("msg.sendMessageV2 - error: %v", err)
		return nil, err
	}
	return rUpdates, nil
}

// randomIds are the random ids of a send that a repeat is recognized by
// (dao.SentBefore): none when a message has no random id.
func randomIds(outBoxList []*msg.OutboxMessage) ([]int64, error) {
	ids := make([]int64, len(outBoxList))
	for i, outBox := range outBoxList {
		if outBox.RandomId == 0 {
			return nil, nil
		}
		ids[i] = outBox.RandomId
	}
	if dao.RepeatedRandomIds(ids) {
		return nil, mtproto.ErrRandomIdDuplicate
	}
	return ids, nil
}

// outgoing issues the dialog_message_id of each message.
func (c *MsgCore) outgoing(outBoxList []*msg.OutboxMessage) ([]dao.Outgoing, error) {
	ids, err := c.svcCtx.Dao.NextIds(c.ctx, len(outBoxList))
	if err != nil {
		return nil, err
	}
	out := make([]dao.Outgoing, len(outBoxList))
	for i, outBox := range outBoxList {
		out[i] = dao.Outgoing{RandomId: outBox.RandomId, DialogMessageId: ids[i], Message: outBox.Message}
	}
	return out, nil
}

// sendReply is the reply to the sender: updateMessageID and updateNewMessage
// of each message.
func sendReply(boxes []*mtproto.MessageBox, users func([]int64) []*mtproto.User, chats func([]int64) []*mtproto.Chat) *mtproto.Updates {
	updates := make([]*mtproto.Update, len(boxes))
	for i, box := range boxes {
		updates[i] = mtproto.MakeTLUpdateNewMessage(&mtproto.Update{
			Pts_INT32:       box.Pts,
			PtsCount:        box.PtsCount,
			RandomId:        box.RandomId,
			Message_MESSAGE: box.Message,
		}).To_Update()
	}
	return mtproto.MakeReplyUpdates(users, chats, func([]int64) []*mtproto.Chat { return []*mtproto.Chat{} }, updates...)
}

// sendUserMessages sends messages from fromUserId to the private chat with
// toUserId: the sender's box, the push to the sender's other devices and
// one inbox event with all the messages to the recipient (unless it
// blocked the sender), in one transaction. A send repeated with the same
// random ids gets the first reply (dao.SentBefore). The connected bot of
// Telegram Business of the sender that serves the chat is told of the
// messages (task 105): the account's own messages of a business chat are
// the bot's too, those it sent through the bot among them (Bot API,
// Message.sender_business_bot: "for outgoing messages sent on behalf of
// the connected business account"; not verified that Telegram sends the
// bot the account's other outgoing messages).
func (c *MsgCore) sendUserMessages(fromUserId, fromAuthKeyId, toUserId int64, outBoxList []*msg.OutboxMessage, opt sendOptions) (*mtproto.Updates, error) {
	idHelper := mtproto.NewIDListHelper(fromUserId, toUserId)
	for _, outBox := range outBoxList {
		idHelper.PickByMessage(outBox.GetMessage())
	}
	users, err := c.privateUsers(fromUserId, toUserId, outBoxList)
	if err != nil {
		return nil, err
	}
	blocked, err := c.isBlockedBy(fromUserId, toUserId)
	if err != nil {
		return nil, err
	}

	hasBot := func() bool {
		found := false
		users.Visit(func(it *mtproto.ImmutableUser) {
			if it.IsBot() {
				found = true
			}
		})
		return found
	}
	if !opt.queued {
		for _, outBox := range outBoxList {
			outBox.Message = plugin.RemakeMessage(c.ctx, c.svcCtx.MsgPlugin, outBox.Message, fromUserId, outBox.NoWebpage, hasBot)
		}
	}
	repeat, err := randomIds(outBoxList)
	if err != nil {
		return nil, err
	}
	msgs, err := c.outgoing(outBoxList)
	if err != nil {
		return nil, err
	}
	incoming := incomingActions(outBoxList, msgs)
	auto, err := c.autoTTLMessage(fromUserId, toUserId, msgs)
	if err != nil {
		return nil, err
	}
	businessChat, err := c.svcCtx.Dao.BusinessChatOf(c.ctx, fromUserId, toUserId, users)
	if err != nil {
		return nil, err
	}

	var rUpdates *mtproto.Updates
	_, err = c.svcCtx.Dao.RunBox(c.ctx, fromUserId,
		[]string{dialog.GetDialogCacheKeyByPeer(fromUserId, mtproto.PEER_USER, toUserId)},
		func(b *userbox.Box) error {
			reply := func(boxes []*mtproto.MessageBox) {
				rUpdates = sendReply(boxes,
					func(idList []int64) []*mtproto.User { return users.GetUserListByIdList(fromUserId, idList...) },
					func([]int64) []*mtproto.Chat { return []*mtproto.Chat{} })
			}
			sent, err := c.svcCtx.Dao.SentBefore(b, mtproto.PEER_USER, toUserId, repeat)
			if err != nil || sent != nil {
				reply(sent)
				if err != nil {
					return err
				}
				return opt.runAfter(b, sentIds(sent))
			}
			send, period, changed, err := c.resolveDialogTTL(b, toUserId, msgs, auto)
			if err != nil {
				return err
			}
			boxes, err := c.svcCtx.Dao.SendOutgoing(b, mtproto.PEER_USER, toUserId, send)
			if err != nil {
				return err
			}
			reply(boxes)
			updates := newMessageUpdates(boxes)
			if changed {
				u, err := c.svcCtx.Dao.SetPeerTTL(b, mtproto.PEER_USER, toUserId, period,
					users.GetUserListByIdList(fromUserId, toUserId), nil)
				if err != nil {
					return err
				}
				rUpdates.Updates = append(rUpdates.Updates, u)
			}
			switch {
			case toUserId != fromUserId || len(boxes) == 0:
			case opt.fromScheduled:
				// A reminder is unread until read: the clients keep it
				// unread and notify (tdesktop HistoryItem::unread, Android
				// MessagesController "!message.from_scheduled").
				if err = c.svcCtx.Dao.CountSavedUnread(b, int32(len(boxes))); err != nil {
					return err
				}
			default:
				// Saved Messages hold nothing unread: Telegram reads them
				// up to the new message at once.
				read, err := c.svcCtx.Dao.ReadSaved(b, boxes[len(boxes)-1].MessageId)
				if err != nil {
					return err
				}
				if read != nil {
					rUpdates.Updates = append(rUpdates.Updates, read)
					updates = append(updates, read)
				}
			}

			if err = c.svcCtx.Dao.EmitUpdatesNotMe(b, fromUserId, fromAuthKeyId,
				mtproto.MakeUpdatesByUpdatesUsersChats(users.GetUserListByIdList(fromUserId, idHelper.UserIdList...), nil, updates...)); err != nil {
				return err
			}
			if toUserId != fromUserId && !blocked {
				if err = c.svcCtx.Dao.EmitInbox(b, &inbox.TLInboxSendUserMessageToInboxV2{
					UserId:   toUserId,
					FromId:   fromUserId,
					PeerType: mtproto.PEER_USER,
					PeerId:   toUserId,
					BoxList:  recipientBoxes(boxes, incoming),
					Users:    users.GetUserListByIdList(toUserId, idHelper.UserIdList...),
				}); err != nil {
					return err
				}
			}
			bot, err := c.svcCtx.Dao.BusinessBotTx(b, businessChat)
			if err != nil {
				return err
			}
			if err = c.svcCtx.Dao.EmitBusinessMessages(b, bot, toUserId, false, boxMessages(boxes)...); err != nil {
				return err
			}
			return opt.runAfter(b, sentIds(boxes))
		})
	if err != nil {
		return nil, err
	}
	return rUpdates, nil
}

// boxMessages are the messages of boxes, in order.
func boxMessages(boxes []*mtproto.MessageBox) []*mtproto.Message {
	out := make([]*mtproto.Message, len(boxes))
	for i, box := range boxes {
		out[i] = box.GetMessage()
	}
	return out
}

// checkIncomingActions checks the incoming actions of a send
// (OutboxMessage.incoming_action): only a service message sent now to a
// private chat with another user has one, since only there does a second
// side get a copy of its own.
func checkIncomingActions(in *msg.TLMsgSendMessageV2) error {
	for _, outBox := range in.GetMessage() {
		if outBox.GetIncomingAction() == nil {
			continue
		}
		if in.GetPeerType() != mtproto.PEER_USER || in.GetPeerId() == in.GetUserId() ||
			outBox.GetScheduleDate() != nil ||
			outBox.GetMessage().GetPredicateName() != mtproto.Predicate_messageService {
			return mtproto.ErrInputRequestInvalid
		}
	}
	return nil
}

// incomingActions maps the dialog_message_id of each message of a send that
// has an incoming action to that action; nil when none has one. msgs are
// outBoxList's (outgoing keeps the order).
func incomingActions(outBoxList []*msg.OutboxMessage, msgs []dao.Outgoing) map[int64]*mtproto.MessageAction {
	var actions map[int64]*mtproto.MessageAction
	for i, outBox := range outBoxList {
		if a := outBox.GetIncomingAction(); a != nil {
			if actions == nil {
				actions = make(map[int64]*mtproto.MessageAction)
			}
			actions[msgs[i].DialogMessageId] = a
		}
	}
	return actions
}

// recipientBoxes are the sender's boxes as the recipient of a private chat
// gets them: a service message with an incoming action carries it in place
// of the sender's action, so that each side keeps its own (the user sees
// messageActionWebViewDataSent, the bot messageActionWebViewDataSentMe with
// the data). The copies share the dialog_message_id, which deletes and
// edits go by. The sender's boxes are left as they are.
func recipientBoxes(boxes []*mtproto.MessageBox, incoming map[int64]*mtproto.MessageAction) []*mtproto.MessageBox {
	if len(incoming) == 0 {
		return boxes
	}
	out := make([]*mtproto.MessageBox, len(boxes))
	for i, box := range boxes {
		a, ok := incoming[box.GetDialogMessageId()]
		if !ok {
			out[i] = box
			continue
		}
		c := proto.Clone(box).(*mtproto.MessageBox)
		c.Message.Action = proto.Clone(a).(*mtproto.MessageAction)
		out[i] = c
	}
	return out
}

// privateUsers loads the users of messages from fromUserId to toUserId and
// checks that the messages may be sent: both accounts exist, and the
// recipient's privacy allows them.
func (c *MsgCore) privateUsers(fromUserId, toUserId int64, outBoxList []*msg.OutboxMessage) (*userpb.Vector_ImmutableUser, error) {
	idHelper := mtproto.NewIDListHelper(fromUserId, toUserId)
	for _, outBox := range outBoxList {
		idHelper.PickByMessage(outBox.GetMessage())
	}
	users, err := c.svcCtx.Dao.UserClient.UserGetMutableUsers(c.ctx, &userpb.TLUserGetMutableUsers{
		Id: idHelper.UserIdList,
		To: []int64{fromUserId, toUserId},
	})
	if err != nil {
		return nil, err
	}
	sender, _ := users.GetImmutableUser(fromUserId)
	if sender == nil || sender.Deleted() {
		return nil, mtproto.ErrInputUserDeactivated
	}
	peerUser, _ := users.GetImmutableUser(toUserId)
	if peerUser == nil || peerUser.Deleted() {
		return nil, mtproto.ErrInputUserDeactivated
	}
	// The recipient may let only its contacts, chats there already and
	// Premium users write (task 014). A service message records what its
	// own service has already carried out, a call that took place, as for
	// checkRestriction: refusing it would only lose the record.
	if !onlyServiceMessages(outBoxList) {
		required, err := premium.RequiredToContact(sender, peerUser, func() (bool, error) {
			return c.svcCtx.Dao.HasPrivateChat(c.ctx, toUserId, fromUserId)
		})
		if err != nil {
			return nil, err
		}
		if required {
			return nil, premium.ErrPrivacyPremiumRequired
		}
	}
	// "Who can send me voice and video messages" of the recipient (task
	// 034): the server refuses them, not only the client's greyed button.
	if !peerUser.CheckPrivacyFor(mtproto.VOICE_MESSAGES, sender) {
		for _, outBox := range outBoxList {
			if isVoiceOrRound(outBox.GetMessage()) {
				return nil, mtproto.ErrVoiceMessagesForbidden
			}
		}
	}
	return users, nil
}

// autoTTLMessage is the service message that gives a new chat the sender's
// default auto-delete period (core.telegram.org/constructor/
// messageActionSetMessagesTTL, auto_setting_from: "emitted before our first
// message"), or nil when the chat needs none: a chat with oneself, one the
// sender wrote to before, a send that sets the period by hand. The message
// is made here, with its id, so that resolveDialogTTL only has to decide
// under the lock.
func (c *MsgCore) autoTTLMessage(fromUserId, toUserId int64, msgs []dao.Outgoing) ([]dao.Outgoing, error) {
	if fromUserId == toUserId {
		return nil, nil
	}
	if _, set := dao.TTLChange(msgs); set {
		return nil, nil
	}
	written, err := c.svcCtx.Dao.HasOutgoing(c.ctx, fromUserId, toUserId)
	if err != nil || written {
		return nil, err
	}
	def, err := c.svcCtx.Dao.UserClient.UserGetDefaultHistoryTTL(c.ctx, &userpb.TLUserGetDefaultHistoryTTL{UserId: fromUserId})
	if err != nil {
		return nil, err
	}
	if def.GetPeriod() == 0 {
		return nil, nil
	}
	return c.outgoing([]*msg.OutboxMessage{msg.MakeTLOutboxMessage(&msg.OutboxMessage{
		NoWebpage: true,
		RandomId:  rand.Int63(), //nolint:gosec // G404: a random_id is unique, not secret
		Message: mtproto.MakeTLMessageService(&mtproto.Message{
			Out:    true,
			FromId: mtproto.MakePeerUser(fromUserId),
			PeerId: mtproto.MakePeerUser(toUserId),
			Date:   int32(time.Now().Unix()),
			Action: historyttl.Action(def.GetPeriod(), fromUserId),
		}).To_Message(),
	}).To_OutboxMessage()})
}

// resolveDialogTTL decides under b's lock the period of the private chat
// with toUserId for msgs, and gives it to them. It returns the messages to
// send (auto before them when it applies) and the period, and tells whether
// the dialog's period changes. A change to the period the chat has is
// CHAT_NOT_MODIFIED (core.telegram.org/method/messages.setHistoryTTL).
func (c *MsgCore) resolveDialogTTL(b *userbox.Box, toUserId int64, msgs, auto []dao.Outgoing) (send []dao.Outgoing, period int32, changed bool, err error) {
	current, err := c.svcCtx.Dao.DialogTTL(b, mtproto.PEER_USER, toUserId)
	if err != nil {
		return nil, 0, false, err
	}
	send, period = msgs, current
	if p, set := dao.TTLChange(msgs); set {
		if p == current {
			return nil, 0, false, mtproto.ErrChatNotModified
		}
		period, changed = p, true
	} else if len(auto) > 0 && current == 0 {
		written, err := c.svcCtx.Dao.HasOutgoingTx(b, toUserId)
		if err != nil {
			return nil, 0, false, err
		}
		if !written {
			send = append(append([]dao.Outgoing{}, auto...), msgs...)
			period, changed = auto[0].Message.GetAction().GetPeriod(), true
		}
	}
	dao.ApplyTTL(send, period)
	return send, period, changed, nil
}

// newMessageUpdates are the journaled updateNewMessage of boxes.
func newMessageUpdates(boxes []*mtproto.MessageBox) []*mtproto.Update {
	updates := make([]*mtproto.Update, len(boxes))
	for i, box := range boxes {
		updates[i] = mtproto.MakeTLUpdateNewMessage(&mtproto.Update{
			Pts_INT32:       box.Pts,
			PtsCount:        box.PtsCount,
			Message_MESSAGE: box.Message,
		}).To_Update()
	}
	return updates
}

// chatUsers are the users the messages of a basic group mention, loaded
// with the members who will see them: the privacy of each user is decided
// per member, the member's Premium and own last seen rule included
// (task 034).
type chatUsers struct {
	users *mtproto.MutableUsers
	shown []int64
}

// For returns the users the messages mention as viewerId sees them.
func (u chatUsers) For(viewerId int64) []*mtproto.User {
	viewer, known := u.users.GetImmutableUser(viewerId)
	out := make([]*mtproto.User, 0, len(u.shown))
	for _, id := range u.shown {
		it, ok := u.users.GetImmutableUser(id)
		if !ok {
			continue
		}
		if known {
			out = append(out, it.ToUserFor(viewer))
		} else {
			out = append(out, it.ToUser(viewerId))
		}
	}
	return out
}

// chatAndUsers loads the chat and the users the messages mention, with
// every member (chatUsers).
func (c *MsgCore) chatAndUsers(chatId int64, idHelper *mtproto.IDListHelper) (*mtproto.MutableChat, chatUsers, error) {
	chat, err := c.svcCtx.Dao.ChatClient.ChatGetMutableChat(c.ctx, &chatpb.TLChatGetMutableChat{ChatId: chatId})
	if err != nil {
		return nil, chatUsers{}, err
	}
	members := chat.ParticipantIdList()
	users, err := c.svcCtx.Dao.UserClient.UserGetMutableUsersV2(c.ctx, &userpb.TLUserGetMutableUsersV2{
		Id:      append(append([]int64{}, idHelper.UserIdList...), members...),
		Privacy: true,
		HasTo:   true,
		To:      members,
	})
	if err != nil {
		return nil, chatUsers{}, err
	}
	return chat, chatUsers{users: users, shown: idHelper.UserIdList}, nil
}

// sendChatMessages sends messages from fromUserId to the basic group
// peerChatId: the sender's box, the push to the sender's other devices and
// one inbox event with all the messages to each member, in one
// transaction. A send repeated with the same random ids gets the first
// reply (dao.SentBefore).
func (c *MsgCore) sendChatMessages(fromUserId, fromAuthKeyId, peerChatId int64, outBoxList []*msg.OutboxMessage, opt sendOptions) (*mtproto.Updates, error) {
	idHelper := mtproto.NewIDListHelper(fromUserId)
	for _, outBox := range outBoxList {
		idHelper.PickByMessage(outBox.GetMessage())
	}
	chat, users, err := c.chatAndUsers(peerChatId, idHelper)
	if err != nil {
		return nil, err
	}
	// A group moved to a supergroup takes no more messages (task 047): its
	// members are moved. One who leaves still sends the service message of
	// its leave, after its row changed.
	if p, ok := chat.GetImmutableChatParticipant(fromUserId); !ok || p.IsChatMemberStateMigrated() || chat.GetChat().GetMigratedTo() != nil || chat.GetChat().GetDeactivated() {
		return nil, mtproto.ErrChatWriteForbidden
	} else if opt.queued && !p.IsChatMemberStateNormal() {
		return nil, mtproto.ErrChatWriteForbidden
	}
	sender, _ := chat.GetImmutableChatParticipant(fromUserId)

	// The sender's member tag goes with the message, as post_author does
	// (Android ChatMessageCell.java:15999, tdesktop history_item.cpp:2822).
	if p, _ := chat.GetImmutableChatParticipant(fromUserId); p.GetRank() != "" {
		for _, outBox := range outBoxList {
			outBox.Message.FromRank = wrapperspb.String(p.GetRank())
		}
	}

	hasBot := func() bool {
		found := false
		chat.Walk(func(userId int64, participant *mtproto.ImmutableChatParticipant) error {
			if participant.IsBot {
				found = true
			}
			return nil
		})
		return found
	}
	if !opt.queued {
		for _, outBox := range outBoxList {
			outBox.Message = plugin.RemakeMessage(c.ctx, c.svcCtx.MsgPlugin, outBox.Message, fromUserId, outBox.NoWebpage, hasBot)
			mentionall.Mark(outBox.Message)
		}
	}
	// The default restrictions of the members, which the creator and the
	// admins are free of (task 119); a scheduled message is checked again
	// when it goes out. After RemakeMessage, which adds the card of a link.
	if err = checkChatSend(chat, sender, outBoxList); err != nil {
		return nil, err
	}
	mentionAll, err := chatMentionAll(chat, sender, outBoxList, opt.queued)
	if err != nil {
		return nil, err
	}
	repeat, err := randomIds(outBoxList)
	if err != nil {
		return nil, err
	}
	msgs, err := c.outgoing(outBoxList)
	if err != nil {
		return nil, err
	}
	// The messages "@all" mentions every member with, by dialog_message_id
	// (task 119): computed once, handed to the recipients it mentions.
	var mentionAllIds []int64
	for _, i := range mentionAll {
		mentionAllIds = append(mentionAllIds, msgs[i].DialogMessageId)
	}
	recipients := withRemoved(chatRecipients(chat, fromUserId, true), chat, fromUserId, outBoxList)
	outside := mentionedOutside(chat, outBoxList)

	var rUpdates *mtproto.Updates
	_, err = c.svcCtx.Dao.RunBox(c.ctx, fromUserId,
		[]string{dialog.GetDialogCacheKeyByPeer(fromUserId, mtproto.PEER_CHAT, peerChatId)},
		func(b *userbox.Box) error {
			reply := func(boxes []*mtproto.MessageBox) {
				rUpdates = sendReply(boxes,
					func(idList []int64) []*mtproto.User { return users.users.GetUserListByIdList(fromUserId, idList...) },
					func([]int64) []*mtproto.Chat { return []*mtproto.Chat{chat.ToUnsafeChat(fromUserId)} })
			}
			sent, err := c.svcCtx.Dao.SentBefore(b, mtproto.PEER_CHAT, peerChatId, repeat)
			if err != nil || sent != nil {
				reply(sent)
				if err != nil {
					return err
				}
				return opt.runAfter(b, sentIds(sent))
			}
			period, changed := dao.TTLChange(msgs)
			if !changed {
				period = chat.TTLPeriod()
			}
			dao.ApplyTTL(msgs, period)
			boxes, err := c.svcCtx.Dao.SendOutgoing(b, mtproto.PEER_CHAT, peerChatId, msgs)
			if err != nil {
				return err
			}
			reply(boxes)
			// A ghost the messages mention comes in hidden and gets them
			// after the group's history (ADR 0048, p. 2a).
			joined, err := c.svcCtx.Dao.MentionedGhostsJoinChat(b, peerChatId, outside, boxes)
			if err != nil {
				return err
			}
			if changed {
				u, err := c.svcCtx.Dao.SetPeerTTL(b, mtproto.PEER_CHAT, peerChatId, period,
					users.For(fromUserId), []*mtproto.Chat{chat.ToUnsafeChat(fromUserId)})
				if err != nil {
					return err
				}
				rUpdates.Updates = append(rUpdates.Updates, u)
			}

			if err = c.svcCtx.Dao.EmitUpdatesNotMe(b, fromUserId, fromAuthKeyId,
				mtproto.MakeUpdatesByUpdatesUsersChats(users.For(fromUserId), []*mtproto.Chat{chat.ToUnsafeChat(fromUserId)}, newMessageUpdates(boxes)...)); err != nil {
				return err
			}
			for _, userId := range append(slices.Clip(recipients), joined...) {
				boxList, err := botCopy(b, chat, users.users, userId, boxes)
				if err != nil {
					return err
				}
				if len(boxList) == 0 {
					continue
				}
				view := chat.ToUnsafeChat(userId)
				if slices.Contains(joined, userId) {
					view = hiddenMemberView(chat, userId)
				}
				var mentioned []int64
				if p, _ := chat.GetImmutableChatParticipant(userId); mentionedByAll(p) {
					mentioned = mentionAllIds
				}
				if err = c.svcCtx.Dao.EmitInbox(b, &inbox.TLInboxSendUserMessageToInboxV2{
					UserId:     userId,
					FromId:     fromUserId,
					PeerType:   mtproto.PEER_CHAT,
					PeerId:     peerChatId,
					BoxList:    boxList,
					Users:      users.For(userId),
					Chats:      []*mtproto.Chat{view},
					MentionAll: mentioned,
				}); err != nil {
					return err
				}
			}
			return opt.runAfter(b, sentIds(boxes))
		})
	if err != nil {
		return nil, err
	}
	return rUpdates, nil
}

// mentionedOutside returns the users the messages mention by an entity (a
// mention the plugin resolved, a mention by name) who are not members of
// chat now, by ascending id: a ghost among them joins the group hidden
// (dao.MentionedGhostsJoinChat).
func mentionedOutside(chat *mtproto.MutableChat, outBoxList []*msg.OutboxMessage) []int64 {
	var ids []int64
	for _, outBox := range outBoxList {
		for _, e := range outBox.GetMessage().GetEntities() {
			id := e.GetUserId_INT64()
			if id == 0 || slices.Contains(ids, id) {
				continue
			}
			if p, ok := chat.GetImmutableChatParticipant(id); ok && p.IsChatMemberStateNormal() {
				continue
			}
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// hiddenMemberView is chat as userId, a ghost the send has just brought in
// hidden, sees it: a member, the others as they were.
func hiddenMemberView(chat *mtproto.MutableChat, userId int64) *mtproto.Chat {
	view := proto.Clone(chat).(*mtproto.MutableChat)
	if p, ok := view.GetImmutableChatParticipant(userId); ok {
		p.State, p.ParticipantType, p.Hidden = mtproto.ChatMemberStateNormal, mtproto.ChatMemberNormal, true
		p.AdminRights, p.KickedAt, p.LeftAt = nil, 0, 0
	} else {
		view.ChatParticipants = append(view.ChatParticipants, mtproto.MakeTLImmutableChatParticipant(&mtproto.ImmutableChatParticipant{
			ChatId:          chat.Id(),
			UserId:          userId,
			State:           mtproto.ChatMemberStateNormal,
			ParticipantType: mtproto.ChatMemberNormal,
			Hidden:          true,
		}).To_ImmutableChatParticipant())
	}
	return view.ToUnsafeChat(userId)
}

// isVoiceOrRound tells a voice message or a round video message: the media
// the voice messages privacy guards (core.telegram.org/constructor/
// inputPrivacyKeyVoiceMessages).
func isVoiceOrRound(m *mtproto.Message) bool {
	for _, a := range m.GetMedia().GetDocument().GetAttributes() {
		switch a.GetPredicateName() {
		case mtproto.Predicate_documentAttributeAudio:
			if a.GetVoice() {
				return true
			}
		case mtproto.Predicate_documentAttributeVideo:
			if a.GetRoundMessage() {
				return true
			}
		}
	}
	return false
}

// botCopy is the part of boxes the member userId gets: all of it, except for
// a bot in privacy mode that is no admin of the chat (pkg/botprivacy).
func botCopy(b *userbox.Box, chat *mtproto.MutableChat, users *mtproto.MutableUsers, userId int64, boxes []*mtproto.MessageBox) ([]*mtproto.MessageBox, error) {
	p, ok := chat.GetImmutableChatParticipant(userId)
	if !ok || !p.IsBot {
		return boxes, nil
	}
	u, ok := users.GetImmutableUser(userId)
	if !ok {
		return boxes, nil
	}
	bot := botprivacy.Bot{Id: userId, Username: u.Username(), ReadsAll: u.BotChatHistory() || p.IsChatMemberAdmin() || p.IsChatMemberCreator()}
	out := make([]*mtproto.MessageBox, 0, len(boxes))
	for _, box := range boxes {
		author, err := dao.RepliedAuthor(b, box.GetMessage())
		if err != nil {
			return nil, err
		}
		sender, _ := users.GetImmutableUser(box.GetMessage().GetFromId().GetUserId())
		if botprivacy.Visible(bot, box.GetMessage(), sender != nil && sender.IsBot(), author == userId) {
			out = append(out, box)
		}
	}
	return out, nil
}
