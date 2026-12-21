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
	_ "embed"
	"strings"
)

// The lines a notification shows for a track, an album or a playlist of the
// Music section (task 139, ADR 0077 §7). The push service writes them: iOS
// shows the text of the payload as it is, and Android has no loc_key for
// them. They are in every language of own.json (the test holds them to it).
//
// musicpush.json has mail.json's shape: {key: {lang_code: value}}.
//
//go:embed musicpush.json
var musicPushJSON []byte

var musicPushTexts = mustLoadTexts("musicpush.json", musicPushJSON)

// The keys of musicpush.json, each a text with {name}.
const (
	musicPushTrackKey    = "PlumaMusicPushTrack"
	musicPushAlbumKey    = "PlumaMusicPushAlbum"
	musicPushPlaylistKey = "PlumaMusicPushPlaylist"
)

// MusicPushTrack is the line of the track of the name ("performer —
// title"), in lang with MailText's fallbacks.
func MusicPushTrack(name, lang string) string { return musicPush(musicPushTrackKey, name, lang) }

// MusicPushAlbum is the line of the album of the name.
func MusicPushAlbum(name, lang string) string { return musicPush(musicPushAlbumKey, name, lang) }

// MusicPushPlaylist is the line of the playlist of the name.
func MusicPushPlaylist(name, lang string) string {
	return musicPush(musicPushPlaylistKey, name, lang)
}

func musicPush(key, name, lang string) string {
	return strings.ReplaceAll(pick(musicPushTexts[key], lang), "{name}", name)
}
