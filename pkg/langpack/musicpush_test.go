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

package langpack

import (
	"strings"
	"testing"
)

// Each line of the Music section has its text in each of the 42 languages of
// the packs, with the name in it once.
func TestMusicPushTextsHaveEveryLanguage(t *testing.T) {
	langs := allLanguages()
	keys := []string{musicPushTrackKey, musicPushAlbumKey, musicPushPlaylistKey}
	if len(musicPushTexts) != len(keys) {
		t.Errorf("musicpush.json has %d keys, want %d", len(musicPushTexts), len(keys))
	}
	for _, key := range keys {
		texts := musicPushTexts[key]
		if len(texts) != len(langs) {
			t.Errorf("%s has %d languages, want %d", key, len(texts), len(langs))
		}
		for _, lang := range langs {
			if v := texts[lang]; strings.Count(v, "{name}") != 1 || strings.TrimSpace(strings.ReplaceAll(v, "{name}", "")) == "" {
				t.Errorf("%s %s: %q", key, lang, v)
			}
		}
	}
}

func TestMusicPush(t *testing.T) {
	for want, got := range map[string]string{
		"🎵 Band — 100% {fun}": MusicPushTrack("Band — 100% {fun}", "ru"),
		"💿 Альбом: Band — LP": MusicPushAlbum("Band — LP", "ru-RU"),
		"💿 Album: Band — LP":  MusicPushAlbum("Band — LP", ""),
		"🎶 Playlist: Road":    MusicPushPlaylist("Road", "xx"),
		"🎶 Spellista: Road":   MusicPushPlaylist("Road", "sv"),
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
