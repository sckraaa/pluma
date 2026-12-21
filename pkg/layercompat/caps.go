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

package layercompat

import (
	"math"

	"github.com/teamgram/proto/mtproto"
	"github.com/zeromicro/go-zero/core/jsonx"
)

// PlumaMusicParam is the key of initConnection.params by which a patched
// client says it knows the constructors of the Music section (ADR 0077 §6): a
// jsonNumber, the version of their schema, 1 today. It is read as pluma_cdn
// is (pkg/cdn.PlumaCdnVersion); the official clients never send it.
const PlumaMusicParam = "pluma_music"

// maxCapabilityVersion bounds the versions taken: a larger number is not one
// the server could have agreed with a client.
const maxCapabilityVersion = 1 << 16

// Caps are the capabilities a client declared in initConnection.params: for
// each, the version of Pluma's own schema it reads, 0 for none. The zero value
// is a client that declared nothing, which is every official build and every
// session that has not sent initConnection.
type Caps struct {
	Music int32
}

// NoCaps is a session that declared no capability.
var NoCaps Caps

// capabilityName names a capability in the generated table of own constructors.
type capabilityName int

const (
	capMusic capabilityName = iota + 1
)

// capability is what a constructor of Pluma's own asks of a session.
type capability struct {
	name    capabilityName
	version int32
}

// allows says whether a session with the capabilities reads a constructor
// that needs need. A capability this code does not know allows nothing.
func (c Caps) allows(need capability) bool {
	switch need.name {
	case capMusic:
		return c.Music >= need.version
	}
	return false
}

// CapsFromJSON reads the capabilities from initConnection.params as the
// client sent them. A capability counts when its key holds a jsonNumber of at
// least 1, by its whole part; a string, another JSON value, a number out of
// range and params that are no object are no capability. The first key of a
// name counts.
func CapsFromJSON(params *mtproto.JSONValue) Caps {
	var caps Caps
	if jsonPredicate(params) != mtproto.Predicate_jsonObject {
		return caps
	}
	seen := false
	for _, kv := range params.GetValue_VECTORJSONOBJECTVALUE() {
		if kv.GetKey() != PlumaMusicParam || seen {
			continue
		}
		seen = true
		caps.Music = capabilityVersion(kv.GetValue())
	}
	return caps
}

// CapsFromParams reads the capabilities from initConnection params as the
// session stores them for the key: the JSONValue marshalled with jsonx
// (sess.MainAuthWrapper.onUpdateInitConnection). Params that do not parse are
// no capability.
func CapsFromParams(params string) Caps {
	if params == "" || params == "null" {
		return NoCaps
	}
	var v mtproto.JSONValue
	if err := jsonx.UnmarshalFromString(params, &v); err != nil {
		return NoCaps
	}
	return CapsFromJSON(&v)
}

func capabilityVersion(v *mtproto.JSONValue) int32 {
	if jsonPredicate(v) != mtproto.Predicate_jsonNumber {
		return 0
	}
	n := v.GetValue_FLOAT64()
	if math.IsNaN(n) || n < 1 || n > maxCapabilityVersion {
		return 0
	}
	return int32(n)
}

// jsonPredicate is the predicate of a JSON value, by its name or, for one
// that carries only its constructor, by that.
func jsonPredicate(v *mtproto.JSONValue) string {
	if name := v.GetPredicateName(); name != "" {
		return name
	}
	return mtproto.GetClazzNameById(int32(v.GetConstructor()))
}
