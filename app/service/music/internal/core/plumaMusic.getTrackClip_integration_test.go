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

package core

import (
	"bytes"
	"context"
	"database/sql"
	"image"
	"image/jpeg"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/config"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/renditions"
	"github.com/teamgram/teamgram-server/app/service/music/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
)

// oneVideo is a source with the video of "Кино — Звезда" alone.
type oneVideo struct {
	mu   sync.Mutex
	hold chan struct{}
}

func (*oneVideo) Videos(_ context.Context, q string) ([]clips.Video, error) {
	if q != "Кино Звезда" {
		return nil, nil
	}
	return []clips.Video{{ID: "6MagMrsw3O4", Title: "Звезда", Artists: []string{"Kino"}, Seconds: 178, Official: true}}, nil
}

func (v *oneVideo) Clip(context.Context, string) (*engine.Stream, error) {
	v.mu.Lock()
	hold := v.hold
	v.mu.Unlock()
	if hold != nil {
		<-hold
	}
	b := enginetest.Clip(177, 900, 720, 4000, 1)
	return &engine.Stream{Body: io.NopCloser(bytes.NewReader(b)), Size: int64(len(b))}, nil
}

func (*oneVideo) Preview(context.Context, string) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 640, 480)), nil)
	return b.Bytes(), err
}

