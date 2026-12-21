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

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

func TestHistoryOffset(t *testing.T) {
	o := musiclibrary.HistoryOffset{StartedAt: 1_800_000_000_000, TrackID: 42}
	if got, err := historyOffset(formatHistoryOffset(o)); err != nil || got != o {
		t.Errorf("%+v %v", got, err)
	}
	if s := formatHistoryOffset(musiclibrary.HistoryOffset{}); s != "" {
		t.Errorf("the end: %q", s)
	}
	for _, s := range []string{"x", "1", "1_", "_1", "0_1", "1_-1", "1_2_3"} {
		if _, err := historyOffset(s); !mtproto.StatusErrEqual(err, mtproto.ErrOffsetInvalid) {
			t.Errorf("%q: %v", s, err)
		}
		if s != "1" {
			if _, err := libraryOffset(s); !mtproto.StatusErrEqual(err, mtproto.ErrOffsetInvalid) {
				t.Errorf("the library, %q: %v", s, err)
			}
		}
	}
}

// One id in another list is another library.
func TestLibraryIdsHash(t *testing.T) {
	seen := map[int64]bool{}
	for _, l := range [][3][]int64{
		{{1}, nil, nil}, {nil, {1}, nil}, {nil, nil, {1}}, {{1, 2}, nil, nil}, {{2, 1}, nil, nil}, {{1}, {2}, nil},
	} {
		h := libraryIdsHash(l[0], l[1], l[2])
		if h == 0 || seen[h] {
			t.Errorf("%v: %d", l, h)
		}
		seen[h] = true
	}
	if h := libraryIdsHash(nil, nil, nil); h != 0 {
		t.Errorf("an empty library: %d", h)
	}
}
