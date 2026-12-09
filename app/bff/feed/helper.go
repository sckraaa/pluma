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

// Package feed_helper answers the methods of the News feed (layers 235 and
// 236, task 121). The feed is off: news_feed of the app config is "disabled",
// which hides it in the clients (tdesktop api/api_news_feed.cpp), and every
// method is refused with ACCESS_DENIED, as Telegram refuses an account
// without it. The clients also report what is read outside the feed
// (messages.reportFeedEvents) and drop the report on this answer; any other
// error they retry.
package feed_helper

import (
	"context"

	"github.com/teamgram/proto/mtproto"
)

// Service is RPCFeed.
type Service struct{}

var _ mtproto.RPCFeedServer = (*Service)(nil)

func New() *Service {
	return &Service{}
}

// ChannelsEditChannelNews
// channels.editChannelNews
func (*Service) ChannelsEditChannelNews(context.Context, *mtproto.TLChannelsEditChannelNews) (*mtproto.Updates, error) {
	return nil, mtproto.ErrAccessDenied
}

// MessagesReportFeedEvents
// messages.reportFeedEvents
func (*Service) MessagesReportFeedEvents(context.Context, *mtproto.TLMessagesReportFeedEvents) (*mtproto.Bool, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedGetFeed
// feed.getFeed
func (*Service) FeedGetFeed(context.Context, *mtproto.TLFeedGetFeed) (*mtproto.Feed_FeedMessages, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedReadFeed
// feed.readFeed
func (*Service) FeedReadFeed(context.Context, *mtproto.TLFeedReadFeed) (*mtproto.Updates, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedGetForYou
// feed.getForYou
func (*Service) FeedGetForYou(context.Context, *mtproto.TLFeedGetForYou) (*mtproto.Feed_ForYouFeed, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedGetInterestCategories
// feed.getInterestCategories
func (*Service) FeedGetInterestCategories(context.Context, *mtproto.TLFeedGetInterestCategories) (*mtproto.Feed_InterestCategories, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedSetInterestCategories
// feed.setInterestCategories
func (*Service) FeedSetInterestCategories(context.Context, *mtproto.TLFeedSetInterestCategories) (*mtproto.Bool, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedLikePost
// feed.likePost
func (*Service) FeedLikePost(context.Context, *mtproto.TLFeedLikePost) (*mtproto.Bool, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedDislikePost
// feed.dislikePost
func (*Service) FeedDislikePost(context.Context, *mtproto.TLFeedDislikePost) (*mtproto.Bool, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedGetSponsoredMessages
// feed.getSponsoredMessages
func (*Service) FeedGetSponsoredMessages(context.Context, *mtproto.TLFeedGetSponsoredMessages) (*mtproto.Messages_SponsoredMessages, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedGetSettings
// feed.getSettings#c840bdc7 = FeedSettings;
func (*Service) FeedGetSettings(context.Context, *mtproto.TLFeedGetSettings) (*mtproto.FeedSettings, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedSetSelectedTab
// feed.setSelectedTab#fc22dbd8 open_added:Bool = FeedSettings;
func (*Service) FeedSetSelectedTab(context.Context, *mtproto.TLFeedSetSelectedTab) (*mtproto.FeedSettings, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedSetExpandedView
// feed.setExpandedView#d09bf9b7 expanded_view:Bool = FeedSettings;
func (*Service) FeedSetExpandedView(context.Context, *mtproto.TLFeedSetExpandedView) (*mtproto.FeedSettings, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedSetForYouSettings
// feed.setForYouSettings#de270467 flags:# translate_to_lang:flags.0?string do_not_translate_langs:flags.1?Vector<string> = FeedSettings;
func (*Service) FeedSetForYouSettings(context.Context, *mtproto.TLFeedSetForYouSettings) (*mtproto.FeedSettings, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedTranslatePosts
// feed.translatePosts#e6d7795e posts:Vector<InputFeedPost> to_lang:string = messages.TranslatedText;
func (*Service) FeedTranslatePosts(context.Context, *mtproto.TLFeedTranslatePosts) (*mtproto.Messages_TranslatedText, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedGetHiddenChannels
// feed.getHiddenChannels#ed7bf82b flags:# query:flags.0?string offset:string limit:int = feed.HiddenChannels;
func (*Service) FeedGetHiddenChannels(context.Context, *mtproto.TLFeedGetHiddenChannels) (*mtproto.Feed_HiddenChannels, error) {
	return nil, mtproto.ErrAccessDenied
}

// FeedSetChannelHidden
// feed.setChannelHidden#1e9646f1 channel:InputChannel hidden:Bool = Bool;
func (*Service) FeedSetChannelHidden(context.Context, *mtproto.TLFeedSetChannelHidden) (*mtproto.Bool, error) {
	return nil, mtproto.ErrAccessDenied
}
