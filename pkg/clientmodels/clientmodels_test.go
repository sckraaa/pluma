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

package clientmodels

import "testing"

// Each client takes one file of a line, the newest its library reads.
func TestSelect(t *testing.T) {
	var all []Model
	for i, f := range Manifest {
		if f.Kind == Speech {
			all = append(all, Model{Line: f.Line, MinVersion: f.MinVersion, Position: i, SHA256: f.SHA256})
		}
	}
	for _, c := range []struct {
		version int32
		lines   int
		vad, ru int32 // the versions of the files taken
	}{{0, 0, 0, 0}, {1, 7, 1, 1}, {6, 14, 1, 3}, {7, 14, 7, 3}, {8, 15, 7, 3}, {9, 20, 7, 3}, {100, 20, 7, 3}} {
		got := map[string]int32{}
		for _, m := range Select(all, c.version) {
			if _, ok := got[m.Line]; ok {
				t.Errorf("version %d: two files of %s", c.version, m.Line)
			}
			got[m.Line] = m.MinVersion
		}
		if len(got) != c.lines || got["vad"] != c.vad || got["en-ru-uk"] != c.ru {
			t.Errorf("version %d: %v", c.version, got)
		}
	}
}

// The manifest is whole: no file twice in a line, sizes and sums given.
func TestManifest(t *testing.T) {
	seen := map[string]bool{}
	sums := map[string]bool{}
	for _, f := range Manifest {
		key := string(f.Kind) + f.Line + string(rune(f.MinVersion))
		if seen[key] || sums[f.SHA256] || len(f.SHA256) != 64 || f.Size <= 0 || f.Name == "" {
			t.Errorf("%+v", f)
		}
		seen[key], sums[f.SHA256] = true, true
	}
}
