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

package musicswitch

import "testing"

func TestParse(t *testing.T) {
	for value, want := range map[string]struct{ first, second, nobody bool }{
		"":           {},
		"off":        {},
		"on":         {true, true, true},
		"7":          {first: true},
		"7,8":        {first: true, second: true},
		" 8 , 9":     {second: true},
		"9000000000": {},
	} {
		s, err := Parse(value)
		if err != nil {
			t.Errorf("%q: %v", value, err)
			continue
		}
		if s.On(7) != want.first || s.On(8) != want.second || s.On(0) != want.nobody {
			t.Errorf("%q: 7 %v, 8 %v, not signed in %v, want %v", value, s.On(7), s.On(8), s.On(0), want)
		}
	}
	for _, value := range []string{"true", "ON", " on", "on,7", "7,", ",", "0", "-7", "7;8", "7 8", "+"} {
		if s, err := Parse(value); err == nil || s.On(7) || s.On(0) {
			t.Errorf("%q: no error", value)
		}
	}
}
