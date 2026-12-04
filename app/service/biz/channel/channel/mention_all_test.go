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

import (
	"testing"

	"github.com/teamgram/proto/mtproto"
)

func TestMentionedByAll(t *testing.T) {
	m := &mtproto.Message{Id: 7, Date: 100}
	member := func(userId, date int64) *ImmutableChannelParticipant {
		return &ImmutableChannelParticipant{UserId: userId, State: StateIn, Date: date}
	}
	hidden := member(4, 50)
	hidden.Hidden = true
	left := member(5, 50)
	left.State = StateLeft
	for _, c := range []struct {
		name string
		p    *ImmutableChannelParticipant
		bot  bool
		want bool
	}{
		{"member", member(2, 50), false, true},
		{"joined that second", member(2, 100), false, true},
		{"joined after", member(2, 101), false, false},
		{"author", member(1, 50), false, false},
		{"bot", member(3, 50), true, false},
		{"hidden", hidden, false, false},
		{"left", left, false, false},
		{"no row", nil, false, false},
	} {
		if got := MentionedByAll(c.p, c.bot, 1, m); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
