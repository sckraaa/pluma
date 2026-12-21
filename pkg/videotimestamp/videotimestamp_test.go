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

package videotimestamp

import (
	"testing"

	"github.com/teamgram/proto/mtproto"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

func document(mime string, attributes ...*mtproto.DocumentAttribute) *mtproto.Document {
	return mtproto.MakeTLDocument(&mtproto.Document{Id: 1, MimeType: mime, Attributes: attributes}).To_Document()
}

var (
	video = document("video/mp4",
		mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{W: 640, H: 360, Duration: 60}).To_DocumentAttribute())
	round = document("video/mp4",
		mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{RoundMessage: true, W: 240, H: 240, Duration: 60}).To_DocumentAttribute())
	gif = document("video/mp4",
		mtproto.MakeTLDocumentAttributeVideo(&mtproto.DocumentAttribute{W: 320, H: 240}).To_DocumentAttribute(),
		mtproto.MakeTLDocumentAttributeAnimated(nil).To_DocumentAttribute())
	audio = document("audio/mpeg",
		mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{Duration: 60}).To_DocumentAttribute())
	file = document("application/pdf",
		mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{FileName: "a.pdf"}).To_DocumentAttribute())
)

func ts(v int32) *wrapperspb.Int32Value { return &wrapperspb.Int32Value{Value: v} }

func TestOf(t *testing.T) {
	for _, c := range []struct {
		name string
		ts   *wrapperspb.Int32Value
		doc  *mtproto.Document
		want *wrapperspb.Int32Value
	}{
		{"a video", ts(42), video, ts(42)},
		{"a video from its start", ts(0), video, ts(0)},
		{"past the end of the video", ts(600), video, ts(600)},
		{"a video without it", nil, video, nil},
		{"a negative one", ts(-1), video, nil},
		{"a round video", ts(42), round, nil},
		{"a GIF", ts(42), gif, nil},
		{"music", ts(42), audio, nil},
		{"a file", ts(42), file, nil},
		{"no document", ts(42), nil, nil},
		{"an empty document", ts(42), mtproto.MakeTLDocumentEmpty(nil).To_Document(), nil},
	} {
		got := Of(c.ts, c.doc)
		if (got == nil) != (c.want == nil) || got.GetValue() != c.want.GetValue() {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if got != nil && got == c.ts {
			t.Errorf("%s: the value of the request is shared", c.name)
		}
	}
}

func TestForward(t *testing.T) {
	media := func(doc *mtproto.Document, stamp *wrapperspb.Int32Value) *mtproto.MessageMedia {
		return mtproto.MakeTLMessageMediaDocument(&mtproto.MessageMedia{Document: doc, VideoTimestamp: stamp}).To_MessageMedia()
	}
	photo := mtproto.MakeTLMessageMediaPhoto(&mtproto.MessageMedia{
		Photo_FLAGPHOTO: mtproto.MakeTLPhoto(&mtproto.Photo{Id: 1}).To_Photo(),
	}).To_MessageMedia()
	for _, c := range []struct {
		name  string
		media *mtproto.MessageMedia
		ts    *wrapperspb.Int32Value
		want  *wrapperspb.Int32Value
	}{
		{"a video", media(video, nil), ts(7), ts(7)},
		{"a video that has one", media(video, ts(42)), ts(7), ts(7)},
		{"a video that has one, to its start", media(video, ts(42)), ts(0), ts(0)},
		{"a video that has one, without one", media(video, ts(42)), nil, ts(42)},
		{"a video that has one, with a negative one", media(video, ts(42)), ts(-1), ts(42)},
		{"a video without one", media(video, nil), nil, nil},
		{"music", media(audio, nil), ts(7), nil},
		{"a file", media(file, nil), ts(7), nil},
		{"a photo", photo, ts(7), nil},
		{"no media", nil, ts(7), nil},
		{"an empty media", mtproto.MakeTLMessageMediaEmpty(nil).To_MessageMedia(), ts(7), nil},
	} {
		Forward(c.media, c.ts)
		got := c.media.GetVideoTimestamp()
		if (got == nil) != (c.want == nil) || got.GetValue() != c.want.GetValue() {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The value is part of messageMediaDocument on every layer the server
// speaks that has it, and survives the encoding.
func TestOnTheWire(t *testing.T) {
	for _, layer := range []int32{232, 237} {
		media := mtproto.MakeTLMessageMediaDocument(&mtproto.MessageMedia{Document: video, VideoTimestamp: ts(42)}).To_MessageMedia()
		x := mtproto.NewEncodeBuf(512)
		if err := media.Encode(x, layer); err != nil {
			t.Fatalf("layer %d: %v", layer, err)
		}
		got := &mtproto.MessageMedia{}
		d := mtproto.NewDecodeBuf(x.GetBuf())
		if err := got.Decode(d); err != nil {
			t.Fatalf("layer %d: %v", layer, err)
		}
		if got.GetVideoTimestamp().GetValue() != 42 || got.GetDocument().GetId() != video.GetId() {
			t.Fatalf("layer %d: video_timestamp %v, document %d", layer, got.GetVideoTimestamp(), got.GetDocument().GetId())
		}
	}
}
