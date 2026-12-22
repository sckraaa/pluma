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

// The credit of the radio's data (task 138) is a string at the end of the
// config, with a hash of its own; the file's config is not changed.
func TestWithMusicRadioCredit(t *testing.T) {
	base := mustParse(t, `{"a": 1}`)
	got := base.WithMusicRadioCredit("Somebody's Graph, CC BY-NC 4.0")
	wantString(t, got, plumaMusicRadioCreditKey, "Somebody's Graph, CC BY-NC 4.0")
	if k := keyList(got); k != "a,"+plumaMusicRadioCreditKey {
		t.Errorf("keys %s", k)
	}
	if got.Hash == base.Hash || got.Hash == 0 || got.Hash == base.WithMusicRadioCredit("another").Hash {
		t.Errorf("hash %d, the file's %d", got.Hash, base.Hash)
	}
	if k := keyList(base); k != "a" {
		t.Errorf("the file's config has keys %s", k)
	}
}

// The switch of the section is a boolean of the config, only when it is on.
func TestWithMusic(t *testing.T) {
	base := mustParse(t, `{"a": 1}`)
	got := base.WithMusic()
	if k := keyList(got); k != "a,"+plumaMusicKey {
		t.Fatalf("keys %s", k)
	}
	for _, kv := range got.Config.GetValue_VECTORJSONOBJECTVALUE() {
		if v := kv.GetValue(); kv.GetKey() == plumaMusicKey && (v.GetPredicateName() != mtproto.Predicate_jsonBool || !mtproto.FromBool(v.GetValue_BOOL())) {
			t.Errorf("pluma_music is %v, want true", v)
		}
	}
	if got.Hash == base.Hash || got.Hash == 0 {
		t.Errorf("hash %d, the file's %d", got.Hash, base.Hash)
	}
	if k := keyList(base); k != "a" {
		t.Errorf("the file's config has keys %s", k)
	}
}
