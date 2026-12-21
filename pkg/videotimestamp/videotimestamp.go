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

// Package videotimestamp keeps video_timestamp, the second a video of a
// message starts from ("start playing the video at the specified timestamp
// (seconds)", core.telegram.org/constructor/messageMediaDocument).
//
// A client sends it with the media of a message (inputMediaDocument and
// inputMediaUploadedDocument: iOS
// TelegramCore/PendingMessages/PendingMessageUploadedContent.swift:311-342,
// Desktop apiwrap.cpp:5500-5514 and, for an edit, api/api_editing.cpp:598-612)
// or with a forward (messages.forwardMessages: Android
// SendMessagesHelper.java:2752-2755, Web K appMessagesManager.ts:6714), and
// reads it from messageMediaDocument of the message, for a video only:
// Android MessageObject.java:13532-13538, Desktop history/history_item.cpp:465,
// iOS TelegramCore/ApiUtils/StoreMessage_Telegram.swift:571-601.
package videotimestamp

import (
	"github.com/teamgram/proto/mtproto"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// Of returns the video_timestamp that the media of document keeps when
// the client sent ts with it: ts for a video, nothing for another document
// or a negative ts (Android sends the flag for 0 and more only,
// SendMessagesHelper.java:2752).
func Of(ts *wrapperspb.Int32Value, document *mtproto.Document) *wrapperspb.Int32Value {
	if ts == nil || ts.GetValue() < 0 || !mtproto.IsVideoDocument(document) {
		return nil
	}
	return &wrapperspb.Int32Value{Value: ts.GetValue()}
}

// Forward sets on media, the media of a message that is forwarded, the
// video_timestamp that messages.forwardMessages came with. A forward
// without it, or of something that is not a video, goes with the media as
// the source has them.
func Forward(media *mtproto.MessageMedia, ts *wrapperspb.Int32Value) {
	if media.GetPredicateName() != mtproto.Predicate_messageMediaDocument {
		return
	}
	if v := Of(ts, media.GetDocument()); v != nil {
		media.VideoTimestamp = v
	}
}
