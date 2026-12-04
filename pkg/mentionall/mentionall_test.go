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

package mentionall

import (
	"reflect"
	"testing"

	"github.com/teamgram/proto/mtproto"
)

func entity(predicate string, offset, length int32) *mtproto.MessageEntity {
	return &mtproto.MessageEntity{PredicateName: predicate, Offset: offset, Length: length}
}

func TestFind(t *testing.T) {
	for _, c := range []struct {
		text string
		want []Span
	}{
		{"@all", []Span{{0, 4}}},
		{"hi @all", []Span{{3, 4}}},
		{"@All and @ALL", []Span{{0, 4}, {9, 4}}},
		{"hi @all, come", []Span{{3, 4}}},
		{"@all!", []Span{{0, 4}}},
		{"(@all)", []Span{{1, 4}}},
		{"line\n@all", []Span{{5, 4}}},
		{"@allison", nil},
		{"@all_team", nil},
		{"@all2", nil},
		{"e@all", nil},
		{"mail@all.example", nil},
		{"@al", nil},
		{"@", nil},
		// UTF-16: an emoji outside the BMP is two units, a Cyrillic letter one.
		{"😀 @all", []Span{{3, 4}}},
		{"всем @all", []Span{{5, 4}}},
		// The username characters are ASCII alone, as Android's pattern.
		{"@allé", []Span{{0, 4}}},
	} {
		if got := Find(c.text, nil); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
}

// Inside code, pre, a link or a hidden link "@all" is text.
func TestFindMasked(t *testing.T) {
	const text = "x @all y"
	for _, p := range []string{mtproto.Predicate_messageEntityCode, mtproto.Predicate_messageEntityPre,
		mtproto.Predicate_messageEntityUrl, mtproto.Predicate_messageEntityTextUrl} {
		if got := Find(text, []*mtproto.MessageEntity{entity(p, 2, 4)}); got != nil {
			t.Errorf("%s: %v", p, got)
		}
	}
	bold := []*mtproto.MessageEntity{entity(mtproto.Predicate_messageEntityBold, 0, 8)}
	if got := Find(text, bold); len(got) != 1 {
		t.Errorf("bold: %v", got)
	}
}

// Mark leaves one mention without a user over "@all": the client's own and a
// wider automatic one are replaced, other entities stay, in order.
func TestMark(t *testing.T) {
	m := &mtproto.Message{
		PredicateName: mtproto.Predicate_message,
		Message:       "hi @all, see @alice",
		Entities: []*mtproto.MessageEntity{
			entity(mtproto.Predicate_messageEntityMention, 13, 6),
			entity(mtproto.Predicate_messageEntityMention, 3, 5), // "@all," made by a looser parser
			entity(mtproto.Predicate_messageEntityMention, 3, 4), // the client's
			entity(mtproto.Predicate_messageEntityBold, 0, 2),
		},
	}
	Mark(m)
	var got []string
	for _, e := range m.Entities {
		got = append(got, e.GetPredicateName()+":"+string(rune('0'+e.GetOffset()/10))+string(rune('0'+e.GetOffset()%10))+"+"+string(rune('0'+e.GetLength())))
		if e.GetUserId_INT64() != 0 {
			t.Errorf("a user on %v", e)
		}
	}
	want := []string{
		mtproto.Predicate_messageEntityBold + ":00+2",
		mtproto.Predicate_messageEntityMention + ":03+4",
		mtproto.Predicate_messageEntityMention + ":13+6",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	again := len(m.Entities)
	Mark(m)
	if len(m.Entities) != again {
		t.Fatalf("Mark twice: %d entities, then %d", again, len(m.Entities))
	}
}

func TestIn(t *testing.T) {
	m := &mtproto.Message{PredicateName: mtproto.Predicate_message, Message: "@all"}
	if !In(m) {
		t.Fatal("a message with @all")
	}
	m.FwdFrom = &mtproto.MessageFwdHeader{}
	if In(m) {
		t.Fatal("a forward mentions nobody")
	}
	if In(&mtproto.Message{PredicateName: mtproto.Predicate_messageService, Message: "@all"}) {
		t.Fatal("a service message")
	}
	if In(&mtproto.Message{PredicateName: mtproto.Predicate_message, Message: "@allison"}) {
		t.Fatal("@allison")
	}
}
