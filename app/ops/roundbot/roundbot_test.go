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

package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
)

func TestParseProbe(t *testing.T) {
	for name, c := range map[string]struct {
		out  string
		want time.Duration
		fail bool
	}{
		"a video":        {`{"streams":[{"duration":"1.0"}],"format":{"duration":"75.5"}}`, 75500 * time.Millisecond, false},
		"the stream's":   {`{"streams":[{"duration":"3.0"}],"format":{}}`, 3 * time.Second, false},
		"not known":      {`{"streams":[{}],"format":{"duration":"N/A"}}`, 0, false},
		"only sound":     {`{"streams":[],"format":{"duration":"5"}}`, 0, true},
		"a song's cover": {`{"streams":[{"disposition":{"attached_pic":1}}],"format":{"duration":"5"}}`, 0, true},
		"nothing":        {``, 0, true},
	} {
		if d, err := parseProbe([]byte(c.out)); d != c.want || (err != nil) != c.fail {
			t.Errorf("%s: %v, %v", name, d, err)
		}
	}
}

// Videos of any shape, longer than a minute or without sound become square
// ones of the whole length.
func TestConvert(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip("no " + bin)
		}
	}
	for name, c := range map[string]struct {
		size    string
		seconds string
		file    string
		args    []string
		want    time.Duration
	}{
		"portrait, over a minute": {"180x320", "75", "in.mp4", []string{"-f", "lavfi", "-i", "sine", "-t", "75"}, 75 * time.Second},
		"landscape, no sound":     {"321x181", "2", "in.mkv", []string{"-pix_fmt", "yuv444p"}, 2 * time.Second},
	} {
		in := filepath.Join(t.TempDir(), c.file)
		args := append([]string{"-loglevel", "error", "-f", "lavfi", "-i", "testsrc=rate=10:size=" + c.size + ":duration=" + c.seconds}, c.args...)
		if out, err := exec.Command("ffmpeg", append(args, in)...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
		file, d, err := convert(context.Background(), in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if d < c.want-time.Second || d > c.want+time.Second {
			t.Errorf("%s: %v, want %v", name, d, c.want)
		}
		size, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height,pix_fmt", "-of", "csv=p=0", file).Output()
		if err != nil || string(size) != "640,640,yuv420p\n" {
			t.Errorf("%s: %q, %v", name, size, err)
		}
	}
}

func TestVideoOf(t *testing.T) {
	message := func(mime string, attrs ...*mtproto.DocumentAttribute) *mtproto.Message {
		return &mtproto.Message{Media: &mtproto.MessageMedia{
			PredicateName: mtproto.Predicate_messageMediaDocument,
			Document:      &mtproto.Document{MimeType: mime, Attributes: attrs},
		}}
	}
	name := func(n string) *mtproto.DocumentAttribute {
		return mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{FileName: n}).To_DocumentAttribute()
	}
	for what, c := range map[string]struct {
		m    *mtproto.Message
		want bool
	}{
		"text":              {&mtproto.Message{Message: "hi"}, false},
		"a video":           {message("video/quicktime"), true},
		"a file of a video": {message("application/octet-stream", name("IMG_1.MOV")), true},
		"a song":            {message("audio/mpeg", name("a.mp3")), false},
	} {
		if got := videoOf(c.m) != nil; got != c.want {
			t.Errorf("%s: %v", what, got)
		}
	}
}

// The updates are noted only once nothing waits, and a message done is not
// done again after a restart.
func TestStateOverARestart(t *testing.T) {
	dir := t.TempDir()
	b := &bot{cfg: config{dataDir: dir}, wake: make(chan struct{}, 1), waiting: map[int64]int{}}
	b.seen(10)
	b.push(job{user: 1, msgId: 5})
	b.push(job{user: 1, msgId: 6})
	b.seen(12)
	b.jobs = b.jobs[1:]
	b.saveLocked(5)

	again := &bot{cfg: config{dataDir: dir}}
	if err := again.load(); err != nil || again.saved != (state{Pts: 10, Done: 5}) {
		t.Fatalf("while one waits: %+v, %v", again.saved, err)
	}
	b.jobs = nil
	b.saveLocked(6)
	if err := again.load(); err != nil || again.saved != (state{Pts: 12, Done: 6}) {
		t.Fatalf("when none waits: %+v, %v", again.saved, err)
	}
}

func TestQueueLimit(t *testing.T) {
	b := &bot{wake: make(chan struct{}, 1), waiting: map[int64]int{}}
	for range queueLimit {
		if !b.push(job{user: 1}) {
			t.Fatal("refused before the limit")
		}
	}
	if b.push(job{user: 1}) || !b.push(job{user: 2}) {
		t.Error("the limit is not of one user")
	}
}
