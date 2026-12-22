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

import "fmt"

// MusicOn reports whether the Music section is on (ADR 0077 §11): the app
// config then has pluma_music, by which the clients show the section, and
// messages with its tracks, albums and playlists are sent. Another value
// than "on", "off" and none is an error, which stops the start: a section
// left off by a misspelling would not show why.
func (c Config) MusicOn() (bool, error) {
	switch c.MusicEnabled {
	case "on":
		return true, nil
	case "off", "":
		return false, nil
	}
	return false, fmt.Errorf("MUSIC_ENABLED is %q, want on or off", c.MusicEnabled)
}
