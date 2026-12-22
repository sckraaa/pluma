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
	"fmt"

	"github.com/teamgram/teamgram-server/pkg/musicswitch"
)

// Music returns whom the Music section is on for (ADR 0077 §11): their app
// config has pluma_music, by which the clients show the section, they send
// messages with its tracks, albums and playlists, and they are told what
// others listen to. A value that is not one of MUSIC_ENABLED stops the start.
func (c Config) Music() (musicswitch.Switch, error) {
	s, err := musicswitch.Parse(c.MusicEnabled)
	if err != nil {
		return musicswitch.Switch{}, fmt.Errorf("MUSIC_ENABLED: %w", err)
	}
	return s, nil
}
