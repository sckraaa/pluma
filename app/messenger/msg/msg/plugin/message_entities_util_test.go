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

package plugin

import (
	"context"
	"reflect"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/biz/user/user"
)

// cards gives every link the card with its address as the title; the
// sender's phone numbers are of region.
type cards struct {
	asked   []string
	region  string
	regions int
}

func (c *cards) UserPhoneRegion(context.Context, int64) string {
	c.regions++
	return c.region
}

func (c *cards) UsernameResolveUsername(_ context.Context, in *user.TLUserResolveUsername) (*mtproto.Peer, error) {
	if in.GetUsername() == "bob123" {
		return mtproto.MakePeerUser(7), nil
	}
	return nil, nil
}

func (c *cards) GetWebpagePreview(_ context.Context, url string) (*mtproto.WebPage, error) {
	c.asked = append(c.asked, url)
	return mtproto.MakeTLWebPage(&mtproto.WebPage{Id: 1, Url_STRING: url, Title: mtproto.MakeFlagsString(url)}).To_WebPage(), nil
}

// The card of a message (task 023): of its first link, hidden ones
// included; a message with media of its own or with the card the client
// chose keeps it; a card made of an earlier text is made anew.
func TestRemakeMessageCard(t *testing.T) {
	photo := mtproto.MakeTLMessageMediaPhoto(&mtproto.MessageMedia{}).To_MessageMedia()
	card := func(url string, manual bool) *mtproto.MessageMedia {
		return mtproto.MakeTLMessageMediaWebPage(&mtproto.MessageMedia{
			Manual:  manual,
			Webpage: mtproto.MakeTLWebPage(&mtproto.WebPage{Id: 2, Url_STRING: url}).To_WebPage(),
		}).To_MessageMedia()
	}
	hidden := mtproto.MakeTLMessageEntityTextUrl(&mtproto.MessageEntity{Offset: 0, Length: 4, Url: "https://hidden.example/"}).To_MessageEntity()
	for _, tc := range []struct {
		name      string
		text      string
		entities  []*mtproto.MessageEntity
		media     *mtproto.MessageMedia
		noWebpage bool
		want      string // the card's address; "" for none
		keep      *mtproto.MessageMedia
	}{
		{name: "plain text", text: "no links"},
		{name: "a link", text: "see https://a.example/x and b.example", want: "https://a.example/x"},
		{name: "a hidden link first", text: "here https://a.example/", entities: []*mtproto.MessageEntity{hidden}, want: "https://hidden.example/"},
		{name: "no_webpage", text: "see https://a.example/", noWebpage: true},
		{name: "empty media", text: "see https://a.example/", media: mtproto.MakeTLMessageMediaEmpty(nil).To_MessageMedia(), want: "https://a.example/"},
		{name: "a photo", text: "see https://a.example/", media: photo, keep: photo},
		{name: "a chosen card", text: "see https://a.example/", media: card("https://chosen.example/", true), want: "https://chosen.example/"},
		{name: "an edited link", text: "now https://new.example/", media: card("https://old.example/", false), want: "https://new.example/"},
		{name: "a dropped link", text: "no link now", media: card("https://old.example/", false)},
		{name: "a dropped link, no_webpage", text: "https://new.example/", media: card("https://old.example/", false), noWebpage: true},
	} {
		m := &mtproto.Message{Message: tc.text, Entities: tc.entities, Media: tc.media}
		m = RemakeMessage(context.Background(), &cards{}, m, 1, tc.noWebpage, func() bool { return false })
		switch {
		case tc.keep != nil:
			if m.Media != tc.keep {
				t.Errorf("%s: media %v, want kept", tc.name, m.Media)
			}
		case tc.want == "":
			if p := m.GetMedia().GetPredicateName(); p != "" && p != mtproto.Predicate_messageMediaEmpty {
				t.Errorf("%s: media %v, want none", tc.name, m.Media)
			}
		default:
			if got := m.GetMedia().GetWebpage().GetUrl_STRING(); got != tc.want {
				t.Errorf("%s: card of %q, want %q", tc.name, got, tc.want)
			}
		}
	}
}

