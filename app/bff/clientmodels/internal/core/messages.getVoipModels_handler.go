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

// MessagesGetVoipModels
// messages.getVoipModels#208de40b version:int = Vector<VoipModel>;
//
// The weights calls recover lost sound with (Opus DRED). Calls work without.
func (c *ClientModelsCore) MessagesGetVoipModels(in *mtproto.TLMessagesGetVoipModels) (*mtproto.Vector_VoipModel, error) {
	list, err := c.models("messages.getVoipModels", clientmodels.Voip, in.GetVersion())
	if err != nil {
		return nil, err
	}
	out := &mtproto.Vector_VoipModel{Datas: make([]*mtproto.VoipModel, 0, len(list))}
	for _, m := range list {
		out.Datas = append(out.Datas, mtproto.MakeTLVoipModel(&mtproto.VoipModel{
			Document: m.Document,
			Version:  m.MinVersion,
		}).To_VoipModel())
	}
	return out, nil
}
