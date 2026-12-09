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
	"fmt"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// What the clients of layers 234 to 237 ask for (task 121): the News feed is
// refused while it is off, and the models they run themselves are documents
// any account downloads.
func TestLayer236(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	alice, bob, peer := twoUsers(ctx, t)

	t.Run("news", func(t *testing.T) {
		for _, r := range []mtproto.TLObject{
			&mtproto.TLFeedGetForYou{Constructor: alice.c.Constructor(mtproto.Predicate_feed_getForYou), Limit: 10},
			&mtproto.TLMessagesReportFeedEvents{Constructor: alice.c.Constructor(mtproto.Predicate_messages_reportFeedEvents)},
			// Layer 237: the settings of the tab, which tdesktop asks first.
			&mtproto.TLFeedGetSettings{Constructor: alice.c.Constructor(mtproto.Predicate_feed_getSettings)},
		} {
			if _, err := alice.c.Invoke(ctx, r); !mtclient.IsRPCError(err, "ACCESS_DENIED") {
				t.Errorf("%T: %v, want ACCESS_DENIED", r, err)
			}
		}
	})

	t.Run("models", func(t *testing.T) {
		data := []byte("the weights of a model")
		sendMedia(ctx, t, alice, peer, mtproto.MakeTLInputMediaUploadedDocument(&mtproto.InputMedia{
			File: uploadFile(ctx, t, alice, data, "model.bin.gz"), MimeType: "application/gzip",
			Attributes: []*mtproto.DocumentAttribute{mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{FileName: "model.bin.gz"}).To_DocumentAttribute()},
		}).To_InputMedia())
		sent, _ := historyMessage(ctx, t, alice, peer, "") // the only message, without a text
		document := sent.GetMedia().GetDocument()
		line := fmt.Sprintf("e2e%d", randomID()&0xffffff)
		stackSQL(t, fmt.Sprintf("INSERT INTO client_models (kind, line, min_version, position, file_name, languages, sha256, document_id) VALUES ('speech', '%s', 7, 1, 'model.bin.gz', JSON_ARRAY('ru'), '', %d)", line, document.GetId()))
		defer stackSQL(t, "DELETE FROM client_models WHERE line = '"+line+"'")
		get := func(version int32) *mtproto.TranscriptionModel {
			raw, err := bob.c.InvokeRaw(ctx, &mtproto.TLMessagesGetTranscriptionModels{
				Constructor: bob.c.Constructor(mtproto.Predicate_messages_getTranscriptionModels), Version: version,
			})
			if err != nil {
				t.Fatalf("messages.getTranscriptionModels: %v", err)
			}
			var list mtproto.Vector_TranscriptionModel
			if err = list.Decode(mtproto.NewDecodeBuf(raw)); err != nil {
				t.Fatalf("messages.getTranscriptionModels: %v", err)
			}
			for _, m := range list.GetDatas() {
				if m.GetDocument().GetId() == document.GetId() {
					return m
				}
			}
			return nil
		}
		if m := get(6); m != nil {
			t.Errorf("a library of version 6 is given %v", m)
		}
		m := get(7)
		if m.GetVersion() != 7 || len(m.GetLanguages()) != 1 || m.GetDocument().GetSize2_INT64() != int64(len(data)) {
			t.Fatalf("the model: %v", m)
		}
	})
}
