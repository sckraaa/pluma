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

package core

import (
	"context"
	"errors"
	"testing"

	"github.com/teamgram/proto/mtproto"
	media_client "github.com/teamgram/teamgram-server/app/service/media/client"
	"github.com/teamgram/teamgram-server/app/service/media/media"
)

// uploadMediaFiles has the document 1 and fails to read the document 3.
type uploadMediaFiles struct {
	media_client.MediaClient
}

func (uploadMediaFiles) MediaGetDocument(_ context.Context, in *media.TLMediaGetDocument) (*mtproto.Document, error) {
	switch in.GetId() {
	case 1:
		return mtproto.MakeTLDocument(&mtproto.Document{Id: 1}).To_Document(), nil
	case 3:
		return nil, errors.New("media is down")
	}
	return mtproto.MakeTLDocumentEmpty(&mtproto.Document{Id: in.GetId()}).To_Document(), nil
}

// messages.uploadMedia of a document there is not is refused, not answered
// with documentEmpty.
func TestUploadMediaOfUnknownDocument(t *testing.T) {
	c := cdnCore(nil, nil)
	c.svcCtx.Dao.MediaClient = uploadMediaFiles{}
	for id, want := range map[int64]error{1: nil, 2: mtproto.ErrMediaInvalid, 3: mtproto.ErrInternalServerError} {
		r, err := c.MessagesUploadMedia(&mtproto.TLMessagesUploadMedia{
			Peer: mtproto.MakeTLInputPeerSelf(nil).To_InputPeer(),
			Media: mtproto.MakeTLInputMediaDocument(&mtproto.InputMedia{
				Id_INPUTDOCUMENT: mtproto.MakeTLInputDocument(&mtproto.InputDocument{Id: id}).To_InputDocument(),
			}).To_InputMedia(),
		})
		if !errors.Is(err, want) || (want == nil) != (r.GetDocument().GetId() == id) {
			t.Errorf("document %d: %v, %v, want %v", id, r, err, want)
		}
	}
}
