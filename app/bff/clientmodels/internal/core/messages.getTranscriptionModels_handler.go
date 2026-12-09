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
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/clientmodels"
)

// MessagesGetTranscriptionModels
// messages.getTranscriptionModels#81f6321 version:int = Vector<TranscriptionModel>;
//
// The files of speech recognition the client's library of that version reads,
// one for each line. An empty list turns the recognition on the device off.
func (c *ClientModelsCore) MessagesGetTranscriptionModels(in *mtproto.TLMessagesGetTranscriptionModels) (*mtproto.Vector_TranscriptionModel, error) {
	list, err := c.models("messages.getTranscriptionModels", clientmodels.Speech, in.GetVersion())
	if err != nil {
		return nil, err
	}
	out := &mtproto.Vector_TranscriptionModel{Datas: make([]*mtproto.TranscriptionModel, 0, len(list))}
	for _, m := range list {
		out.Datas = append(out.Datas, mtproto.MakeTLTranscriptionModel(&mtproto.TranscriptionModel{
			Document:  m.Document,
			Languages: m.Languages,
			Version:   m.MinVersion,
		}).To_TranscriptionModel())
	}
	return out, nil
}
