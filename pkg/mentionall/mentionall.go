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

// Package mentionall reads "@all", the mention of every member of a group
// (task 119, ADR 0076), in the text of a message. Telegram has no such
// mention; Pluma's is the standard messageEntityMention over the text "@all",
// without a user, which every client already shows as a mention.
//
// The rule of the text:
//   - "@all" in any case, as usernames are (@all, @All, @ALL);
//   - at the start of the text or after a white space or "(", where Android
//     sees a mention (MessageObject.java:7965, "(^|\s|\()@[a-zA-Z\d_]{1,32}");
//   - followed by the end of the text or by a character that cannot go on a
//     username, [A-Za-z0-9_]: "@all," and "@all!" are, "@allison" and
//     "@all_team" are not;
//   - not inside code, pre, a link or a hidden link, where nothing is a
//     mention.
//
// A username "all" cannot exist (at least 5 characters,
// account.updateUsername), so "@all" never names a user.
package mentionall

import (
	"sort"
	"unicode"
	"unicode/utf8"

	"github.com/teamgram/proto/mtproto"
)

// MaxMembers is the largest supergroup whose "@all" mentions its members:
// each mention is a row written with the group locked, so a larger group
// takes the error of the right (ADR 0076, p. 4). The clients read it as
// pluma_mention_all_max_members of the app config and do not offer "@all"
// above it.
const MaxMembers = 10000

// Span is the place of an "@all" in a text, in UTF-16 code units, as the
// offsets of message entities are.
type Span struct {
	Offset int32
	Length int32
}

// tagLen is the length of "@all", in bytes and in UTF-16 code units alike.
const tagLen = 4

// Find returns the places of "@all" in text, outside the entities where
// nothing is a mention (code, pre, url, textUrl), in order.
func Find(text string, entities []*mtproto.MessageEntity) []Span {
	var out []Span
	var at int32 // UTF-16 offset of i
	prev := rune(-1)
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == '@' && (prev == -1 || prev == '(' || unicode.IsSpace(prev)) && isTag(text[i:]) {
			if s := (Span{Offset: at, Length: tagLen}); !masked(s, entities) {
				out = append(out, s)
			}
		}
		prev = r
		at += utf16Len(r)
		i += size
	}
	return out
}

// isTag tells whether s starts with "@all" that no username character
// follows.
func isTag(s string) bool {
	if len(s) < tagLen || s[0] != '@' {
		return false
	}
	for i, c := range []byte{'a', 'l', 'l'} {
		if s[i+1]|0x20 != c {
			return false
		}
	}
	if len(s) == tagLen {
		return true
	}
	switch next := s[tagLen]; {
	case next >= 'a' && next <= 'z', next >= 'A' && next <= 'Z', next >= '0' && next <= '9', next == '_':
		return false
	}
	return true
}

func utf16Len(r rune) int32 {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// masked tells whether s lies within an entity where nothing is a mention.
func masked(s Span, entities []*mtproto.MessageEntity) bool {
	for _, e := range entities {
		switch e.GetPredicateName() {
		case mtproto.Predicate_messageEntityCode, mtproto.Predicate_messageEntityPre,
			mtproto.Predicate_messageEntityUrl, mtproto.Predicate_messageEntityTextUrl:
			if overlaps(s, e) {
				return true
			}
		}
	}
	return false
}

func overlaps(s Span, e *mtproto.MessageEntity) bool {
	return e.GetOffset() < s.Offset+s.Length && s.Offset < e.GetOffset()+e.GetLength()
}

// Mark gives each "@all" of m's text a messageEntityMention without a user,
// exactly over it, in place of any mention entity over it: the one the text's
// automatic entities made, or the client's own (iOS sends one,
// ChatControllerNode.swift:5021), which would show twice otherwise.
func Mark(m *mtproto.Message) {
	spans := Find(m.GetMessage(), m.GetEntities())
	if len(spans) == 0 {
		return
	}
	entities := make(mtproto.MessageEntitySlice, 0, len(m.GetEntities())+len(spans))
	for _, e := range m.GetEntities() {
		if e.GetPredicateName() == mtproto.Predicate_messageEntityMention && overlapsAny(spans, e) {
			continue
		}
		entities = append(entities, e)
	}
	for _, s := range spans {
		entities = append(entities, mtproto.MakeTLMessageEntityMention(&mtproto.MessageEntity{
			Offset: s.Offset,
			Length: s.Length,
		}).To_MessageEntity())
	}
	sort.Stable(entities)
	m.Entities = entities
}

func overlapsAny(spans []Span, e *mtproto.MessageEntity) bool {
	for _, s := range spans {
		if overlaps(s, e) {
			return true
		}
	}
	return false
}

// In tells whether m mentions every member: a message of its sender's own,
// not a forward, whose text or caption has "@all". Where it counts (a group,
// not a channel, a monoforum or the comments of a post) is the caller's to
// decide.
func In(m *mtproto.Message) bool {
	return m.GetPredicateName() == mtproto.Predicate_message && m.GetFwdFrom() == nil &&
		len(Find(m.GetMessage(), m.GetEntities())) > 0
}
