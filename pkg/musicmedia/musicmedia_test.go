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

package musicmedia

import (
	"testing"

	"github.com/teamgram/proto/mtproto"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

func song() *mtproto.PlumaMusicTrack {
	return mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{
		Id: 11, Title: "Song", Performer: "Band", Duration: 215, Unavailable: true,
	}).To_PlumaMusicTrack()
}

func TestTrackStart(t *testing.T) {
	for name, c := range map[string]struct {
		in       *wrapperspb.Int32Value
		duration int32
		want     int32 // -1: none
	}{
		"none":                 {nil, 215, -1},
		"negative":             {wrapperspb.Int32(-1), 215, -1},
		"the beginning":        {wrapperspb.Int32(0), 215, 0},
		"inside":               {wrapperspb.Int32(72), 215, 72},
		"the end":              {wrapperspb.Int32(215), 215, -1},
		"past the end":         {wrapperspb.Int32(400), 215, -1},
		"no duration is known": {wrapperspb.Int32(400), 0, 400},
	} {
		track := song()
		track.Duration = c.duration
		m := Track(track, c.in)
		got := int32(-1)
		if m.GetStartTs() != nil {
			got = m.GetStartTs().GetValue()
		}
		if got != c.want {
			t.Errorf("%s: start_ts %d, want %d", name, got, c.want)
		}
	}
}

// The snapshot is the message's own: it keeps neither what depends on the
// reader or on the moment, nor the object it was made from.
func TestSnapshots(t *testing.T) {
	track := song()
	m := Track(track, nil)
	if !Is(m) || m.GetTrack().GetUnavailable() || !track.GetUnavailable() {
		t.Errorf("track: %v, its source %v", m, track)
	}
	playlist := mtproto.MakeTLPlumaMusicPlaylist(&mtproto.PlumaMusicPlaylist{
		Creator: true, Id: 5, AccessHash: 55, OwnerId: 7, Title: "Road",
	}).To_PlumaMusicPlaylist()
	m = Playlist(playlist)
	if p := m.GetPlaylist(); !Is(m) || p.GetCreator() || p.GetAccessHash() != 55 || p.GetOwnerId() != 7 || !playlist.GetCreator() {
		t.Errorf("playlist: %v, its source %v", m, playlist)
	}
	if m = Album(mtproto.MakeTLPlumaMusicAlbum(&mtproto.PlumaMusicAlbum{Id: 3}).To_PlumaMusicAlbum()); !Is(m) || m.GetAlbum().GetId() != 3 {
		t.Errorf("album: %v", m)
	}
	if Is(nil) || Is(mtproto.MakeTLMessageMediaDocument(nil).To_MessageMedia()) {
		t.Error("a document is taken for the media of the section")
	}
}

func TestForward(t *testing.T) {
	source := func() *mtproto.MessageMedia { return Track(song(), wrapperspb.Int32(30)) }
	for name, c := range map[string]struct {
		ts   *wrapperspb.Int32Value
		want int32
	}{
		"without a second": {nil, 30},
		"with its own":     {wrapperspb.Int32(72), 72},
		"from the start":   {wrapperspb.Int32(0), 0},
		"past the end":     {wrapperspb.Int32(900), 30},
	} {
		m := source()
		Forward(m, c.ts)
		if m.GetStartTs().GetValue() != c.want || (m.GetStartTs() == nil) != (c.want == 0) {
			t.Errorf("%s: start_ts %v, want %d", name, m.GetStartTs(), c.want)
		}
	}
	album := Album(mtproto.MakeTLPlumaMusicAlbum(&mtproto.PlumaMusicAlbum{Id: 3}).To_PlumaMusicAlbum())
	Forward(album, wrapperspb.Int32(5))
	Forward(nil, wrapperspb.Int32(5))
	if album.GetStartTs() != nil {
		t.Errorf("an album got the second %v", album.GetStartTs())
	}
}

func TestName(t *testing.T) {
	for want, m := range map[string]*mtproto.MessageMedia{
		"Band — Song": Track(song(), nil),
		"Song":        Track(&mtproto.PlumaMusicTrack{Title: "Song"}, nil),
		"Band — LP":   Album(&mtproto.PlumaMusicAlbum{Title: "LP", Performer: "Band"}),
		"Road":        Playlist(&mtproto.PlumaMusicPlaylist{Title: "Road"}),
		"":            mtproto.MakeTLMessageMediaPhoto(nil).To_MessageMedia(),
	} {
		if got := Name(m); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
