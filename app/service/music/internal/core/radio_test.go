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
	"testing"

	"github.com/teamgram/teamgram-server/app/service/music/internal/home"
)

func TestRadioSeed(t *testing.T) {
	for n, want := range map[int64]struct {
		kind home.SeedKind
		id   int64
		ok   bool
	}{
		7:                  {home.SeedTrack, 7, true},
		-7:                 {home.SeedArtist, 7, true},
		-999_999_999_999:   {home.SeedArtist, 999_999_999_999, true},
		-1_000_000_000_000: {},
		-1_000_000_000_007: {home.SeedPlaylist, 7, true},
		-1 << 63:           {home.SeedPlaylist, 1<<63 - 1_000_000_000_000, true},
		0:                  {},
	} {
		if kind, id, ok := radioSeed(n); kind != want.kind || id != want.id || ok != want.ok {
			t.Errorf("%d: %d %d %v", n, kind, id, ok)
		}
	}
}
