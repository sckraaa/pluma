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

package core

import (
	"github.com/teamgram/proto/mtproto"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// PlumaMusicGetLyrics answers the words of a track: synced, each line with
// its time, when the sources have them so, plain otherwise; no lines when
// they have none.
// plumaMusic.getLyrics track_id:long = plumaMusic.Lyrics;
func (c *MusicCore) PlumaMusicGetLyrics(in *mtproto.TLPlumaMusicGetLyrics) (*mtproto.PlumaMusic_Lyrics, error) {
	if in.GetTrackId() <= 0 {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	l, found, err := c.svcCtx.Registry.Lyrics(c.ctx, in.GetTrackId())
	if err != nil {
		return nil, c.fail("plumaMusic.getLyrics", err)
	}
	if !found {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	out := &mtproto.PlumaMusic_Lyrics{Synced: l.Synced, Lines: make([]*mtproto.PlumaMusicLyricsLine, 0, len(l.Lines))}
	for _, line := range l.Lines {
		m := &mtproto.PlumaMusicLyricsLine{Text: line.Text}
		if l.Synced {
			m.TimeMs = wrapperspb.Int32(line.TimeMS)
		}
		out.Lines = append(out.Lines, mtproto.MakeTLPlumaMusicLyricsLine(m).To_PlumaMusicLyricsLine())
	}
	return mtproto.MakeTLPlumaMusicLyrics(out).To_PlumaMusic_Lyrics(), nil
}
