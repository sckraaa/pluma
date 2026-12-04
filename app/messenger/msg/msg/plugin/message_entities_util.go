// Copyright 2024 Teamgram Authors
//  All rights reserved.
//
// Author: Benqi (wubenqi@gmail.com)
//

package plugin

import (
	"context"
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
	"sort"
	"strings"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/textentity"
	"github.com/teamgram/teamgram-server/pkg/webpage"
)

func RemakeMessage(ctx context.Context, plugin MsgPlugin, message *mtproto.Message, fromId int64, noWebpage bool, hasBot func() bool) *mtproto.Message {
	var entities mtproto.MessageEntitySlice

	// pluma: the card of the message's first link (task 023), hidden links
	// (messageEntityTextUrl) included. A message with media of its own (a
	// photo with a caption) keeps it, and so does one with the card the
	// client chose (inputMediaWebPage: manual). A card of an earlier text
	// (an edit) is made anew, or dropped with the link.
	switch media := message.GetMedia(); {
	case media.GetPredicateName() == mtproto.Predicate_messageMediaWebPage && !media.GetManual():
		message.Media = nil
		fallthrough
	case media == nil || media.GetPredicateName() == mtproto.Predicate_messageMediaEmpty:
		if link := webpage.FirstLink(message.Message, message.Entities); !noWebpage && link != "" && plugin != nil {
			if page, _ := plugin.GetWebpagePreview(ctx, link); page != nil {
				message.Media = mtproto.MakeTLMessageMediaWebPage(&mtproto.MessageMedia{
					Webpage: page,
				}).To_MessageMedia()
			}
		}
	}

	for _, entity := range message.Entities {
		switch entity.PredicateName {
		case mtproto.Predicate_inputMessageEntityMentionName:
			if entity.GetUserId_INPUTUSER().GetPredicateName() == mtproto.Predicate_inputUserSelf {
				entity.UserId_INPUTUSER.UserId = fromId
			}

			if entity.UserId_INPUTUSER.UserId != 0 {
				// TODO(@benqi): check user_id
				entityMentionName := mtproto.MakeTLMessageEntityMentionName(&mtproto.MessageEntity{
					Offset:       entity.Offset,
					Length:       entity.Length,
					UserId_INT64: entity.UserId_INPUTUSER.UserId,
				})

				entities = append(entities, entityMentionName.To_MessageEntity())
			}
			// }
		default:
			entities = append(entities, entity)
		}
	}

	// pluma: the entities the server makes (pkg/textentity), where the
	// sender's own formatting leaves room for them. A phone number without
	// "+" is read as one of the sender's country.
	found := textentity.Find(message.Message, textentity.Options{
		BotCommands: hasBot,
		PhoneRegion: func() string {
			if plugin == nil {
				return ""
			}
			return plugin.UserPhoneRegion(ctx, fromId)
		},
	})
	found, entities = textentity.Merge(found, entities)
	for _, f := range found {
		entities = append(entities, makeEntity(ctx, plugin, f))
	}

	sort.Stable(entities)
	message.Entities = entities
	return message
}

// makeEntity returns the message entity of a found one. The entity of an
// @username carries the user it names, the one of a hashtag its text (the
// hashtag index, dao.replaceHashTags).
func makeEntity(ctx context.Context, plugin MsgPlugin, f textentity.Entity) *mtproto.MessageEntity {
	e := &mtproto.MessageEntity{Offset: f.Offset, Length: f.Length}
	switch f.Kind {
	case textentity.Mention:
		// "@all" mentions every member (pkg/mentionall) and is no username.
		if plugin != nil && !strings.EqualFold(f.Text, "@all") {
			if v, _ := plugin.UsernameResolveUsername(ctx, &user.TLUserResolveUsername{
				Username: f.Text[1:],
			}); v.GetPredicateName() == mtproto.Predicate_peerUser {
				e.UserId_INT64 = v.UserId
			}
		}
		return mtproto.MakeTLMessageEntityMention(e).To_MessageEntity()
	case textentity.Hashtag:
		e.Url = f.Text
		return mtproto.MakeTLMessageEntityHashtag(e).To_MessageEntity()
	case textentity.Cashtag:
		return mtproto.MakeTLMessageEntityCashtag(e).To_MessageEntity()
	case textentity.BotCommand:
		return mtproto.MakeTLMessageEntityBotCommand(e).To_MessageEntity()
	case textentity.Phone:
		return mtproto.MakeTLMessageEntityPhone(e).To_MessageEntity()
	case textentity.BankCard:
		return mtproto.MakeTLMessageEntityBankCard(e).To_MessageEntity()
	case textentity.Email:
		return mtproto.MakeTLMessageEntityEmail(e).To_MessageEntity()
	default:
		return mtproto.MakeTLMessageEntityUrl(e).To_MessageEntity()
	}
}
