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

package mtproto

import (
	"encoding/binary"
	"testing"
)

// pluma: TestChatBannedRightsPlumaFlags: mention_all (bit 31) and its marker
// mention_all_known (bit 30) go over the wire and back (task 119, ADR 0076).
func TestChatBannedRightsPlumaFlags(t *testing.T) {
	in := MakeTLChatBannedRights(&ChatBannedRights{SendPolls: true, MentionAllKnown: true, MentionAll: true, UntilDate: 1234})
	x := NewEncodeBuf(64)
	if err := in.Encode(x, 233); err != nil {
		t.Fatal(err)
	}
	raw := x.GetBuf()
	if flags := binary.LittleEndian.Uint32(raw[4:8]); flags != 1<<8|1<<30|1<<31 {
		t.Fatalf("flags %032b", flags)
	}
	d := NewDecodeBuf(raw)
	obj := d.Object()
	if err := d.GetError(); err != nil {
		t.Fatal(err)
	}
	out, ok := obj.(*TLChatBannedRights)
	if !ok {
		t.Fatalf("decoded %T", obj)
	}
	if !out.GetSendPolls() || !out.GetMentionAll() || !out.GetMentionAllKnown() || out.GetSendMessages() || out.GetUntilDate() != 1234 {
		t.Fatalf("decoded %v", out)
	}
}

// pluma: TestBannedRightsPlumaBits: manage_linked_peers and mention_all
// survive the conversion to the stored form and back; the marker is read
// from a request but never comes back out of the stored form.
func TestBannedRightsPlumaBits(t *testing.T) {
	r := MakeTLChatBannedRights(&ChatBannedRights{ManageLinkedPeers: true, MentionAllKnown: true, MentionAll: true, UntilDate: 99}).To_ChatBannedRights()
	b := r.ToBannedRights()
	if b&BANNED_MANAGE_LINKED_PEERS == 0 || b&BANNED_MENTION_ALL == 0 || b&BANNED_MENTION_ALL_KNOWN == 0 || int32(b>>32) != 99 {
		t.Fatalf("stored %x", int64(b))
	}
	back := b.ToChatBannedRights()
	if !back.GetManageLinkedPeers() || !back.GetMentionAll() || back.GetMentionAllKnown() || back.GetUntilDate() != 99 {
		t.Fatalf("back %v", back)
	}
	if back.NoBanRights() {
		t.Fatal("mention_all alone is a restriction")
	}
	// The flags of a channels row are an int: bit 31 reads as negative.
	bits := uint32(BANNED_MENTION_ALL | BANNED_SEND_POLLS)
	flags := int32(bits)
	if flags >= 0 {
		t.Fatalf("flags %d", flags)
	}
	if got := BannedRights(uint32(flags)).ToChatBannedRights(); !got.GetMentionAll() || !got.GetSendPolls() || got.GetUntilDate() != 0 {
		t.Fatalf("from the int column %v", got)
	}
}
