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
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/pkg/cdn"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
)

type oneMusicFile musicfiles.File

func (f *oneMusicFile) File(_ context.Context, id int64) (*musicfiles.File, error) {
	if id == f.DocumentID {
		return (*musicfiles.File)(f), nil
	}
	return nil, nil
}

type twoSources struct {
	err error
}

func (s *twoSources) DfsDownloadFile(context.Context, *dfs.TLDfsDownloadFile) (*mtproto.Upload_File, error) {
	return &mtproto.Upload_File{Bytes: []byte("document")}, nil
}

func (s *twoSources) DfsDownloadMusicFile(_ context.Context, in *dfs.TLDfsDownloadMusicFile) (*mtproto.Upload_File, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &mtproto.Upload_File{Bytes: []byte(in.GetPath())}, nil
}

// TestCdnMusicFiles: the CDN reads a document of the Music section from the
// music directory, learns its size from its row, and is told when it is
// gone.
func TestCdnMusicFiles(t *testing.T) {
	song := &oneMusicFile{DocumentID: 5, Path: "renditions/05/5.m4a", Size: 3 << 20, State: musicfiles.StateReady}
	d := &twoSources{}
	s := &cdnFiles{dfs: d, music: song, media: &fakeMedia{docs: map[int64]*mtproto.Document{
		6: mtproto.MakeTLDocument(&mtproto.Document{Id: 6, Size2_INT64: 2 << 20}).To_Document(),
	}}}
	loc := cdn.Location(cdn.FileKey{Kind: cdn.KindMusic, Id: 5})
	if n, err := s.FileSize(t.Context(), loc); err != nil || n != 3<<20 {
		t.Errorf("size %d, %v", n, err)
	}
	if b, err := s.ReadPart(t.Context(), loc, 0, 1<<20); err != nil || string(b) != song.Path {
		t.Errorf("%q, %v", b, err)
	}
	document := cdn.Location(cdn.FileKey{Kind: cdn.KindDocument, Id: 6})
	if n, err := s.FileSize(t.Context(), document); err != nil || n != 2<<20 {
		t.Errorf("a document: size %d, %v", n, err)
	}
	if b, err := s.ReadPart(t.Context(), document, 0, 1<<20); err != nil || string(b) != "document" {
		t.Errorf("a document: %q, %v", b, err)
	}
	d.err = mtproto.ErrFileReferenceExpired
	if _, err := s.ReadPart(t.Context(), loc, 0, 1<<20); !errors.Is(err, cdn.ErrNoFile) {
		t.Errorf("gone from the disk: %v", err)
	}
	d.err = errors.New("dfs is down")
	if _, err := s.ReadPart(t.Context(), loc, 0, 1<<20); err == nil || errors.Is(err, cdn.ErrNoFile) {
		t.Errorf("dfs down: %v", err)
	}
	song.State = musicfiles.StateEvicted
	if _, err := s.ReadPart(t.Context(), loc, 0, 1<<20); !errors.Is(err, cdn.ErrNoFile) {
		t.Errorf("evicted: %v", err)
	}
}
