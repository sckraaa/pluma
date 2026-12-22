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

//go:build integration

package renditions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"google.golang.org/protobuf/proto"
)

// videoSource is a double of the service music-clips.
type videoSource struct {
	mu sync.Mutex
	// list are the videos by query, files the videos by id, errs what a
	// video answers instead.
	list  map[string][]clips.Video
	files map[string][]byte
	errs  map[string]error
	// searchErr is what every search answers when not nil, hold is waited
	// for before a video comes.
	searchErr error
	hold      chan struct{}

	searches, taken  int
	inflight, atOnce int
}

func (s *videoSource) Videos(_ context.Context, q string) ([]clips.Video, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searches++
	if s.searchErr != nil {
		return nil, s.searchErr
	}
	return s.list[q], nil
}

func (s *videoSource) Clip(ctx context.Context, id string) (*engine.Stream, error) {
	s.mu.Lock()
	s.taken++
	s.inflight++
	s.atOnce = max(s.atOnce, s.inflight)
	hold, data, err := s.hold, s.files[id], s.errs[id]
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inflight--
		s.mu.Unlock()
	}()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return nil, clips.ErrUnavailable
		}
	}
	if err != nil {
		return nil, err
	}
	return &engine.Stream{Body: io.NopCloser(bytes.NewReader(data)), Size: int64(len(data))}, nil
}

func (s *videoSource) Preview(context.Context, string) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1280, 720)), nil)
	return b.Bytes(), err
}

func (s *videoSource) counts() (searches, taken int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.searches, s.taken
}

// keptPhotos stores pictures as the photo 77 and remembers their size.
type keptPhotos struct {
	mu   sync.Mutex
	last image.Config
}

func (p *keptPhotos) UploadPhoto(_ context.Context, b []byte) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var err error
	if p.last, err = jpeg.DecodeConfig(bytes.NewReader(b)); err != nil {
		return nil, err
	}
	return proto.Marshal(mtproto.MakeTLPhoto(&mtproto.Photo{Id: 77}).To_Photo())
}

func clipFile(n int) []byte { return enginetest.Clip(200, 960, 720, fileSize, byte(n)) }

// official is the video of the song n, with id v<n>.
func official(n int) clips.Video {
	return clips.Video{ID: fmt.Sprintf("v%d", n), Title: fmt.Sprintf("Song %d (Official Video)", n), Artists: []string{"Artist"}, Seconds: 210, Official: true}
}

func query(n int) string { return fmt.Sprintf("Artist Song %d", n) }

// clips opens the cache of the videos over s as a process of the service
// does.
func (e *env) clips(s *videoSource, mod func(*ClipsConfig)) (*Clips, *keptPhotos) {
	e.t.Helper()
	c := ClipsConfig{MaxBytes: 1 << 30, MaxFileBytes: 1 << 20, Wait: 10 * time.Second, Parallel: 2}
	if mod != nil {
		mod(&c)
	}
	p := &keptPhotos{}
	f, err := NewClips(c, Config{Dir: e.dir}, e.db, e.client, s, p, ids{})
	if err != nil {
		e.t.Fatal(err)
	}
	f.now = e.clock.now
	f.timing.lease, f.timing.renew, f.timing.poll = 3*time.Second, 300*time.Millisecond, 20*time.Millisecond
	e.t.Cleanup(f.Stop)
	return f, p
}

func newVideos(n ...int) *videoSource {
	s := &videoSource{list: map[string][]clips.Video{}, files: map[string][]byte{}, errs: map[string]error{}}
	for _, i := range n {
		s.list[query(i)] = []clips.Video{official(i)}
		s.files[official(i).ID] = clipFile(i)
	}
	return s
}

func (e *env) hasClip(trackID int64) bool {
	e.t.Helper()
	list, err := e.reg.Tracks(e.t.Context(), []int64{trackID})
	if err != nil || len(list) != 1 {
		e.t.Fatalf("track %d: %v %v", trackID, list, err)
	}
	return list[0].HasClip
}

