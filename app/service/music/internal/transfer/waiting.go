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

package transfer

import (
	"strings"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
)

// untitled is the name of a list that has none.
const untitled = "Playlist"

// OfService is a list read in another service.
func OfService(l *clips.List) List {
	out := List{Title: l.Title, Favorites: l.Favorites, Listed: l.Total, Source: l.Source}
	most := MaxTracks
	if l.Favorites {
		most = MaxFavorites
	}
	for _, t := range l.Tracks[:min(len(l.Tracks), most)] {
		n := len(out.Tracks)
		if out.Add(t.Title, t.Artist, int(t.Seconds)); len(out.Tracks) > n {
			out.Tracks[n].Video = t.Video
		}
	}
	return out
}

// Waiting are lists as the library keeps them until they are moved.
func Waiting(lists []List) []musiclibrary.NewTransfer {
	out := make([]musiclibrary.NewTransfer, len(lists))
	for i, l := range lists {
		n := musiclibrary.NewTransfer{Title: title(l.Title), Favorites: l.Favorites, Listed: l.Listed, Source: l.Source, Names: make([]musiclibrary.TransferName, len(l.Tracks))}
		for j, t := range l.Tracks {
			n.Names[j] = musiclibrary.TransferName{Title: t.Title, Artist: t.Artist, Seconds: t.Seconds, Video: t.Video}
		}
		out[i] = n
	}
	return out
}

// title is a name a playlist may have.
func title(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return untitled
	}
	if r := []rune(s); len(r) > musiclibrary.MaxTitle {
		return strings.TrimSpace(string(r[:musiclibrary.MaxTitle]))
	}
	return s
}
