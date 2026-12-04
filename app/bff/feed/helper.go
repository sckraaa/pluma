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
