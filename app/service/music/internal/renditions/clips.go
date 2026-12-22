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

package renditions

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/disintegration/imaging"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/protobuf/proto"
)

const (
	// clipRecheck is when a track is looked for a video again, whether it
	// had one or not.
	clipRecheck = 30 * 24 * time.Hour
	// clipTries is how many videos of a track are tried in one fetch.
	clipTries = 2

	// lookupEvery is how often a played track is looked for a video, and
	// lookupRest how long after the source did not answer.
	lookupEvery = 10 * time.Second
	lookupRest  = 10 * time.Minute
	// wantedQueue bounds the tracks that began to play and wait for their
	// turn to be looked for; one past it comes by lookupEvery.
	wantedQueue = 64

	// previewTimeout bounds the picture of a video: without it the video
	// is handed out all the same.
	previewTimeout = 30 * time.Second
	// previewSide is the largest side of the picture kept.
	previewSide = 800
)

// The states of music_clips.
const (
	clipNone  = 0
	clipKnown = 1
)

// ClipsConfig is Clips of music.yaml.
type ClipsConfig struct {
	// URL is the service music-clips; empty or "off": tracks have no
	// videos.
	URL string `json:",optional"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// MaxBytes bounds the files kept, MaxFileBytes one of them.
	MaxBytes     int64 `json:",default=10737418240"` //nolint:staticcheck // as above
	MaxFileBytes int64 `json:",default=536870912"`   //nolint:staticcheck // as above
	// Wait is how long a request waits for a video.
	Wait time.Duration `json:",default=8s"` //nolint:staticcheck // as above
	// Parallel is how many videos are taken at once; each is a recording
	// of Engine.Streams too. Below that number, so that the videos never
	// take every turn at the source from the sound. The service music-clips
	// takes as many (MUSIC_CLIPS_PARALLEL).
	Parallel int `json:",default=2"` //nolint:staticcheck // as above
}

// On reports whether there is a service of the videos.
func (c ClipsConfig) On() bool { return c.URL != "" && c.URL != "off" }

// VideoSource is the service music-clips (*clips.Client).
type VideoSource interface {
	Videos(ctx context.Context, query string) ([]clips.Video, error)
	Clip(ctx context.Context, id string) (*engine.Stream, error)
	Preview(ctx context.Context, id string) ([]byte, error)
}

// PhotoStore stores a picture as a photo of Pluma and returns the protobuf
// of its mtproto.Photo.
type PhotoStore interface {
	UploadPhoto(ctx context.Context, jpeg []byte) ([]byte, error)
}

// Clips is the cache of the music videos of the tracks.
//
// Whether a track has one is learned for the tracks somebody plays, never
// for those of a list: the source is searched once for a track that begins to
// play and has not been looked for within clipRecheck, or when its video is
// asked for. Until then a track has none.
type Clips struct {
	*cache
	engine *engine.Client
	videos VideoSource
	photos PhotoStore
	// taking holds the videos taken now, Parallel at most.
	taking chan struct{}
	wanted chan int64
	// lookupEvery is the constant, shorter in the tests.
	lookupEvery time.Duration
}

// clip is the kind of Clips.
var clip = kind{
	name: KindClip, codec: CodecH264, dir: musicfiles.ClipsDir,
	path: musicfiles.ClipPath, documentOf: musicfiles.ClipOf,
	storage: int32(mtproto.CRC32_storage_fileMp4), metrics: clipMetrics,
}

// NewClips returns the cache of the music videos beside the files of r, in
// the same directory, filled from videos. The turns at the source are those
// of e.
func NewClips(c ClipsConfig, r Config, db *sql.DB, e *engine.Client, videos VideoSource, photos PhotoStore, ids IDs) (*Clips, error) {
	if c.Parallel <= 0 {
		return nil, fmt.Errorf("renditions: %d clips at once", c.Parallel)
	}
	f := &Clips{
		engine: e, videos: videos, photos: photos,
		taking: make(chan struct{}, c.Parallel), wanted: make(chan int64, wantedQueue),
		lookupEvery: lookupEvery,
	}
	var err error
	f.cache, err = newCache(Config{
		Dir: r.Dir, MaxBytes: c.MaxBytes, MinFreeBytes: r.MinFreeBytes, MaxFileBytes: c.MaxFileBytes, Wait: c.Wait,
	}, clip, f, db, ids)
	if err != nil {
		return nil, err
	}
	// A video begins to come once it is put together: silence until then
	// says nothing.
	f.timing.stall = f.timing.total
	return f, nil
}

// slot takes one of the turns of the videos and then one at the source.
func (f *Clips) slot(ctx context.Context) (func(), error) {
	select {
	case f.taking <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
	}
	release, err := f.engine.StreamSlot(ctx)
	if err != nil {
		<-f.taking
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return func() {
		release()
		<-f.taking
	}, nil
}

// known is what music_clips has of a track.
type known struct {
	state          int
	video, refused string
	fresh          bool
}

func (f *Clips) known(ctx context.Context, trackID int64) (known, error) {
	var k known
	var checked int64
	err := f.db.QueryRowContext(ctx, "SELECT state, video_id, refused_id, checked_at FROM music_clips WHERE track_id = ?", trackID).
		Scan(&k.state, &k.video, &k.refused, &checked)
	if errors.Is(err, sql.ErrNoRows) {
		return known{}, nil
	}
	if err != nil {
		return known{}, fmt.Errorf("renditions: the clip of track %d: %w", trackID, err)
	}
	k.fresh = f.now().Sub(time.UnixMilli(checked)) < clipRecheck
	return k, nil
}

func (f *Clips) keep(ctx context.Context, trackID int64, k known) error {
	_, err := f.exec(ctx, "INSERT INTO music_clips (track_id, state, video_id, refused_id, checked_at) VALUES (?, ?, ?, ?, ?)"+
		" ON DUPLICATE KEY UPDATE state = VALUES(state), video_id = VALUES(video_id), refused_id = VALUES(refused_id), checked_at = VALUES(checked_at)",
		trackID, k.state, k.video, k.refused, f.millis())
	return err
}

func (f *Clips) gone(ctx context.Context, trackID int64) (bool, error) {
	var removed bool
	err := f.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM music_unavailable_tracks WHERE track_id = ? AND removed_at <> 0)", trackID).Scan(&removed)
	if err != nil {
		return false, fmt.Errorf("renditions: track %d: %w", trackID, err)
	}
	if removed {
		return true, nil
	}
	k, err := f.known(ctx, trackID)
	return k.fresh && k.state == clipNone, err
}

// look searches the source for the video of the track and keeps what it
// found. The caller holds a turn at the source.
func (f *Clips) look(ctx context.Context, trackID int64, refused string) (known, error) {
	var s clips.Song
	err := f.db.QueryRowContext(ctx, "SELECT title, performer, duration FROM music_tracks WHERE id = ?", trackID).Scan(&s.Title, &s.Performer, &s.Seconds)
	if err != nil {
		return known{}, fmt.Errorf("renditions: track %d: %w", trackID, err)
	}
	list, err := f.videos.Videos(ctx, clips.Query(s))
	if err != nil {
		result := "unavailable"
		if errors.Is(err, clips.ErrLimited) {
			result = "limited"
		}
		metricClipLookups.Inc(result)
		return known{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	k := known{refused: refused, fresh: true}
	if v := clips.Choose(s, list, refused); v != nil {
		k.state, k.video = clipKnown, v.ID
		metricClipLookups.Inc("found")
	} else {
		metricClipLookups.Inc("none")
	}
	return k, f.keep(ctx, trackID, k)
}

func (f *Clips) open(ctx context.Context, trackID int64, alive func()) (*incoming, error) {
	k, err := f.known(ctx, trackID)
	if err != nil {
		return nil, err
	}
	for range clipTries {
		if k.state != clipKnown || !k.fresh {
			if k, err = f.look(ctx, trackID, k.refused); err != nil {
				return nil, err
			}
			if k.state != clipKnown {
				return nil, fmt.Errorf("%w: no video of the track", ErrGone)
			}
		}
		alive()
		s, err := f.videos.Clip(ctx, k.video)
		switch {
		case err == nil:
			video := k.video
			return &incoming{Stream: s, prepare: func(ctx context.Context, m *media) { f.preview(ctx, trackID, video, m) }}, nil
		case !errors.Is(err, clips.ErrGone):
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		// This one cannot be had: another is looked for, and until one is
		// found the track has none.
		k = known{state: clipNone, refused: k.video}
		if err := f.keep(ctx, trackID, k); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%w: the videos of the track cannot be had", ErrGone)
}

func (f *Clips) inspect(r io.ReaderAt, size int64) (*media, error) { return inspectClip(r, size) }

// mark gives up the video the track has.
func (f *Clips) mark(ctx context.Context, trackID int64) error {
	k, err := f.known(ctx, trackID)
	if err != nil {
		return err
	}
	return f.keep(ctx, trackID, known{state: clipNone, refused: k.video})
}

// preview stores the picture of the video as a photo of Pluma, whose sizes
// become the thumbnails of the document. A video whose picture could not be
// had is registered without one.
func (f *Clips) preview(ctx context.Context, trackID int64, video string, m *media) {
	ctx, cancel := context.WithTimeout(ctx, previewTimeout)
	defer cancel()
	err := func() error {
		img, err := f.videos.Preview(ctx, video)
		if err != nil {
			return err
		}
		if img, err = cropTo(img, m.width, m.height); err != nil {
			return err
		}
		b, err := f.photos.UploadPhoto(ctx, img)
		if err != nil {
			return err
		}
		photo := &mtproto.Photo{}
		if err := proto.Unmarshal(b, photo); err != nil {
			return err
		}
		m.preview, m.previewID = b, photo.GetId()
		return nil
	}()
	if err != nil {
		logx.WithContext(ctx).Errorf("renditions: the picture of the clip of track %d: %v", trackID, err)
	}
}

// cropTo cuts the middle of the shape of width by height out of a JPEG: the
// pictures of videos are 16:9 or 4:3 with black bars whatever the video is.
func cropTo(img []byte, width, height int32) ([]byte, error) {
	src, err := jpeg.Decode(bytes.NewReader(img))
	if err != nil {
		return nil, fmt.Errorf("the picture of a video: %w", err)
	}
	b := src.Bounds()
	w, h := int64(b.Dx()), int64(b.Dy())
	if w < 32 || h < 32 || width <= 0 || height <= 0 {
		return nil, fmt.Errorf("a picture of %d x %d for a video of %d x %d", w, h, width, height)
	}
	cw, ch := w, w*int64(height)/int64(width)
	if ch > h {
		cw, ch = h*int64(width)/int64(height), h
	}
	var out image.Image = imaging.CropCenter(src, int(max(cw, 1)), int(max(ch, 1)))
	out = imaging.Fit(out, previewSide, previewSide, imaging.Lanczos)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 87}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Playing has the track looked for a video, soon and beside the request:
// somebody begins to play it.
func (f *Clips) Playing(trackID int64) {
	select {
	case f.wanted <- trackID:
	default: // Run finds it among the played ones later
	}
}

// Known reports whether the track is known to have a video now.
func (f *Clips) Known(ctx context.Context, trackID int64) (bool, error) {
	k, err := f.known(ctx, trackID)
	return k.state == clipKnown, err
}

// Run keeps the cache in order and looks for the videos of the tracks that
// are played, until ctx is done.
func (f *Clips) Run(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		every(ctx, sweepEvery, f.sweep)
	}()
	defer func() { <-done }()

	t := time.NewTicker(f.lookupEvery)
	defer t.Stop()
	var restUntil time.Time
	for {
		var id int64
		var err error
		select {
		case <-ctx.Done():
			return
		case id = <-f.wanted:
		case <-t.C:
			if id, err = f.nextPlayed(ctx); err != nil && ctx.Err() == nil {
				logx.WithContext(ctx).Errorf("renditions: the played tracks: %v", err)
			}
		}
		if id == 0 || f.now().Before(restUntil) {
			continue
		}
		if err := f.learn(ctx, id); err != nil && ctx.Err() == nil {
			logx.WithContext(ctx).Infof("renditions: whether track %d has a clip: %v", id, err)
			restUntil = f.now().Add(lookupRest)
		}
	}
}

// nextPlayed is the track handed out last whose video is not known, 0 when
// every one is.
func (f *Clips) nextPlayed(ctx context.Context) (int64, error) {
	var id int64
	err := f.db.QueryRowContext(ctx, "SELECT r.track_id FROM music_renditions r LEFT JOIN music_clips c ON c.track_id = r.track_id"+
		" WHERE r.state = ? AND r.kind = ? AND (c.track_id IS NULL OR c.checked_at < ?) ORDER BY r.handed_at DESC LIMIT 1",
		musicfiles.StateReady, KindYT, f.now().Add(-clipRecheck).UnixMilli()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// learn looks for the video of the track unless it was within clipRecheck,
// and only with a free turn at the source: no user waits for it.
func (f *Clips) learn(ctx context.Context, trackID int64) error {
	k, err := f.known(ctx, trackID)
	if err != nil || k.fresh {
		return err
	}
	release, ok := f.engine.TryStreamSlot()
	if !ok {
		return nil
	}
	defer release()
	_, err = f.look(ctx, trackID, k.refused)
	return err
}
