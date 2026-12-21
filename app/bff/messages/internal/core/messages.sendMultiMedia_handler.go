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
	"time"

	"github.com/teamgram/proto/mtproto"
	msgpb "github.com/teamgram/teamgram-server/app/messenger/msg/msg/msg"
	"github.com/teamgram/teamgram-server/pkg/business"
	"github.com/teamgram/teamgram-server/pkg/musicmedia"

	"github.com/zeromicro/go-zero/core/contextx"
	"github.com/zeromicro/go-zero/core/threading"
	"google.golang.org/protobuf/proto"
)

// MessagesSendMultiMedia
// messages.sendMultiMedia#f803138f flags:# silent:flags.5?true background:flags.6?true clear_draft:flags.7?true noforwards:flags.14?true peer:InputPeer reply_to_msg_id:flags.0?int multi_media:Vector<InputSingleMedia> schedule_date:flags.10?int send_as:flags.13?InputPeer = Updates;
func (c *MessagesCore) MessagesSendMultiMedia(in *mtproto.TLMessagesSendMultiMedia) (*mtproto.Updates, error) {
	// A connected business bot writes for its account (task 105).
	if _, err := c.businessAct(business.MethodSendMultiMedia, in.Peer); err != nil {
		c.Logger.Errorf("messages.sendMultiMedia - business connection: %v", err)
		return nil, err
	}
	if err := c.businessSend(in.ScheduleDate, in.GetQuickReplyShortcut(), in.GetSendAs()); err != nil {
		c.Logger.Errorf("messages.sendMultiMedia - business connection: %v", err)
		return nil, err
	}

	// peer
	var (
		peer       *mtproto.PeerUtil
		linkChatId int64
		err        error
	)

	peer = mtproto.FromInputPeer2(c.MD.UserId, in.Peer)
	switch peer.PeerType {
	case mtproto.PEER_SELF:
		peer.PeerType = mtproto.PEER_USER
	case mtproto.PEER_USER:
		//if !md.IsBot {
		//	hasBot = s.UserFacade.IsBot(ctx, peer.PeerId)
		//}
	case mtproto.PEER_CHAT:
	case mtproto.PEER_CHANNEL:
		//channel, _ := s.ChannelFacade.GetMutableChannel(ctx, peer.PeerId, md.UserId)
		//if channel != nil && channel.Channel.LinkedChatId > 0 {
		//	linkChatId = channel.Channel.LinkedChatId
		//}
	default:
		c.Logger.Errorf("invalid peer: %v", in.Peer)
		err = mtproto.ErrPeerIdInvalid
		return nil, err
	}

	// 1. draft
	//if request.GetClearDraft() {
	//	go func() {
	//		s.doClearDraft(ctx, md.UserId, md.AuthId, peer)
	//	}()
	//}

	/////////////////////////////////////////////////////////////////////////////////////
	/*
		messages.sendMultiMedia

		flags	#	Flags, see TL conditional fields
		silent	flags.5?true	Whether to send the album silently (no notification triggered)
		background	flags.6?true	Send in background?
		clear_draft	flags.7?true	Whether to clear drafts
		peer	InputPeer	The destination chat
		reply_to_msg_id	flags.0?int	The message to reply to
		multi_media	Vector<InputSingleMedia>	The medias to send
		schedule_date	flags.10?int	Scheduled message date for scheduled messages
	*/

	// An album for a quick reply shortcut (task 105).
	if err = c.checkQuickReplySend(peer, in.GetQuickReplyShortcut(), in.ScheduleDate); err != nil {
		c.Logger.Errorf("messages.sendMultiMedia - error: %v", err)
		return nil, err
	}
	groupedId, err := c.svcCtx.Dao.IDGenClient2.NextId(c.ctx)
	if err != nil {
		return nil, err
	}
	// The peer the messages come from (send_as, task 079).
	from, err := c.sendFrom(peer, in.GetSendAs())
	if err != nil {
		c.Logger.Errorf("messages.sendMultiMedia - error: %v", err)
		return nil, err
	}

	//, &idgen.TLIdgenNextId{
	//	Constructor:          0,
	//	XXX_NoUnkeyedLiteral: struct{}{},
	//	XXX_unrecognized:     nil,
	//	XXX_sizecache:        0,
	//}) & types.Int64Value{Value: idgen.GetUUID()}

	// Every message of the album replies to the same message.
	replyTo, err := c.makeReplyHeader(peer, in.GetReplyToMsgId(), in.GetReplyTo())
	if err != nil {
		c.Logger.Errorf("messages.sendMultiMedia - error: %v", err)
		return nil, err
	}
	outboxMultiMedia := make([]*msgpb.OutboxMessage, 0, len(in.MultiMedia))
	// The media of each message, for the recent stickers once sent.
	sentMedia := make([]*mtproto.MessageMedia, 0, len(in.MultiMedia))
	for _, media := range in.MultiMedia {
		/*
			inputSingleMedia

			media	InputMedia	The media
			random_id	long	Unique client media ID required to prevent message resending
			message	string	A caption for the media
			entities	flags.0?Vector<MessageEntity>	Message entities for styled text
		*/
		if err := c.checkCaption(media.Message); err != nil {
			c.Logger.Errorf("messages.sendMultiMedia: %v", err)
			return nil, err
		}

		outMessage := mtproto.MakeTLMessage(&mtproto.Message{
			Out:                  true,
			Mentioned:            false,
			MediaUnread:          false,
			Silent:               in.Silent,
			Post:                 false,
			FromScheduled:        false,
			Legacy:               false,
			EditHide:             false,
			Pinned:               false,
			Noforwards:           in.Noforwards,
			InvertMedia:          in.InvertMedia,
			Id:                   0,
			FromId:               from,
			PeerId:               peer.ToPeer(),
			SavedPeerId:          nil,
			FwdFrom:              nil,
			ViaBotId:             nil,
			ReplyTo:              nil,
			Date:                 int32(time.Now().Unix()),
			Message:              media.Message,
			Media:                nil,
			ReplyMarkup:          nil, // request.ReplyMarkup,
			Entities:             media.Entities,
			Views:                nil,
			Forwards:             nil,
			Replies:              nil,
			EditDate:             nil,
			PostAuthor:           nil,
			GroupedId:            mtproto.MakeFlagsInt64(groupedId),
			Reactions:            nil,
			RestrictionReason:    nil,
			TtlPeriod:            nil,
			QuickReplyShortcutId: nil,
			Effect:               in.Effect,
			Factcheck:            nil,
		}).To_Message()

		c.businessMessage(outMessage)

		// Fix SavedPeerId
		if peer.IsSelfUser(c.MD.UserId) {
			outMessage.SavedPeerId = peer.ToPeer()
		}
		// The sublist of a monoforum.
		if sp := sublistPeer(c.MD.UserId, peer, in.GetReplyTo()); sp != nil {
			outMessage.SavedPeerId = sp
		}

		// Fix ReplyToMsgId
		if replyTo != nil {
			outMessage.ReplyTo = proto.Clone(replyTo).(*mtproto.MessageReplyHeader)
		}

		if linkChatId > 0 {
			outMessage.Replies = mtproto.MakeTLMessageReplies(&mtproto.MessageReplies{
				Comments:       true,
				Replies:        0,
				RepliesPts:     0,
				RecentRepliers: nil,
				ChannelId:      mtproto.MakeFlagsInt64(linkChatId),
				MaxId:          nil,
				ReadMaxId:      nil,
			}).To_MessageReplies()
		}

		outMessage.Media, err = c.makeMediaByInputMedia(media.GetMedia())
		if err != nil {
			c.Logger.Errorf("messages.sendMultiMedia: %v", err)
			return nil, err
		}
		if musicmedia.Is(outMessage.Media) {
			// The items of the Music section sent together are messages of
			// their own (task 139). A client that does not read them shows a
			// note in place of each, and a group is made by grouped_id alone,
			// whatever is in it (iOS ChatHistoryEntriesForView.swift:263-300,
			// Web K bubbles.ts:9664-9677, which draws one bubble for all).
			outMessage.GroupedId = nil
		}
		//outMessage, _ = c.fixMessageEntities(c.MD.UserId, peer, true, outMessage, func() bool {
		//	hasBot := c.MD.IsBot
		//	if !hasBot {
		//		//isBot, _ := c.svcCtx.Dao.UserClient.UserIsBot(c.ctx, &userpb.TLUserIsBot{
		//		//	Id: peer.PeerId,
		//		//})
		//		//hasBot = mtproto.FromBool(isBot)
		//	}
		//
		//	return hasBot
		//})
		sentMedia = append(sentMedia, outMessage.Media)
		outboxMultiMedia = append(outboxMultiMedia, msgpb.MakeTLOutboxMessage(&msgpb.OutboxMessage{
			NoWebpage:    true,
			Background:   in.Background,
			RandomId:     media.RandomId,
			Message:      outMessage,
			ScheduleDate: in.ScheduleDate,
		}).To_OutboxMessage())
	}

	// A code in a caption of the album (task 098).
	captions := make([]string, 0, len(in.MultiMedia))
	for _, media := range in.MultiMedia {
		captions = append(captions, media.GetMessage())
	}
	if shortcut := in.GetQuickReplyShortcut(); shortcut != nil {
		rUpdate, err := c.addQuickReplyMessages(shortcut, outboxMultiMedia)
		if err != nil {
			c.Logger.Errorf("messages.sendMultiMedia - quick reply: %v", err)
			return nil, err
		}
		c.invalidateSentLoginCodes(captions...)
		for i, media := range in.MultiMedia {
			c.addRecentStickers(media.GetMedia(), sentMedia[i])
		}
		return rUpdate, nil
	}

	rUpdate, err := c.svcCtx.Dao.MsgClient.MsgSendMessageV2(
		c.ctx,
		&msgpb.TLMsgSendMessageV2{
			UserId:    c.MD.UserId,
			AuthKeyId: c.MD.PermAuthKeyId,
			PeerType:  peer.PeerType,
			PeerId:    peer.PeerId,
			Message:   outboxMultiMedia,
		})

	if err != nil {
		c.Logger.Errorf("messages.sendMedia#c8f16791 - error: %v", err)
		return nil, err
	}
	c.invalidateSentLoginCodes(captions...)
	// The recent stickers and the draft are the account's, not the bot's:
	// a bot's send leaves them.
	if c.business != nil {
		return c.businessReply(rUpdate)
	}
	// The stickers of an album are recent ones as those of messages.sendMedia
	// (task 081), in the order of the album: the last on top, as Android
	// and iOS order them by message (MessagesController.java:22010,
	// StateReplay+Finalize.swift:257-266).
	for i, media := range in.MultiMedia {
		c.addRecentStickers(media.GetMedia(), sentMedia[i])
	}

	if in.ClearDraft {
		ctx := contextx.ValueOnlyFrom(c.ctx)
		threading.GoSafe(func() {
			c.clearSentDraft(ctx, peer, in.GetReplyTo())
		})
	}

	return rUpdate, nil
}
