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

package config

import "testing"

func TestMusicOn(t *testing.T) {
	for value, want := range map[string]bool{"": false, "off": false, "on": true} {
		if got, err := (Config{MusicEnabled: value}).MusicOn(); err != nil || got != want {
			t.Errorf("%q: %v, %v, want %v", value, got, err, want)
		}
	}
	for _, value := range []string{"true", "1", "ON", " on"} {
		if on, err := (Config{MusicEnabled: value}).MusicOn(); err == nil || on {
			t.Errorf("%q: %v, no error", value, on)
		}
	}
}
