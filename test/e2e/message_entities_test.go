//go:build e2e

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

package e2e

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
)

// TestMessagePhoneEntities: a phone number in a message reaches the
// recipient as a messageEntityPhone at its UTF-16 offset, which Android,
// Desktop and Web draw as a tel: link (the owner's report of 21.11: a
// number was plain text); a number without "+" is read as one of the
// sender's country, an e-mail address is a messageEntityEmail, and an
// edited text gets its entities anew.
func TestMessagePhoneEntities(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	alice, bob, peer := twoUsers(ctx, t)
	bobsPeer := peerOf(ctx, t, bob, alice)

	type entity struct {
		pred           string
		offset, length int32
	}
	received := func(text string) []entity {
		t.Helper()
		o, err := bob.c.Invoke(ctx, &mtproto.TLMessagesGetHistory{
			Constructor: bob.c.Constructor(mtproto.Predicate_messages_getHistory),
			Peer:        bobsPeer,
			Limit:       10,
		})
		if err != nil {
			t.Fatalf("messages.getHistory: %v", err)
		}
		for _, m := range messagesOf(t, o).GetMessages() {
			if m.GetMessage() != text {
				continue
			}
			out := []entity{}
			for _, e := range m.GetEntities() {
				out = append(out, entity{e.GetPredicateName(), e.GetOffset(), e.GetLength()})
			}
			return out
		}
		t.Fatalf("Bob has no message %q", text)
		return nil
	}

	// Alice's own number in national format, valid in her region (the
	// pool has Canadian area codes too): (AAA) 555-01NN.
	p := alice.phone
	text := "\U0001F4DE +7 999 123-45-67 или (" + p[2:5] + ") " + p[5:8] + "-" + p[8:] + ", a@pluma.chat"
	id := sendMessageID(ctx, t, alice, peer, text, randomID())
	want := []entity{
		{mtproto.Predicate_messageEntityPhone, 3, 16},
		{mtproto.Predicate_messageEntityPhone, 24, 14},
		{mtproto.Predicate_messageEntityEmail, 40, 12},
	}
	if got := received(text); !reflect.DeepEqual(got, want) {
		t.Errorf("the message's entities: %v, want %v", got, want)
	}

	edited := "позвони +7 999 765-43-21"
	editText(ctx, t, alice, peer, id, edited)
	want = []entity{{mtproto.Predicate_messageEntityPhone, 8, 16}}
	if got := received(edited); !reflect.DeepEqual(got, want) {
		t.Errorf("the edited message's entities: %v, want %v", got, want)
	}
}
