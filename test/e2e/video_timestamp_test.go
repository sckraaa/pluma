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

//go:build e2e

package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// video_timestamp (task 131): the second a video starts from is kept with
// the media of the message it was sent with, whether the video is uploaded
// or sent by its id, and a forward that names one goes with it. A forward
// without one keeps what the source has; an edit keeps what it sends. A
// document that is not a video has none.
func TestVideoTimestamp(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	phones := testPhones(t, 2)
	alice := login(ctx, t, phones[0], "Alice")
	laptop := login(ctx, t, phones[0], "Alice")
	bob := login(ctx, t, phones[1], "Bob")
	toBob := peerOf(ctx, t, alice, bob)
	toAlice := peerOf(ctx, t, bob, alice)
	self := func(u *user) *mtproto.InputPeer {
		return &mtproto.InputPeer{Constructor: u.c.Constructor(mtproto.Predicate_inputPeerSelf)}
	}
	// Devices get pushed updates only after they asked for the state.
	getState(ctx, t, laptop)
	getState(ctx, t, bob)
	// pushed waits on u for a pushed forward with the video_timestamp want.
	pushed := func(what string, u *user, want int32) {
		t.Helper()
		wait, stop := context.WithTimeout(ctx, 30*time.Second)
		defer stop()
		if _, err := u.c.WaitUpdate(wait, func(us *mtproto.Updates) bool {
			for _, m := range newMessages(us) {
				if ts := m.GetMedia().GetVideoTimestamp(); m.GetFwdFrom() != nil && ts != nil && ts.GetValue() == want {
					return true
				}
			}
			return false
		}); err != nil {
			t.Errorf("%s: no pushed forward with video_timestamp %d: %v", what, want, err)
		}
	}

	// stamp is the video_timestamp of the message id as u reads it in the
	// history with peer, -1 for none, and the message.
	stamp := func(u *user, peer *mtproto.InputPeer, id int32) (int32, *mtproto.Message) {
		t.Helper()
		for _, m := range historyMessages(ctx, t, u, peer) {
			if m.GetId() != id {
				continue
			}
			if m.GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaDocument {
				t.Fatalf("message %d has the media %s", id, m.GetMedia().GetPredicateName())
			}
			if ts := m.GetMedia().GetVideoTimestamp(); ts != nil {
				return ts.GetValue(), m
			}
			return -1, m
		}
		t.Fatalf("message %d is not in the history", id)
		return 0, nil
	}
	// answered is the video_timestamp of the message that a send or a
	// forward answered with, -1 for none, and its id.
	answered := func(what string, o mtproto.TLObject, err error) (int32, int32) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		msgs := newMessages(o.(interface{ To_Updates() *mtproto.Updates }).To_Updates())
		if len(msgs) != 1 || msgs[0].GetMedia().GetPredicateName() != mtproto.Predicate_messageMediaDocument {
			t.Fatalf("%s: %d messages in the answer", what, len(msgs))
		}
		if ts := msgs[0].GetMedia().GetVideoTimestamp(); ts != nil {
			return ts.GetValue(), msgs[0].GetId()
		}
		return -1, msgs[0].GetId()
	}
	send := func(what string, to *mtproto.InputPeer, media *mtproto.InputMedia) (int32, int32) {
		t.Helper()
		o, err := alice.c.Invoke(ctx, &mtproto.TLMessagesSendMedia{
			Constructor: alice.c.Constructor(mtproto.Predicate_messages_sendMedia),
			Peer:        to,
			Media:       media,
			RandomId:    randomID(),
		})
		return answered(what, o, err)
	}
	forward := func(what string, from *mtproto.InputPeer, id int32, to *mtproto.InputPeer, ts *wrapperspb.Int32Value) (int32, int32) {
		t.Helper()
		o, err := alice.c.Invoke(ctx, &mtproto.TLMessagesForwardMessages{
			Constructor:    alice.c.Constructor(mtproto.Predicate_messages_forwardMessages),
			FromPeer:       from,
			Id:             []int32{id},
			RandomId:       []int64{randomID()},
			ToPeer:         to,
			VideoTimestamp: ts,
		})
		return answered(what, o, err)
	}
	// bobSees waits until the newest message of Bob's history with Alice
	// is the n-th one and returns its video_timestamp, -1 for none.
	bobSees := func(what string, n int) int32 {
		t.Helper()
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if msgs := historyMessages(ctx, t, bob, toAlice); len(msgs) == n {
				if ts := msgs[0].GetMedia().GetVideoTimestamp(); ts != nil {
					return ts.GetValue()
				}
				return -1
			}
		}
		t.Fatalf("%s: Bob did not get the message %d", what, n)
		return 0
	}

	video := mtproto.MakeTLInputMediaUploadedDocument(&mtproto.InputMedia{
		File:     uploadFile(ctx, t, alice, record(t, "profile-video.mp4"), "video.mp4"),
		MimeType: "video/mp4",
		Attributes: []*mtproto.DocumentAttribute{
			mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{SupportsStreaming: true, W: 640, H: 640, Duration: 60, Duration_FLOAT64: 60, Duration_INT32: 60}).To_DocumentAttribute(),
		},
		VideoTimestamp: wrapperspb.Int32(42),
	}).To_InputMedia()

	// An uploaded video.
	ts, sent := send("the video", toBob, video)
	if ts != 42 {
		t.Fatalf("the answer of the send has video_timestamp %d, want 42", ts)
	}
	got, m := stamp(alice, toBob, sent)
	if got != 42 {
		t.Fatalf("the sender's history has video_timestamp %d, want 42", got)
	}
	if got = bobSees("the video", 1); got != 42 {
		t.Fatalf("the recipient's history has video_timestamp %d, want 42", got)
	}
	doc := m.GetMedia().GetDocument()
	byId := func(ts *wrapperspb.Int32Value) *mtproto.InputMedia {
		return mtproto.MakeTLInputMediaDocument(&mtproto.InputMedia{
			Id_INPUTDOCUMENT: mtproto.MakeTLInputDocument(&mtproto.InputDocument{
				Id: doc.GetId(), AccessHash: doc.GetAccessHash(), FileReference: doc.GetFileReference(),
			}).To_InputDocument(),
			VideoTimestamp: ts,
		}).To_InputMedia()
	}

	// The same video by its id, with another second and without one.
	if ts, _ = send("the video by its id", toBob, byId(wrapperspb.Int32(17))); ts != 17 {
		t.Errorf("the video sent by its id has video_timestamp %d, want 17", ts)
	}
	if got = bobSees("the video by its id", 2); got != 17 {
		t.Errorf("the recipient has video_timestamp %d for the video sent by its id, want 17", got)
	}
	if ts, _ = send("the video by its id, from its start", toBob, byId(nil)); ts != -1 {
		t.Errorf("the video sent by its id without video_timestamp has %d", ts)
	}
	if got = bobSees("the video by its id, from its start", 3); got != -1 {
		t.Errorf("the recipient has video_timestamp %d for a video sent without one", got)
	}

	// A forward that names a second: to Saved Messages, where the other
	// device of the account reads it, and to Bob.
	ts, saved := forward("the forward to Saved Messages", toBob, sent, self(alice), wrapperspb.Int32(7))
	if ts != 7 {
		t.Errorf("the forward with video_timestamp 7 answered %d", ts)
	}
	if got, m = stamp(laptop, self(laptop), saved); got != 7 || m.GetFwdFrom() == nil {
		t.Errorf("the other device reads the forward with video_timestamp %d, header %v; want 7 and a header", got, m.GetFwdFrom())
	}
	pushed("the forward to Saved Messages, on the other device", laptop, 7)
	if ts, _ = forward("the forward to Bob", toBob, sent, toBob, wrapperspb.Int32(7)); ts != 7 {
		t.Errorf("the forward to Bob with video_timestamp 7 answered %d", ts)
	}
	if got = bobSees("the forward to Bob", 4); got != 7 {
		t.Errorf("the recipient of the forward has video_timestamp %d, want 7", got)
	}
	pushed("the forward to Bob", bob, 7)
	// The start of the video is a second like any other.
	if ts, _ = forward("the forward from the start", toBob, sent, self(alice), wrapperspb.Int32(0)); ts != 0 {
		t.Errorf("the forward with video_timestamp 0 answered %d", ts)
	}
	// A forward that names none keeps the one of its source, also a
	// forward of a forward.
	if ts, _ = forward("the plain forward", toBob, sent, self(alice), nil); ts != 42 {
		t.Errorf("the forward without video_timestamp answered %d, want the source's 42", ts)
	}
	if ts, _ = forward("the forward of a forward", self(alice), saved, self(alice), nil); ts != 7 {
		t.Errorf("the forward of a forward answered %d, want the 7 of the forward", ts)
	}
	if ts, _ = forward("the forward of a forward to another second", self(alice), saved, self(alice), wrapperspb.Int32(9)); ts != 9 {
		t.Errorf("the forward of a forward with video_timestamp 9 answered %d", ts)
	}

	// Music has no video_timestamp, sent or forwarded.
	ts, song := send("the song", self(alice), mtproto.MakeTLInputMediaUploadedDocument(&mtproto.InputMedia{
		File:     uploadFile(ctx, t, alice, record(t, "ringtone.ogg"), "song.ogg"),
		MimeType: "audio/ogg",
		Attributes: []*mtproto.DocumentAttribute{
			mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{Duration: 3, Duration_INT32: 3, Title: mtproto.MakeFlagsString("Song"), Performer: mtproto.MakeFlagsString("Band")}).To_DocumentAttribute(),
		},
		VideoTimestamp: wrapperspb.Int32(42),
	}).To_InputMedia())
	if ts != -1 {
		t.Errorf("a song was sent with video_timestamp %d", ts)
	}
	if ts, _ = forward("the forward of the song", self(alice), song, self(alice), wrapperspb.Int32(7)); ts != -1 {
		t.Errorf("a song was forwarded with video_timestamp %d", ts)
	}

	// An edit sends the media again (Desktop api/api_editing.cpp:598-612):
	// with the second it keeps it, without it the video starts from its
	// start.
	edit := func(what string, media *mtproto.InputMedia) int32 {
		t.Helper()
		if _, err := alice.c.Invoke(ctx, &mtproto.TLMessagesEditMessage{
			Constructor: alice.c.Constructor(mtproto.Predicate_messages_editMessage),
			Peer:        toBob,
			Id:          sent,
			Message:     wrapperspb.String(what),
			Media:       media,
		}); err != nil {
			t.Fatalf("messages.editMessage, %s: %v", what, err)
		}
		got, m := stamp(alice, toBob, sent)
		if m.GetMessage() != what {
			t.Fatalf("the edit %q did not change the caption %q", what, m.GetMessage())
		}
		return got
	}
	if got = edit("a caption", byId(wrapperspb.Int32(42))); got != 42 {
		t.Errorf("after an edit with video_timestamp 42 the message has %d", got)
	}
	if got = edit("a caption alone", nil); got != 42 {
		t.Errorf("after an edit of the caption alone the message has video_timestamp %d, want 42", got)
	}
	if got = edit("another caption", byId(nil)); got != -1 {
		t.Errorf("after an edit without video_timestamp the message has %d", got)
	}
}
