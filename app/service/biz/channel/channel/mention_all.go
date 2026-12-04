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

package channel

import "github.com/teamgram/proto/mtproto"

// MentionedByAll tells whether the "@all" of message m of a supergroup, by
// author, mentions the participant p (task 119, ADR 0076, p. 4): a member,
// neither hidden (the support ghost, ADR 0048) nor a bot (bot), not the
// author, and in the group when m was written. It is the rule of the rows of
// channel_message_mentions the send writes (msg dao.mentionAllRows), so the
// pushes, which name the message instead of its members, agree with them.
func MentionedByAll(p *ImmutableChannelParticipant, bot bool, author int64, m *mtproto.Message) bool {
	return p.Member() && !p.GetHidden() && !bot && p.GetUserId() != author && p.GetDate() <= int64(m.GetDate())
}