// TestClip: the video of a track is found, taken once for everyone who asks
// and handed out as one document with its size, its length and its picture
// in the shape of the video; the files are beside the sound and apart from
// it.
func TestClip(t *testing.T) {
	e := newEnv(t, nil)
	s := newVideos(1)
	s.hold = make(chan struct{})
	f, photos := e.clips(s, nil)
	id := e.track(1, true)
	if e.hasClip(id) {
		t.Error("a track never looked for has a clip")
	}
	sound := e.must(e.files(nil).Get(t.Context(), id))

	const viewers = 10
	got := make([]*Rendition, viewers)
	var wg sync.WaitGroup
	for i := range viewers {
		wg.Go(func() { got[i], _ = f.Get(t.Context(), id) })
	}
	eventually(t, "the video asked for", func() bool { _, n := s.counts(); return n > 0 })
	time.Sleep(50 * time.Millisecond)
	close(s.hold)
	wg.Wait()
	r := got[0]
	for _, g := range got {
		if g == nil || r == nil || g.DocumentID != r.DocumentID {
			t.Fatalf("%+v and %+v", g, r)
		}
	}
	if searches, taken := s.counts(); searches != 1 || taken != 1 {
		t.Errorf("%d searches, %d videos taken; want one of each", searches, taken)
	}
	if r.DocumentID == sound.DocumentID || r.Width != 960 || r.Height != 720 || r.Duration != 200 || r.CoverPhotoID != 77 || len(r.Preview) == 0 {
		t.Errorf("%+v", r)
	}
	if photos.last.Width*720 != photos.last.Height*960 || photos.last.Width > previewSide {
		t.Errorf("a picture of %d x %d for a video of 960 x 720", photos.last.Width, photos.last.Height)
	}
	if int64(r.AccessHash>>32) != int64(int32(mtproto.CRC32_storage_fileMp4)) {
		t.Errorf("the access hash %x", r.AccessHash)
	}
	data, err := os.ReadFile(filepath.Join(e.dir, filepath.FromSlash(musicfiles.ClipPath(r.DocumentID))))
	if err != nil || !bytes.Equal(data, clipFile(1)) {
		t.Errorf("%d bytes, %v", len(data), err)
	}
	if !e.hasClip(id) {
		t.Error("the track has no clip after it was found")
	}
	store, err := musicfiles.NewStore(e.db)
	if err != nil {
		t.Fatal(err)
	}
	if mf, err := store.File(t.Context(), r.DocumentID); err != nil || mf == nil || !mf.Ready() || mf.Path != musicfiles.ClipPath(r.DocumentID) || mf.CoverPhotoID != 77 {
		t.Errorf("the file for bff: %+v, %v", mf, err)
	}
	// The next one is from the cache.
	if again := e.must(f.Get(t.Context(), id)); again.DocumentID != r.DocumentID {
		t.Error("another document from the cache")
	}
}

// TestClipNone: a track without an official video is told so, and the source
// is not asked again for a month; a source that does not answer says nothing.
func TestClipNone(t *testing.T) {
	e := newEnv(t, nil)
	s := newVideos()
	f, _ := e.clips(s, nil)
	id := e.track(1, false)
	s.searchErr = clips.ErrLimited
	if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrUnavailable) || e.count("SELECT COUNT(*) FROM music_clips") != 0 {
		t.Fatalf("%v, want ErrUnavailable and nothing kept", err)
	}
	s.searchErr = nil
	upload := official(1)
	upload.Official = false
	s.list[query(1)] = []clips.Video{upload}
	for range 2 {
		if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrGone) {
			t.Fatalf("%v, want ErrGone", err)
		}
	}
	if searches, taken := s.counts(); searches != 2 || taken != 0 || e.hasClip(id) {
		t.Errorf("%d searches, %d videos, has_clip %v", searches, taken, e.hasClip(id))
	}
	e.clock.add(clipRecheck + time.Hour)
	s.list[query(1)], s.files["v1"] = []clips.Video{official(1)}, clipFile(1)
	e.must(f.Get(t.Context(), id))
}

