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

package dao

import (
	"context"
	"fmt"

	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"
	"github.com/teamgram/teamgram-server/pkg/layercompat"
)

// authStates reads what authsession keeps of a key, its client among it.
type authStates interface {
	AuthsessionGetAuthStateData(ctx context.Context, in *authsession.TLAuthsessionGetAuthStateData) (*authsession.AuthKeyStateData, error)
}

// Clients reads the clients of the keys (svc.Clients, task 139): the params
// of the last initConnection of the key, which the session stores
// (sess.MainAuthWrapper). They are read each time and not kept: a client
// that was just updated asks for its music at once, and a stale answer
// would leave its tracks out of a list it then keeps.
type Clients struct {
	auth authStates
}

func NewClients(auth authStates) *Clients {
	return &Clients{auth: auth}
}

func (c *Clients) Caps(ctx context.Context, permAuthKeyId int64) (layercompat.Caps, error) {
	data, err := c.auth.AuthsessionGetAuthStateData(ctx, &authsession.TLAuthsessionGetAuthStateData{AuthKeyId: permAuthKeyId})
	if err != nil {
		return layercompat.NoCaps, fmt.Errorf("authsession.getAuthStateData: %w", err)
	}
	return layercompat.CapsFromParams(data.GetClient().GetParams()), nil
}
