// Copyright 2022 Teamgram Authors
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
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package core

import (
	"google.golang.org/grpc/status"
	"math/rand"
	"slices"
	"strings"
	"time"

	"github.com/teamgram/proto/mtproto"
	msgpb "github.com/teamgram/teamgram-server/app/messenger/msg/msg/msg"
	channelpb "github.com/teamgram/teamgram-server/app/service/biz/channel/channel"
	chatpb "github.com/teamgram/teamgram-server/app/service/biz/chat/chat"
	"github.com/teamgram/teamgram-server/app/service/biz/message/message"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"github.com/teamgram/teamgram-server/pkg/botwidgets"
	"github.com/teamgram/teamgram-server/pkg/musicmedia"
	"github.com/teamgram/teamgram-server/pkg/polls"
	"github.com/teamgram/teamgram-server/pkg/videotimestamp"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// MessagesForwardMessages
// messages.forwardMessages#cc30290b flags:# silent:flags.5?true background:flags.6?true with_my_score:flags.8?true drop_author:flags.11?true drop_media_captions:flags.12?true noforwards:flags.14?true from_peer:InputPeer id:Vector<int> random_id:Vector<long> to_peer:InputPeer schedule_date:flags.10?int send_as:flags.13?InputPeer = Updates;
func (c *MessagesCore) MessagesForwardMessages(in *mtproto.TLMessagesForwardMessages) (*mtproto.Updates, error) {
	var (
		fromPeer = mtproto.FromInputPeer2(c.MD.UserId, in.FromPeer)
		toPeer   = mtproto.FromInputPeer2(c.MD.UserId, in.ToPeer)
		err      error
		rUpdates *mtproto.Updates
		saved    = false
	)

	//if c.MD.IsBot {
	//	err := mtproto.ErrBotMethodInvalid
	//	c.Logger.Errorf("messages.forwardMessages - error: %v", err)
	//	return nil, err
	//}

	/*
	   ## android's from_peer maybe is empty
	   if (msgObj.messageOwner.to_id instanceof TLRPC.TL_peerChannel) {
	       TLRPC.Chat chat = MessagesController.getInstance(currentAccount).getChat(msgObj.messageOwner.to_id.channel_id);
	       req.from_peer = new TLRPC.TL_inputPeerChannel();
	       req.from_peer.channel_id = msgObj.messageOwner.to_id.channel_id;
	       if (chat != null) {
	           req.from_peer.access_hash = chat.access_hash;
	       }
	   } else {
	       req.from_peer = new TLRPC.TL_inputPeerEmpty();
	   }
	*/

	switch toPeer.PeerType {
	case mtproto.PEER_SELF:
		toPeer.PeerType = mtproto.PEER_USER
		saved = true
	case mtproto.PEER_USER:
		if toPeer.PeerId == c.MD.UserId {
			saved = true
		}
	case mtproto.PEER_CHAT:
	case mtproto.PEER_CHANNEL:
	default:
		err = mtproto.ErrPeerIdInvalid
		c.Logger.Errorf("messages.forwardMessages#708e0195 - error: %v", err)
		return nil, err
	}

	if len(in.Id) == 0 ||
		len(in.RandomId) == 0 ||
		len(in.Id) != len(in.RandomId) {

		err = mtproto.ErrInputRequestInvalid
		c.Logger.Errorf("invalid id or random_id")
		return nil, err
	}

	// Forwards kept in a quick reply shortcut (task 105): iOS forwards into
	// one (PendingMessageManager.swift:1378), to the account itself. They
	// are forwards into no chat: not saved from anywhere, as Saved
	// Messages would mark them.
	shortcut := in.GetQuickReplyShortcut()
	if err = c.checkQuickReplySend(toPeer, shortcut, in.ScheduleDate); err != nil {
		c.Logger.Errorf("messages.forwardMessages - error: %v", err)
		return nil, err
	}
	if shortcut != nil {
		saved = false
	}

	// The peer the forwards come from (send_as, task 079).
	from, err := c.sendFrom(toPeer, in.GetSendAs())
	if err != nil {
		c.Logger.Errorf("messages.forwardMessages - error: %v", err)
		return nil, err
	}

	fwdOutboxList, err := c.makeForwardMessages(fromPeer, toPeer, saved, from, in)
	if err != nil {
		c.Logger.Errorf("messages.forwardMessages#708e0195 - error: %v", err)
		return nil, err
	}

	// A login code of a forwarded text (task 098): the texts as they were
	// forwarded; a caption drop_media_captions removed was not sent.
	texts := make([]string, 0, len(fwdOutboxList))
	for _, m := range fwdOutboxList {
		texts = append(texts, m.GetMessage().GetMessage())
	}
	if shortcut != nil {
		// Nothing reaches a chat: the forwards of a channel's posts are not
		// counted.
		rUpdates, err = c.addQuickReplyMessages(shortcut, fwdOutboxList)
		if err != nil {
			c.Logger.Errorf("messages.forwardMessages - quick reply: %v", err)
			return nil, err
		}
		c.invalidateSentLoginCodes(texts...)
		return rUpdates, nil
	}

	rUpdates, err = c.svcCtx.Dao.MsgClient.MsgSendMessageV2(
		c.ctx,
		&msgpb.TLMsgSendMessageV2{
			UserId:    c.MD.UserId,
			AuthKeyId: c.MD.PermAuthKeyId,
			PeerType:  toPeer.PeerType,
			PeerId:    toPeer.PeerId,
			Message:   fwdOutboxList,
		})
	if err != nil {
		c.Logger.Errorf("messages.forwardMessages - error: %v", err)
		// The same refusal is 403 when forwarding
		// (core.telegram.org/method/messages.forwardMessages).
		if status.Convert(err).Message() == "VOICE_MESSAGES_FORBIDDEN" {
			return nil, errForwardVoiceForbidden
		}
		return nil, err
	}
	c.attachPollReply(rUpdates)
	// A forwarded message of the service notifications account with a
	// login code, or any other text with one (task 098).
	c.invalidateSentLoginCodes(texts...)

	if fromPeer.PeerType == mtproto.PEER_CHANNEL {
		// The forward is done and answered whatever happens to its count.
		if _, cErr := c.svcCtx.Dao.Channel.ChannelAddMessageForwards(c.ctx, &channelpb.TLChannelAddMessageForwards{
			SelfId: c.MD.UserId, ChannelId: fromPeer.PeerId, Id: in.Id, RandomId: in.RandomId,
		}); cErr != nil {
			c.Logger.Errorf("messages.forwardMessages - count the forwards of channel %d: %v", fromPeer.PeerId, cErr)
		}
	}

	return rUpdates, err
}

var errForwardVoiceForbidden = status.Error(mtproto.ErrForbidden, "VOICE_MESSAGES_FORBIDDEN")

// checkForwardPrivacy answers whether "who can add a link to my account
// when forwarding my messages" of the author lets the forwarder link it
// (task 034): the forwarder's Premium counts for "Premium users".
func (c *MessagesCore) checkForwardPrivacy(authorId, forwarderId int64) (bool, error) {
	if authorId == forwarderId {
		return true, nil
	}
	ids := []int64{authorId, forwarderId}
	users, err := c.svcCtx.Dao.UserClient.UserGetMutableUsersV2(c.ctx, &userpb.TLUserGetMutableUsersV2{
		Id:      ids,
		Privacy: true,
		HasTo:   true,
		To:      ids,
	})
	if err != nil {
		return false, err
	}
	author, ok := users.GetImmutableUser(authorId)
	forwarder, ok2 := users.GetImmutableUser(forwarderId)
	if !ok || !ok2 {
		// A deleted author keeps no link (fromName below).
		return false, nil
	}
	return author.CheckPrivacyFor(mtproto.FORWARDS, forwarder), nil
}

func (c *MessagesCore) makeForwardMessages(
	fromPeer, toPeer *mtproto.PeerUtil,
	saved bool,
	from *mtproto.Peer,
	request *mtproto.TLMessagesForwardMessages) ([]*msgpb.OutboxMessage, error) {

	var (
		idList  = request.Id
		ridList = request.RandomId
		now     = int32(time.Now().Unix())
		// messageList []*mtproto.Message
		// err error
	)

	// TODO(@benqi): sorted map
	findRandomIdById := func(id int32) int64 {
		for i := 0; i < len(idList); i++ {
			if id == idList[i] {
				return ridList[i]
			}
		}
		return 0
	}

	var (
		messageList *message.Vector_MessageBox
	)

	switch fromPeer.PeerType {
	case mtproto.PEER_CHANNEL:
		// The one copy of the channel's messages, as the account sees them
		// (task 043): biz channel answers CHANNEL_PRIVATE to one who may
		// not read it.
		var err error
		if messageList, err = c.channelForwardSource(fromPeer.PeerId, idList); err != nil {
			c.Logger.Errorf("messages.forwardMessages - error: %v", err)
			return nil, err
		}
	default:
		messageList, _ = c.svcCtx.Dao.MessageClient.MessageGetUserMessageList(c.ctx, &message.TLMessageGetUserMessageList{
			UserId: c.MD.UserId,
			IdList: idList,
		})
		if messageList.Length() > 0 {
			msgBox0 := messageList.Datas[0]
			if msgBox0.PeerType == mtproto.PEER_CHAT {
				chat, err := c.svcCtx.Dao.ChatClient.Client().ChatGetMutableChat(c.ctx, &chatpb.TLChatGetMutableChat{
					ChatId: msgBox0.PeerId,
				})
				if err != nil {
					c.Logger.Errorf("messages.forwardMessages - error: %v", err)
					return nil, err
				}

				if chat.Noforwards() {
					err = mtproto.ErrChatForwardsRestricted
					c.Logger.Errorf("messages.forwardMessages - error: %v", err)
					return nil, err
				}
			}
		}
	}

	fwdOutboxList := make([]*msgpb.OutboxMessage, 0, int(messageList.Length()))
	groupedIds := make(map[int64]int64)
	for i := len(messageList.Datas) - 1; i >= 0; i-- {
		box := messageList.Datas[i]
		m := box.Message
		// A quiz goes without its source only once answered (QUIZ_ANSWER_MISSING,
		// method/messages.forwardMessages); a forward shares the poll.
		if request.DropAuthor && m.GetMedia().GetPoll().GetQuiz() && !hasChosen(m.GetMedia().GetResults()) {
			return nil, mtproto.ErrQuizAnswerMissing
		}
		m.Media = polls.ForForward(m.GetMedia())
		// A bot's widget goes as a copy that asks its bot nothing, and
		// never without its author: "the server keeps the forward header
		// even when the user asks to hide the sender, so a widget always
		// shows which bot it is from" (task 106; Android
		// jni/twidget/widget-sandbox/docs/tgw-format.md, "Who may send").
		widget := botwidgets.Is(m.GetMedia())
		m.Media = botwidgets.ForForward(m.GetMedia())
		// A video shared from a moment starts there for the one it is
		// forwarded to (video_timestamp; Android ShareAlert.java:2412-2416).
		videotimestamp.Forward(m.GetMedia(), request.GetVideoTimestamp())
		// So does a track of the Music section (task 139).
		musicmedia.Forward(m.GetMedia(), request.GetVideoTimestamp())
		// TODO(@benqi): rid is 0

		if m.GetGroupedId() != nil {
			groupedId := m.GetGroupedId().GetValue()
			if _, ok := groupedIds[groupedId]; !ok {
				groupedIds[groupedId] = rand.Int63()
			}
		}
		if request.DropAuthor && !widget {
			// "Hide sender name": a copy, as the user's own message
			// (drop_author; Android SendMessagesHelper.java:2535-2536). Its
			// media go without captions with drop_media_captions.
			m.FwdFrom = nil
			m.SavedPeerId = nil
			if saved {
				// As messages.sendMessage to Saved Messages.
				m.SavedPeerId = toPeer.ToPeer()
			}
			if request.DropMediaCaptions && hasCaption(m) {
				m.Message, m.Entities = "", nil
			}
		} else if mtproto.IsMusicMessage(m) {
			m.FwdFrom = nil
		} else {
			if m.FwdFrom == nil {
				var fwdFrom *mtproto.MessageFwdHeader
				if m.Views != nil || m.GetPost() {
					// A post of a channel (broadcast): from the channel.
					fwdFrom = mtproto.MakeTLMessageFwdHeader(&mtproto.MessageFwdHeader{
						Date: m.GetDate(),
					}).To_MessageFwdHeader()
					// fwdFrom.ChannelId = &wrapperspb.Int32Value{Value: fromPeer.PeerId}
					fwdFrom.ChannelPost = &wrapperspb.Int32Value{Value: m.Id}
					fwdFrom.PostAuthor = m.PostAuthor
					fwdFrom.FromId = mtproto.MakePeerChannel(fromPeer.PeerId)
					// TODO(@benqi): saved_from_peer and saved_from_msg_id??
				} else {
					var err error
					if fwdFrom, err = c.forwardOrigin(box); err != nil {
						c.Logger.Errorf("messages.forwardMessages - error: %v", err)
						return nil, err
					}
					m.Post = false
					m.PostAuthor = nil
				}

				if saved {
					if m.Views != nil || box.PeerType == mtproto.PEER_CHANNEL {
						// From a channel or a supergroup: the chat it
						// was saved from.
						fwdFrom.SavedFromPeer = box.Message.GetPeerId()
					} else {
						fwdFrom.SavedFromPeer = mtproto.MakePeerUser(box.SenderUserId)
					}
					fwdFrom.SavedFromMsgId = &wrapperspb.Int32Value{Value: m.Id}
					m.SavedPeerId = fwdFrom.SavedFromPeer
				} else {
					m.SavedPeerId = nil
				}
				m.FwdFrom = fwdFrom
			} else {
				if saved {
					if m.Views != nil || box.PeerType == mtproto.PEER_CHANNEL {
						// From a channel or a supergroup: the chat it
						// was saved from.
						m.FwdFrom.SavedFromPeer = box.Message.GetPeerId()
					} else {
						m.FwdFrom.SavedFromPeer = mtproto.MakePeerUser(box.SenderUserId)
					}
					m.FwdFrom.SavedFromMsgId = &wrapperspb.Int32Value{Value: m.Id}
					m.SavedPeerId = m.FwdFrom.SavedFromPeer
				} else {
					m.FwdFrom.SavedFromPeer = nil
					m.FwdFrom.SavedFromMsgId = nil
					m.SavedPeerId = nil
				}
			}
		}

		// TODO(@benqi): make message, ref sendMessage
		m.PeerId = toPeer.ToPeer()
		m.FromId = from
		m.Date = now
		m.Silent = request.Silent
		m.Post = false
		// The forward is no post: the signature stays in fwd_from, or goes
		// with drop_author; the clients draw a post_author left here as the
		// new message's own (tdesktop history_view_bottom_info.cpp:677-684,
		// Android ChatMessageCell.java:18349-18354).
		m.PostAuthor = nil
		if m.GetGroupedId() != nil {
			groupedId := groupedIds[m.GetGroupedId().GetValue()]
			m.GroupedId = mtproto.MakeFlagsInt64(groupedId)
		} else {
			m.GroupedId = nil
		}
		m.ReplyTo = forwardTopicHeader(toPeer, request.GetTopMsgId(), request.GetReplyTo())
		// The sublist of a monoforum an admin forwards to.
		if sp := sublistPeer(c.MD.UserId, toPeer, request.GetReplyTo()); sp != nil {
			m.SavedPeerId = sp
		}
		if err := withSuggestedPost(m, toPeer, request.GetSuggestedPost()); err != nil {
			c.Logger.Errorf("messages.forwardMessages - error: %v", err)
			return nil, err
		}
		m.Reactions = nil
		if m.FwdFrom == nil {
			// A copy is the sender's own message and has no counters.
			m.Views, m.Forwards = nil, nil
		} else if m.Views != nil {
			// A forward keeps the post's views, as the clients show it when
			// they send it (Android SendMessagesHelper.java:2428-2431,
			// tdesktop history_item.cpp:692-694); the forwards are the
			// post's, and both are one flag of message.
			m.Forwards = wrapperspb.Int32(0)
		}
		if m.ReplyMarkup != nil {
			m.ReplyMarkup = m.ReplyMarkup.ToForwardMessage()
		}

		fwdOutboxList = append(fwdOutboxList, &msgpb.OutboxMessage{
			NoWebpage:    true,
			Background:   false,
			RandomId:     findRandomIdById(m.GetId()),
			Message:      withRepeatPeriod(m, request.GetScheduleDate(), request.GetScheduleRepeatPeriod()),
			ScheduleDate: request.GetScheduleDate(),
		})
	}

	return fwdOutboxList, nil
}

// forwardOrigin is the header of a forward by c's user of the message in
// box, which is not a forward itself: its author, or the author's name when
// their forward privacy hides the account from c's user, and the date it
// was sent. A reply to a message of another chat shows the same origin
// (reply_from).
func (c *MessagesCore) forwardOrigin(box *mtproto.MessageBox) (*mtproto.MessageFwdHeader, error) {
	fwdFrom := mtproto.MakeTLMessageFwdHeader(&mtproto.MessageFwdHeader{
		Date: box.GetMessage().GetDate(),
	}).To_MessageFwdHeader()
	// A message written as a channel or as the group (send_as, task 079)
	// comes from it, and names no account.
	if as := box.GetMessage().GetFromId(); as.GetPredicateName() == mtproto.Predicate_peerChannel {
		fwdFrom.FromId = as
		return fwdFrom, nil
	}
	fromId := box.SenderUserId
	linked, err := c.checkForwardPrivacy(fromId, c.MD.UserId)
	if err != nil {
		return nil, err
	}
	if linked {
		fwdFrom.FromId = mtproto.MakePeerUser(fromId)
	} else {
		// from_name is "The name of the user that originally sent the
		// message" (core.telegram.org/constructor/messageFwdHeader), not the
		// username.
		name, err := c.senderName(fromId)
		if err != nil {
			return nil, err
		}
		fwdFrom.FromName = &wrapperspb.StringValue{Value: name}
	}
	return fwdFrom, nil
}

// senderName is the name of a user as the header of a forward from them
// shows it when their privacy hides the account: first and last name.
func (c *MessagesCore) senderName(userId int64) (string, error) {
	u, err := c.svcCtx.Dao.UserClient.UserGetImmutableUser(c.ctx, &userpb.TLUserGetImmutableUser{Id: userId})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(u.FirstName() + " " + u.LastName()), nil
}

// hasCaption tells whether the text of m is the caption of its photo, file
// or item of the Music section, which drop_media_captions strips.
func hasCaption(m *mtproto.Message) bool {
	switch m.GetMedia().GetPredicateName() {
	case mtproto.Predicate_messageMediaPhoto, mtproto.Predicate_messageMediaDocument:
		return true
	}
	return musicmedia.Is(m.GetMedia())
}

// channelForwardSource loads the messages ids of a channel the account
// forwards, as boxes of the forward: their author is the sender (none for a
// post). A channel with forwards restricted is CHAT_FORWARDS_RESTRICTED.
func (c *MessagesCore) channelForwardSource(channelId int64, ids []int32) (*message.Vector_MessageBox, error) {
	mc, err := c.svcCtx.Dao.Channel.ChannelGetMutableChannel(c.ctx, &channelpb.TLChannelGetMutableChannel{ChannelId: channelId, Id: []int64{c.MD.UserId}})
	if err != nil {
		return nil, err
	}
	if mc.GetChannel().GetNoforwards() {
		return nil, mtproto.ErrChatForwardsRestricted
	}
	messages, err := c.svcCtx.Dao.Channel.ChannelGetMessages(c.ctx, &channelpb.TLChannelGetMessages{SelfId: c.MD.UserId, ChannelId: channelId, Id: ids})
	if err != nil {
		return nil, err
	}
	out := &message.Vector_MessageBox{}
	for _, m := range messages.GetDatas() {
		if m.GetPredicateName() != mtproto.Predicate_message {
			// Service messages are not forwarded.
			continue
		}
		out.Datas = append(out.Datas, &mtproto.MessageBox{
			UserId:       c.MD.UserId,
			MessageId:    m.GetId(),
			SenderUserId: m.GetFromId().GetUserId(),
			PeerType:     mtproto.PEER_CHANNEL,
			PeerId:       channelId,
			Message:      m,
		})
	}
	// Newest first, as biz message gives a user's messages: the forward
	// walks them back to send the oldest first.
	slices.SortFunc(out.Datas, func(a, b *mtproto.MessageBox) int { return int(b.MessageId) - int(a.MessageId) })
	return out, nil
}

// hasChosen tells whether the results hold an answer the viewer chose.
func hasChosen(r *mtproto.PollResults) bool {
	return slices.ContainsFunc(r.GetResults(), func(a *mtproto.PollAnswerVoters) bool { return a.GetChosen() })
}