// TestClipRefused: a video that cannot be had is not the track's any more:
// the next one is taken, and without one the track has none. A video the
// clients could not play is refused as well.
func TestClipRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		break1 func(s *videoSource)
		second bool
		want   error
	}{
		"gone, another one":  {func(s *videoSource) { s.errs["v1"] = clips.ErrGone }, true, nil},
		"gone, the only one": {func(s *videoSource) { s.errs["v1"] = clips.ErrGone }, false, ErrGone},
		"without H.264": {func(s *videoSource) {
			s.files["v1"] = bytes.Replace(clipFile(1), []byte("avc1\x00"), []byte("vp09\x00"), 1)
		}, false, ErrGone},
		"sound alone":         {func(s *videoSource) { s.files["v1"] = recording(1) }, false, ErrGone},
		"the service limited": {func(s *videoSource) { s.errs["v1"] = clips.ErrLimited }, false, ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, nil)
			s := newVideos(1)
			tc.break1(s)
			if tc.second {
				v := official(1)
				v.ID = "second"
				s.list[query(1)] = append(s.list[query(1)], v)
				s.files["second"] = clipFile(2)
			}
			f, _ := e.clips(s, nil)
			id := e.track(1, false)
			_, err := f.Get(t.Context(), id)
			if !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if has := e.hasClip(id); has == errors.Is(tc.want, ErrGone) {
				t.Errorf("has_clip %v after %v", has, err)
			}
			if tc.want == ErrGone {
				// The refused one is not chosen again.
				e.clock.add(clipRecheck + time.Hour)
				_, before := s.counts()
				if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrGone) {
					t.Errorf("a month later: %v", err)
				}
				if _, after := s.counts(); after != before {
					t.Error("the refused video asked for again")
				}
			}
		})
	}
}

// TestClipsLearned: the tracks that are played are looked for a video, once,
// and nothing else is: not a track of a list, and not while the source is
// busy with what users wait for.
func TestClipsLearned(t *testing.T) {
	e := newEnv(t, func(c *engine.Config) { c.Streams = 1 })
	s := newVideos(1, 3)
	f, _ := e.clips(s, nil)
	f.lookupEvery = 20 * time.Millisecond
	files := e.files(nil)
	playing, listed, played := e.track(1, true), e.track(2, true), e.track(3, true)
	e.must(files.Get(t.Context(), played)) // before the service started

	release, err := e.client.StreamSlot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(200 * time.Millisecond)
	if n, _ := s.counts(); n != 0 {
		t.Errorf("%d searches with every turn at the source taken", n)
	}
	release()
	eventually(t, "the played track is looked for", func() bool { return e.hasClip(played) })
	f.Playing(playing)
	eventually(t, "the playing track is looked for", func() bool { return e.hasClip(playing) })
	f.Playing(playing)
	time.Sleep(200 * time.Millisecond)
	if n, taken := s.counts(); n != 2 || taken != 0 {
		t.Errorf("%d searches, %d videos taken; want two, none", n, taken)
	}
	if n := e.count("SELECT COUNT(*) FROM music_clips WHERE track_id = ?", listed); n != 0 {
		t.Error("a track nobody played was looked for")
	}
}

// TestClipsShareTheSource: the videos take at most their part of the turns
// at the source, and wait for one as the sound does.
func TestClipsShareTheSource(t *testing.T) {
	e := newEnv(t, func(c *engine.Config) { c.Streams = 3 })
	s := newVideos(1, 2, 3, 4)
	s.hold = make(chan struct{})
	f, _ := e.clips(s, nil)
	files := e.files(nil)
	var wg sync.WaitGroup
	for n := 1; n <= 4; n++ {
		id := e.track(n, true)
		wg.Go(func() {
			if _, err := f.Get(t.Context(), id); err != nil {
				t.Error(err)
			}
		})
	}
	eventually(t, "two videos come", func() bool { _, n := s.counts(); return n == 2 })
	e.must(files.Get(t.Context(), e.track(5, true))) // the third turn is the sound's
	close(s.hold)
	wg.Wait()
	if s.atOnce != 2 {
		t.Errorf("%d videos at once, want 2", s.atOnce)
	}
}