// TestGetTrackClip: the video of a track is an ordinary video document with
// its size, length and pictures; PREPARING while it comes, UNAVAILABLE for a
// track without one; and has_clip is true once it is known, for the player
// of a track that is played for the first time as well.
func TestGetTrackClip(t *testing.T) {
	ctx := t.Context()
	if err := testMySQL.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", testMySQL.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e := enginetest.New()
	defer e.Close()
	ec := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef", Slots: 4, Queue: 16, StreamQueue: 16, Timeout: 5 * time.Second}
	e.User, e.Password = ec.User, ec.Password
	client, err := engine.New(ec)
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New(db, client, photos{})
	rc := renditions.Config{Dir: t.TempDir(), MaxBytes: 1 << 30, MaxFileBytes: 1 << 20, Wait: 500 * time.Millisecond}
	documents := &ids{n: 1 << 60}
	files, err := renditions.New(rc, db, client, reg, documents)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Stop()
	source := &oneVideo{hold: make(chan struct{})}
	videos, err := renditions.NewClips(renditions.ClipsConfig{MaxBytes: 1 << 30, MaxFileBytes: 1 << 20, Wait: 300 * time.Millisecond, Parallel: 2}, rc, db, client, source, photos{}, documents)
	if err != nil {
		t.Fatal(err)
	}
	defer videos.Stop()
	sc := &svc.ServiceContext{Config: config.Config{CoverWait: time.Second}, Engine: client, Registry: reg, Files: files, Clips: videos}
	c := New(ctx, sc)
	get := func(id int64) (*mtproto.Document, error) {
		return c.PlumaMusicGetTrackClip(&mtproto.TLPlumaMusicGetTrackClip{Id: id})
	}
	hasClip := func(c *MusicCore, id int64) bool {
		t.Helper()
		r, err := c.PlumaMusicGetTracks(&mtproto.TLPlumaMusicGetTracks{Id: []int64{id}})
		if err != nil || len(r.GetDatas()) != 1 {
			t.Fatalf("%v %v", r, err)
		}
		return r.GetDatas()[0].GetHasClip()
	}
	tracks, err := reg.RegisterSongs(ctx, []engine.Song{
		{ID: "s1", Title: "Звезда", Artist: "Кино", Duration: 225},
		{ID: "s2", Title: "Another", Artist: "Кино", Duration: 200},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := get(tracks[1]); !mtproto.StatusErrEqual(err, mtproto.ErrMusicTrackUnavailable) || hasClip(c, tracks[1]) {
		t.Errorf("a track without a video: %v", err)
	}
	for _, bad := range []int64{0, 999999} {
		if _, err := get(bad); !mtproto.StatusErrEqual(err, mtproto.ErrMusicTrackInvalid) {
			t.Errorf("track %d: %v", bad, err)
		}
	}
	if _, err := get(tracks[0]); !mtproto.StatusErrEqual(err, mtproto.ErrMusicTrackPreparing) {
		t.Fatalf("%v, want MUSIC_TRACK_PREPARING", err)
	}
	close(source.hold)
	var d *mtproto.Document
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if d, err = get(tracks[0]); err == nil {
			break
		}
		if !mtproto.StatusErrEqual(err, mtproto.ErrMusicTrackPreparing) || time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	if d.GetPredicateName() != mtproto.Predicate_document || d.GetId() == 0 || d.GetAccessHash() == 0 || d.GetMimeType() != musicfiles.ClipMimeType || d.GetSize2_INT64() == 0 || len(d.GetFileReference()) != 0 {
		t.Errorf("the document: %v", d)
	}
	video, name := d.GetAttributes()[0], d.GetAttributes()[1]
	if video.GetPredicateName() != mtproto.Predicate_documentAttributeVideo || video.GetW() != 900 || video.GetH() != 720 ||
		video.GetDuration_FLOAT64() != 177 || !video.GetSupportsStreaming() || video.GetNosound() || video.GetRoundMessage() {
		t.Errorf("the video: %v", video)
	}
	if name.GetFileName() != "Кино - Звезда.mp4" {
		t.Errorf("the file name %q", name.GetFileName())
	}
	if len(d.GetThumbs()) == 0 {
		t.Error("the video has no picture")
	}
	if !hasClip(c, tracks[0]) {
		t.Error("has_clip is not set")
	}

	// Without the service of the videos no track says that it has one.
	on := sc.Clips
	sc.Clips = nil
	defer func() { sc.Clips = on }()
	c = New(ctx, sc)
	if _, err := get(tracks[0]); !mtproto.StatusErrEqual(err, mtproto.ErrMusicUnavailable) || hasClip(c, tracks[0]) {
		t.Errorf("without the service: %v, has_clip %v", err, hasClip(c, tracks[0]))
	}
}

// TestPlayedTrackHasClip: playing a track has it looked for a video.
func TestPlayedTrackHasClip(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := testMySQL.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", testMySQL.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e := enginetest.New()
	defer e.Close()
	ec := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef", Slots: 4, Queue: 16, StreamQueue: 16, Timeout: 5 * time.Second}
	e.User, e.Password = ec.User, ec.Password
	client, err := engine.New(ec)
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New(db, client, photos{})
	rc := renditions.Config{Dir: t.TempDir(), MaxBytes: 1 << 30, MaxFileBytes: 1 << 20, Wait: 10 * time.Second}
	files, err := renditions.New(rc, db, client, reg, &ids{n: 1 << 60})
	if err != nil {
		t.Fatal(err)
	}
	defer files.Stop()
	videos, err := renditions.NewClips(renditions.ClipsConfig{MaxBytes: 1 << 30, MaxFileBytes: 1 << 20, Wait: time.Second, Parallel: 2}, rc, db, client, &oneVideo{}, photos{}, &ids{n: 1 << 61})
	if err != nil {
		t.Fatal(err)
	}
	defer videos.Stop()
	done := make(chan struct{})
	go func() { videos.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	c := New(ctx, &svc.ServiceContext{Config: config.Config{CoverWait: time.Second}, Engine: client, Registry: reg, Files: files, Clips: videos})
	tracks, err := reg.RegisterSongs(ctx, []engine.Song{{ID: "s1", Title: "Звезда", Artist: "Кино", Duration: 225}})
	if err != nil {
		t.Fatal(err)
	}
	hold := make(chan struct{})
	e.Lock()
	e.Recordings["s1"] = &enginetest.Recording{Data: enginetest.M4A(226, 5000, 1), Hold: hold}
	e.Unlock()
	time.AfterFunc(time.Second, func() { close(hold) }) // the sound of a cold track takes a second or more
	r, err := c.PlumaMusicGetTrackFile(&mtproto.TLPlumaMusicGetTrackFile{Id: tracks[0]})
	if err != nil {
		t.Fatal(err)
	}
	if !r.GetTrack().GetHasClip() {
		t.Error("the answer of the first play does not say that the track has a video")
	}
}
