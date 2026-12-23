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

package musiclibrary

import (
	"slices"
	"testing"
)

func TestArrange(t *testing.T) {
	// A negative id is a track the transfer added.
	for name, tt := range map[string]struct{ now, list, want []int64 }{
		"the first time":                            {[]int64{1, 2, 3}, []int64{-1, -2, -3}, []int64{1, 2, 3}},
		"one found later than the next":             {[]int64{1, 3, 2}, []int64{-1, -2, -3}, []int64{1, 2, 3}},
		"after the person's own":                    {[]int64{8, 9, 1, 3, 2}, []int64{-1, -2, -3}, []int64{8, 9, 1, 2, 3}},
		"one of them was there: the rest together":  {[]int64{2, 9, 1, 3, 4}, []int64{-1, 2, -3, -4}, []int64{2, 9, 1, 3, 4}},
		"again: the missing between its neighbours": {[]int64{1, 3, 4, 6, 2, 5}, []int64{1, -2, 3, 4, -5, 6}, []int64{1, 2, 3, 4, 5, 6}},
		"again: the missing at the beginning":       {[]int64{9, 3, 4, 1, 2}, []int64{-1, -2, 3, 4}, []int64{9, 1, 2, 3, 4}},
		"again: new ones after all":                 {[]int64{1, 2, 3, 9, 4, 5}, []int64{1, 2, 3, -4, -5}, []int64{1, 2, 3, 9, 4, 5}},
		"again: a track of the person's own stays":  {[]int64{1, 9, 3, 4, 2}, []int64{1, -2, 3, 4}, []int64{1, 2, 9, 3, 4}},
		"again: one that was liked long before":     {[]int64{4, 1, 3, 5, 6, 2}, []int64{1, -2, 3, 4, 5, 6}, []int64{4, 1, 2, 3, 5, 6}},
		"again: one the person took out":            {[]int64{1, 4, 5, 2}, []int64{1, -2, 3, 4, 5}, []int64{1, 2, 4, 5}},
		"twice in the list":                         {[]int64{1, 3, 2}, []int64{1, -2, 3, 2}, []int64{1, 2, 3}},
		"added and taken out meanwhile":             {[]int64{1, 3}, []int64{1, -2, 3}, []int64{1, 3}},
		"again: more than half was missing":         {[]int64{3, 5, 1, 2, 4, 6}, []int64{-1, -2, 3, -4, 5, -6}, []int64{1, 2, 3, 4, 5, 6}},
		"nothing":                                   {nil, []int64{-1}, nil},
	} {
		var list []movedTrack
		for _, id := range tt.list {
			list = append(list, movedTrack{id: max(id, -id), added: id < 0})
		}
		if got := arrange(tt.now, list); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}
