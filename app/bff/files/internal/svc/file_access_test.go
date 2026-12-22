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

package svc

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/media/media"

	"github.com/zeromicro/go-zero/core/logx/logtest"
)

// accessMedia has the document 1 and the photo 2, both with the hash 10; it
// fails for the id 9 and, while held, does not answer.
type accessMedia struct {
	mu   sync.Mutex
	n    int
	hold chan struct{}
}

func (m *accessMedia) call() {
	m.mu.Lock()
	m.n++
	hold := m.hold
	m.mu.Unlock()
	if hold != nil {
		<-hold
	}
}

func (m *accessMedia) calls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.n
}

func (m *accessMedia) MediaGetDocument(_ context.Context, in *media.TLMediaGetDocument) (*mtproto.Document, error) {
	m.call()
	switch in.GetId() {
	case 1:
		return mtproto.MakeTLDocument(&mtproto.Document{Id: 1, AccessHash: 10}).To_Document(), nil
	case 9:
		return nil, errors.New("media is down")
	}
	return mtproto.MakeTLDocumentEmpty(&mtproto.Document{Id: in.GetId()}).To_Document(), nil
}

func (m *accessMedia) MediaGetPhoto(_ context.Context, in *media.TLMediaGetPhoto) (*mtproto.Photo, error) {
	m.call()
	if in.GetPhotoId() == 2 {
		return mtproto.MakeTLPhoto(&mtproto.Photo{Id: 2, AccessHash: 10}).To_Photo(), nil
	}
	return mtproto.MakeTLPhotoEmpty(&mtproto.Photo{Id: in.GetPhotoId()}).To_Photo(), nil
}

// counts collects what is counted.
type counts struct {
	mu   sync.Mutex
	list []string
}

func (c *counts) add(app, kind, result string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = append(c.list, app+" "+kind+" "+result)
}

// wait returns the counts once there are n of them.
func (c *counts) wait(t *testing.T, n int) []string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		c.mu.Lock()
		list := slices.Clone(c.list)
		c.mu.Unlock()
		if len(list) >= n {
			return list
		}
	}
	t.Fatalf("%d counts, want %d", len(c.list), n)
	return nil
}

func newAccess(t *testing.T) (*FileAccess, *accessMedia, *counts) {
	t.Helper()
	m, c := &accessMedia{}, &counts{}
	a, err := NewFileAccess(m)
	if err != nil {
		t.Fatal(err)
	}
	a.count = c.add
	return a, m, c
}

func documentAt(id, hash int64, thumb string) *mtproto.InputFileLocation {
	return mtproto.MakeTLInputDocumentFileLocation(&mtproto.InputFileLocation{Id: id, AccessHash: hash, ThumbSize: thumb}).To_InputFileLocation()
}

func photoAt(id, hash int64) *mtproto.InputFileLocation {
	return mtproto.MakeTLInputPhotoFileLocation(&mtproto.InputFileLocation{Id: id, AccessHash: hash, ThumbSize: "x"}).To_InputFileLocation()
}

func TestFileAccessResults(t *testing.T) {
	for _, c := range []struct {
		pack string
		loc  *mtproto.InputFileLocation
		want string
	}{
		{"ios", documentAt(1, 10, ""), "ios document match"},
		{"android", documentAt(1, 11, ""), "android document mismatch"},
		{"tdesktop", documentAt(1, 0, ""), "tdesktop document empty"},
		{"macos", documentAt(1, 11, "m"), "macos document_thumb mismatch"},
		{"web", photoAt(2, 10), "webk photo match"},
		{"somebody's", photoAt(2, 11), "other photo mismatch"},
		{"ios", documentAt(5, 10, ""), "ios document unknown"},
		{"ios", photoAt(5, 10), "ios photo unknown"},
		{"ios", documentAt(9, 10, ""), "ios document error"},
	} {
		a, _, got := newAccess(t)
		a.Look(context.Background(), c.pack, c.loc, 0)
		if list := got.wait(t, 1); len(list) != 1 || list[0] != c.want {
			t.Errorf("%v, want %s", list, c.want)
		}
	}
}

// A file is looked up once however many parts of it are read; a location
// without an access_hash of a file not at all; a request that was canceled
// is counted all the same.
func TestFileAccessOncePerFile(t *testing.T) {
	a, m, got := newAccess(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.Look(ctx, "ios", documentAt(1, 10, ""), 0)
	got.wait(t, 1)
	a.Look(ctx, "ios", documentAt(1, 10, ""), 0)
	a.Look(ctx, "ios", documentAt(1, 10, ""), 1<<20)
	a.Look(ctx, "ios", mtproto.MakeTLInputPeerPhotoFileLocation(&mtproto.InputFileLocation{PhotoId: 2}).To_InputFileLocation(), 0)
	a.Look(ctx, "ios", mtproto.MakeTLInputEncryptedFileLocation(&mtproto.InputFileLocation{Id: 1}).To_InputFileLocation(), 0)
	// The same file by another hash is another request.
	a.Look(ctx, "ios", documentAt(1, 12, ""), 0)
	if list := got.wait(t, 2); len(list) != 2 || list[1] != "ios document mismatch" || m.calls() != 2 {
		t.Errorf("%v, %d lookups", list, m.calls())
	}

	// A lookup that failed is made again.
	a.Look(ctx, "ios", documentAt(9, 1, ""), 0)
	got.wait(t, 3)
	a.Look(ctx, "ios", documentAt(9, 1, ""), 0)
	got.wait(t, 4)

	var none *FileAccess
	none.Look(ctx, "ios", documentAt(1, 10, ""), 0)
}

// A slow media holds up no answer: the lookups are bounded, the others are
// counted as skipped.
func TestFileAccessSlowMedia(t *testing.T) {
	a, m, got := newAccess(t)
	hold := make(chan struct{})
	m.hold = hold
	start := time.Now()
	for i := range int64(accessLookups + 3) {
		a.Look(context.Background(), "ios", documentAt(1, 100+i, ""), 0)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("held up for %v", d)
	}
	list := got.wait(t, 3)
	if n := len(list); n != 3 || list[0] != "ios document skipped" {
		t.Errorf("%v", list)
	}
	close(hold)
	got.wait(t, accessLookups+3)
}

// The log has a line a minute with the numbers, and nothing of the user.
func TestFileAccessLog(t *testing.T) {
	buf := logtest.NewCollector(t)
	a, _, _ := newAccess(t)
	now := time.Now()
	a.now = func() time.Time { return now }
	lines := func() int { return strings.Count(buf.String(), "another access_hash") }
	for i := range int64(5) {
		a.tell(context.Background(), "ios document", 100+i)
	}
	a.tell(context.Background(), "android photo", 200)
	if lines() != 1 {
		t.Errorf("%d lines in a minute, want 1", lines())
	}
	now = now.Add(accessLogEvery)
	a.tell(context.Background(), "android photo", 201)
	if lines() != 2 || !strings.Contains(buf.String(), fmt.Sprintf("android photo 2, ios document 4; the last file %d", 201)) {
		t.Errorf("%s", buf.String())
	}
}