// A phone number in a text is a messageEntityPhone at its UTF-16 offset,
// as Telegram's server marks it (the owner's report of 21.11: a number
// was plain text); a number without "+" is one of the sender's country.
// The sender's entities keep theirs; a message remade again (a scheduled
// one sent, an edit) gets no second copy.
func TestRemakeMessageEntities(t *testing.T) {
	type e struct {
		pred           string
		offset, length int32
	}
	bold := mtproto.MakeTLMessageEntityBold(&mtproto.MessageEntity{Offset: 0, Length: 30}).To_MessageEntity()
	code := mtproto.MakeTLMessageEntityCode(&mtproto.MessageEntity{Offset: 9, Length: 16}).To_MessageEntity()
	for _, tc := range []struct {
		name     string
		text     string
		entities []*mtproto.MessageEntity
		want     []e
		regions  int
	}{
		{name: "an international number", text: "\U0001F4DE тел. +7 999 123-45-67",
			want: []e{{mtproto.Predicate_messageEntityPhone, 8, 16}}},
		{name: "a national number", text: "звони 8 (999) 123-45-67, жду",
			want: []e{{mtproto.Predicate_messageEntityPhone, 6, 17}}, regions: 2},
		{name: "a bold number", text: "call me +7 999 123-45-67", entities: []*mtproto.MessageEntity{bold},
			want: []e{{mtproto.Predicate_messageEntityBold, 0, 30}, {mtproto.Predicate_messageEntityPhone, 8, 16}}},
		{name: "a number in code", text: "call me +7 999 123-45-67", entities: []*mtproto.MessageEntity{code},
			want: []e{{mtproto.Predicate_messageEntityCode, 9, 16}}},
		{name: "e-mail, cashtag, card", text: "a@pluma.chat $USD 4556728228023269",
			want: []e{{mtproto.Predicate_messageEntityEmail, 0, 12}, {mtproto.Predicate_messageEntityCashtag, 13, 4},
				{mtproto.Predicate_messageEntityBankCard, 18, 16}}},
		{name: "a mention and a hashtag with punctuation", text: "@support, #news.",
			want: []e{{mtproto.Predicate_messageEntityMention, 0, 8}, {mtproto.Predicate_messageEntityHashtag, 10, 5}}},
	} {
		plugin := &cards{region: "RU"}
		m := &mtproto.Message{Message: tc.text, Entities: tc.entities}
		m = RemakeMessage(context.Background(), plugin, m, 1, true, func() bool { return false })
		m = RemakeMessage(context.Background(), plugin, m, 1, true, func() bool { return false })
		got := []e{}
		for _, x := range m.Entities {
			got = append(got, e{x.GetPredicateName(), x.GetOffset(), x.GetLength()})
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: entities %v, want %v", tc.name, got, tc.want)
		}
		if plugin.regions != tc.regions {
			t.Errorf("%s: the region asked %d times, want %d", tc.name, plugin.regions, tc.regions)
		}
	}
}

// iOS sends the automatic entities it shows with the message. The server's
// own take their place: they carry the user mentioned and the hashtag's text,
// and an e-mail is no link. What only the client found stays.
func TestRemakeMessageClientEntities(t *testing.T) {
	m := &mtproto.Message{Message: "@bob123 #tag a@pluma.chat пример.рф", Entities: []*mtproto.MessageEntity{
		mtproto.MakeTLMessageEntityMention(&mtproto.MessageEntity{Offset: 0, Length: 7}).To_MessageEntity(),
		mtproto.MakeTLMessageEntityHashtag(&mtproto.MessageEntity{Offset: 8, Length: 4}).To_MessageEntity(),
		mtproto.MakeTLMessageEntityUrl(&mtproto.MessageEntity{Offset: 13, Length: 12}).To_MessageEntity(),
		mtproto.MakeTLMessageEntityUrl(&mtproto.MessageEntity{Offset: 26, Length: 9}).To_MessageEntity(),
	}}
	m = RemakeMessage(context.Background(), &cards{}, m, 1, true, func() bool { return false })
	want := []string{mtproto.Predicate_messageEntityMention, mtproto.Predicate_messageEntityHashtag,
		mtproto.Predicate_messageEntityEmail, mtproto.Predicate_messageEntityUrl}
	if len(m.Entities) != len(want) {
		t.Fatalf("entities %v", m.Entities)
	}
	for i, e := range m.Entities {
		if e.GetPredicateName() != want[i] {
			t.Errorf("entity %d: %v, want %s", i, e, want[i])
		}
	}
	if !mtproto.CheckHasMention(m.Entities, 7) || m.Entities[1].GetUrl() != "#tag" {
		t.Errorf("the user or the hashtag is missing: %v", m.Entities)
	}
}
