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

import (
	"strings"
	"testing"
)

func TestMusic(t *testing.T) {
	for value, want := range map[string]bool{"": false, "off": false, "on": true, "7,8": true, "8": false} {
		if got, err := (Config{MusicEnabled: value}).Music(); err != nil || got.On(7) != want {
			t.Errorf("%q: %v, %v, want %v", value, got.On(7), err, want)
		}
	}
	if s, err := (Config{MusicEnabled: "yes"}).Music(); err == nil || !strings.Contains(err.Error(), "MUSIC_ENABLED") || s.On(7) {
		t.Errorf("another value: %v", err)
	}
}
