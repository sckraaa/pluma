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

package appconfig

import (
	"testing"

	"github.com/teamgram/proto/mtproto"
)

// The limit of "@all" (task 119) is a number at the end of the config, with
// a hash of its own; the file's config is not changed.
func TestWithMentionAllMaxMembers(t *testing.T) {
	base := mustParse(t, `{"a": 1}`)
	got := base.WithMentionAllMaxMembers(10000)
	if v := field(t, got, plumaMentionAllMaxMembersKey); v.GetPredicateName() != mtproto.Predicate_jsonNumber || v.GetValue_FLOAT64() != 10000 {
		t.Errorf("%s %v", plumaMentionAllMaxMembersKey, v)
	}
	if k := keyList(got); k != "a,"+plumaMentionAllMaxMembersKey {
		t.Errorf("keys %s", k)
	}
	if got.Hash == base.Hash || got.Hash == 0 {
		t.Errorf("hash %d, the file's %d", got.Hash, base.Hash)
	}
	if other := base.WithMentionAllMaxMembers(5000); other.Hash == got.Hash {
		t.Error("another limit has the same hash")
	}
	if k := keyList(base); k != "a" {
		t.Errorf("the file's config has keys %s", k)
	}
}
