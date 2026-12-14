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

// Package apiapp is the list of the applications (api_id, api_hash) that may
// log in to the server (task 124, docs/ops/clients.md): the apps of Pluma and
// the server's own service clients. A login request of any other pair is
// API_ID_INVALID (400), the answer core.telegram.org gives for it on
// auth.sendCode and auth.exportLoginToken.
//
// The hashes are not secrets: every client carries its own. The list keeps
// out ready-made libraries and scripts with their own pairs, not a
// determined adversary who copies a pair from an app.
package apiapp

import (
	"errors"
	"fmt"
	"strings"

	"github.com/teamgram/proto/mtproto"
)

// App is one application allowed to log in.
type App struct {
	// Name says whose pair it is, for the operator: "android", "ios".
	Name string
	Id   int32
	// Hash is the api_hash, 32 lowercase hexadecimal digits as
	// my.telegram.org issues them.
	Hash string
}

// Config is the ApiApps section of the bff config.
type Config struct {
	// Apps are the pairs that may log in.
	Apps []App `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// AnyApp lets every pair log in, as the server did before task 124. It
	// has to be set explicitly: an empty list without it stops bff.
	AnyApp bool `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
}

// List answers whether a pair may log in. The zero List refuses every pair.
type List struct {
	any  bool
	apps map[int32]string
}

// New checks c and returns its list. Pairs that are not well formed, an id
// twice, or no pair at all without AnyApp are errors: the operator meant a
// list and must not get a server that silently lets everyone in or no one.
func New(c Config) (*List, error) {
	l := &List{any: c.AnyApp, apps: make(map[int32]string, len(c.Apps))}
	if !c.AnyApp && len(c.Apps) == 0 {
		return nil, errors.New("apiapp: ApiApps.Apps is empty: list the apps that may log in, or set ApiApps.AnyApp to let every app in (docs/ops/clients.md)")
	}
	for _, a := range c.Apps {
		if a.Id <= 0 {
			return nil, fmt.Errorf("apiapp: app %q: api_id must be positive", a.Name)
		}
		if !wellFormedHash(a.Hash) {
			return nil, fmt.Errorf("apiapp: app %q (api_id %d): api_hash must be 32 lowercase hexadecimal digits", a.Name, a.Id)
		}
		if _, dup := l.apps[a.Id]; dup {
			return nil, fmt.Errorf("apiapp: api_id %d is listed twice", a.Id)
		}
		l.apps[a.Id] = a.Hash
	}
	return l, nil
}

// MustNew is New that panics on an error, for the start of a service.
func MustNew(c Config) *List {
	l, err := New(c)
	if err != nil {
		panic(err)
	}
	return l
}

// Check returns API_ID_INVALID unless apiId is listed with apiHash (or the
// list lets every app in).
func (l *List) Check(apiId int32, apiHash string) error {
	if l == nil {
		return mtproto.ErrApiIdInvalid
	}
	if l.any {
		return nil
	}
	if hash, ok := l.apps[apiId]; ok && hash == apiHash {
		return nil
	}
	return mtproto.ErrApiIdInvalid
}

func wellFormedHash(h string) bool {
	return len(h) == 32 && strings.Trim(h, "0123456789abcdef") == ""
}
