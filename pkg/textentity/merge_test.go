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

package textentity

import (
	"testing"

	"github.com/teamgram/proto/mtproto"
)

func TestUnblocked(t *testing.T) {
	phone := Entity{Kind: Phone, Offset: 10, Length: 12}
	bold := mtproto.MakeTLMessageEntityBold(&mtproto.MessageEntity{Offset: 5, Length: 10}).To_MessageEntity()
	spoiler := mtproto.MakeTLMessageEntitySpoiler(&mtproto.MessageEntity{Offset: 10, Length: 12}).To_MessageEntity()
	code := mtproto.MakeTLMessageEntityCode(&mtproto.MessageEntity{Offset: 20, Length: 4}).To_MessageEntity()
	textURL := mtproto.MakeTLMessageEntityTextUrl(&mtproto.MessageEntity{Offset: 0, Length: 11, Url: "https://a.example/"}).To_MessageEntity()
	same := mtproto.MakeTLMessageEntityPhone(&mtproto.MessageEntity{Offset: 10, Length: 12}).To_MessageEntity()
	after := mtproto.MakeTLMessageEntityCode(&mtproto.MessageEntity{Offset: 22, Length: 3}).To_MessageEntity()
	quote := func(offset, length int32) *mtproto.MessageEntity {
		return mtproto.MakeTLMessageEntityBlockquote(&mtproto.MessageEntity{Offset: offset, Length: length}).To_MessageEntity()
	}
	for _, tc := range []struct {
		name   string
		sender []*mtproto.MessageEntity
		kept   bool
	}{
		{name: "none", kept: true},
		{name: "bold across it", sender: []*mtproto.MessageEntity{bold}, kept: true},
		{name: "a spoiler over it", sender: []*mtproto.MessageEntity{spoiler}, kept: true},
		{name: "code inside it", sender: []*mtproto.MessageEntity{code}},
		{name: "a text link into it", sender: []*mtproto.MessageEntity{textURL}},
		{name: "the same entity again", sender: []*mtproto.MessageEntity{same}},
		{name: "code right after it", sender: []*mtproto.MessageEntity{after}, kept: true},
		{name: "a quote around it", sender: []*mtproto.MessageEntity{quote(0, 30)}, kept: true},
		{name: "a quote of it exactly", sender: []*mtproto.MessageEntity{quote(10, 12)}, kept: true},
		{name: "a quote starting inside it", sender: []*mtproto.MessageEntity{quote(15, 20)}},
		{name: "a quote ending inside it", sender: []*mtproto.MessageEntity{quote(0, 15)}},
		{name: "a quote before it", sender: []*mtproto.MessageEntity{quote(0, 10)}, kept: true},
	} {
		got := Unblocked([]Entity{phone}, tc.sender)
		if kept := len(got) == 1; kept != tc.kept {
			t.Errorf("%s: kept %v, want %v", tc.name, kept, tc.kept)
		}
	}
}
