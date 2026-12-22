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
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
	"github.com/teamgram/teamgram-server/pkg/listening"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	"google.golang.org/protobuf/proto"
)

// PlumaMusicReportPlayback
// plumaMusic.reportPlayback id:long position:int state:PlumaMusicPlaybackState = Bool;
//
// The player says that a track began, went on (every 60 s), was paused or
// stopped; position is in seconds. What the others see of it, and when, is
// pkg/listening's; they are told by the worker beside the methods
// (listening_worker.go). A user may say "playing" as often as
// limits.Playback lets and gets FLOOD_WAIT_X past that; a pause or a stop is
// always taken: a lost one would leave the track shown. They count for the
// device that plays alone.
//
// Every report also tells how long the track has been heard, which goes to
// the listening history: musiclibrary decides whether it is a listen.
func (c *MusicCore) PlumaMusicReportPlayback(in *mtproto.TLPlumaMusicReportPlayback) (*mtproto.Bool, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	if in.GetId() <= 0 {
		return nil, mtproto.ErrMusicTrackInvalid
	}
	r := listening.Report{UserId: c.MD.UserId, Device: c.MD.PermAuthKeyId}
	switch in.GetState().GetPredicateName() {
	case mtproto.Predicate_plumaMusicPlaybackPlaying:
		if err := c.svcCtx.Limits.Take(c.ctx, limits.Playback, c.MD.UserId); err != nil {
			return nil, err
		}
		r.What = listening.Playing
		tracks, err := c.svcCtx.Music.PlumaMusicGetTracks(c.ctx, &mtproto.TLPlumaMusicGetTracks{Id: []int64{in.GetId()}})
		if err != nil {
			return nil, c.fail("plumaMusic.reportPlayback", err)
		}
		if len(tracks.GetDatas()) == 0 {
			return nil, mtproto.ErrMusicTrackInvalid
		}
		track := tracks.GetDatas()[0]
		if r.Track, err = proto.Marshal(track); err != nil {
			c.Logger.Errorf("plumaMusic.reportPlayback - error: %v", err)
			return nil, mtproto.ErrInternalServerError
		}
		r.TrackId, r.Duration, r.Position = in.GetId(), track.GetDuration(), max(in.GetPosition(), 0)
	case mtproto.Predicate_plumaMusicPlaybackPaused:
		r.What = listening.Paused
	case mtproto.Predicate_plumaMusicPlaybackStopped:
		r.What = listening.Stopped
	default:
		return nil, mtproto.ErrInputRequestInvalid
	}

	plays, err := c.svcCtx.Listening.Report(c.ctx, r, time.Now())
	if err != nil {
		c.Logger.Errorf("plumaMusic.reportPlayback - error: %v", err)
		return nil, mtproto.ErrInternalServerError
	}
	for _, p := range plays {
		// The others are told already, so a history that is not written does
		// not fail the report; the next report of the play writes it.
		if _, err = c.svcCtx.Plays.RecordPlay(c.ctx, musiclibrary.Play{
			UserID: c.MD.UserId, TrackID: p.TrackId, StartedAt: p.StartedAt, Played: p.Heard,
		}); err != nil {
			c.Logger.Errorf("plumaMusic.reportPlayback - a play of user %d is not recorded: %v", c.MD.UserId, err)
		}
	}
	return mtproto.BoolTrue, nil
}