// TestClipsEviction: the videos have a limit of their own: a full cache of
// them gives up the one not watched the longest and no sound, and the sweep
// of one cache leaves the files of the other.
func TestClipsEviction(t *testing.T) {
	e := newEnv(t, nil)
	s := newVideos(1, 2, 3)
	size := int64(len(clipFile(1)))
	f, _ := e.clips(s, func(c *ClipsConfig) { c.MaxBytes = 2*size + size/2 })
	files := e.files(nil)
	var tracks []int64
	var sounds []*Rendition
	for n := 1; n <= 3; n++ {
		id := e.track(n, true)
		tracks = append(tracks, id)
		sounds = append(sounds, e.must(files.Get(t.Context(), id)))
		e.must(f.Get(t.Context(), id))
		e.clock.add(time.Minute)
	}
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1 AND kind = 'clip'"); n != 2 {
		t.Errorf("%d videos, want 2", n)
	}
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1 AND kind = 'clip' AND track_id = ?", tracks[0]); n != 0 {
		t.Error("the oldest video stayed")
	}
	e.clock.add(3 * orphanAge)
	f.sweep(t.Context())
	files.sweep(t.Context())
	for i, id := range tracks {
		if again := e.must(files.Get(t.Context(), id)); again.DocumentID != sounds[i].DocumentID {
			t.Errorf("the sound of track %d left with the videos", id)
		}
	}
	if n := e.count("SELECT COUNT(*) FROM music_renditions WHERE state = 1 AND kind = 'clip'"); n != 2 {
		t.Errorf("%d videos after the sweeps", n)
	}
	if !e.hasClip(tracks[0]) {
		t.Error("a video out of the cache is not the track's any more")
	}
}

// TestRemoved: a track removed for good is not fetched again, neither its
// sound nor its video, not even by a fetch that ran while it was removed,
// and the daily look leaves it.
func TestRemoved(t *testing.T) {
	e := newEnv(t, nil)
	s := newVideos(1)
	f, _ := e.clips(s, func(c *ClipsConfig) { c.Wait = 100 * time.Millisecond })
	files := e.files(nil)
	id := e.track(1, true)
	s.hold = make(chan struct{})
	if _, err := f.Get(t.Context(), id); !errors.Is(err, ErrPreparing) {
		t.Fatal(err)
	}
	if _, err := e.db.Exec("INSERT INTO music_unavailable_tracks (track_id, since, checked_at, removed_at) VALUES (?, 1, 1, 1)", id); err != nil {
		t.Fatal(err)
	}
	close(s.hold)
	f.wg.Wait()
	e.clock.add(10 * Recheck)
	files.sweep(t.Context())
	for name, get := range map[string]func(context.Context, int64) (*Rendition, error){"sound": files.Get, "video": f.Get} {
		if _, err := get(t.Context(), id); !errors.Is(err, ErrGone) {
			t.Errorf("the %s: %v, want ErrGone", name, err)
		}
	}
	if n := e.count("SELECT COUNT(*) FROM music_renditions"); n != 0 || !e.unavailable(id) {
		t.Errorf("%d files of a removed track, unavailable %v", n, e.unavailable(id))
	}
}

// TestCropTo: the bars beside or above the pictures of a video go.
func TestCropTo(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := range 480 {
		for x := range 640 {
			c := color.RGBA{R: 255, A: 255}
			if y < 60 || y >= 420 {
				c = color.RGBA{A: 255} // a 16:9 picture with bars in 4:3
			}
			src.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, src, nil); err != nil {
		t.Fatal(err)
	}
	out, err := cropTo(b.Bytes(), 1280, 720)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil || img.Bounds().Dx() != 640 || img.Bounds().Dy() != 360 {
		t.Fatalf("%v, %v", img.Bounds(), err)
	}
	if r, _, _, _ := img.At(320, 5).RGBA(); r < 0xd000 {
		t.Error("a bar is left at the top")
	}
	if _, err := cropTo([]byte("no picture"), 1280, 720); err == nil {
		t.Error("anything is a picture")
	}
}
