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
	"slices"
	"testing"
)

func TestPlaceSavedMusic(t *testing.T) {
	for _, c := range []struct {
		name      string
		list      []int64
		id, after int64
		want      []int64
		ok        bool
	}{
		{"the first track", nil, 1, 0, []int64{1}, true},
		{"a new track goes to the top", []int64{2, 1}, 3, 0, []int64{3, 2, 1}, true},
		{"a saved track moves to the top", []int64{3, 2, 1}, 1, 0, []int64{1, 3, 2}, true},
		{"the top track stays", []int64{3, 2, 1}, 3, 0, []int64{3, 2, 1}, true},
		{"down, after a track", []int64{3, 2, 1}, 3, 2, []int64{2, 3, 1}, true},
		{"to the end", []int64{3, 2, 1}, 3, 1, []int64{2, 1, 3}, true},
		{"up, after a track", []int64{3, 2, 1}, 1, 3, []int64{3, 1, 2}, true},
		{"where it is", []int64{3, 2, 1}, 2, 3, []int64{3, 2, 1}, true},
		{"a new track after a track", []int64{3, 2, 1}, 4, 3, []int64{3, 4, 2, 1}, true},
		{"after a track that is not saved", []int64{3, 2, 1}, 2, 9, nil, false},
		{"a new track after one that is not saved", nil, 4, 9, nil, false},
		{"after itself", []int64{3, 2, 1}, 2, 2, nil, false},
	} {
		list := slices.Clone(c.list)
		got, ok := placeSavedMusic(list, c.id, c.after)
		if ok != c.ok || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v %v, want %v %v", c.name, got, ok, c.want, c.ok)
		}
		if !slices.Equal(list, c.list) {
			t.Errorf("%s: the list was changed: %v", c.name, list)
		}
	}
}
