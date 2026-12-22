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
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/app/service/dfs/internal/config"
	"github.com/teamgram/teamgram-server/app/service/dfs/internal/svc"
)

// TestDownloadMusicFile: parts of a file of the Music section come from the
// music directory, and a file that is missing, cut short or outside of it is
// an error, never an empty answer.
func TestDownloadMusicFile(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "music")
	if err := os.MkdirAll(filepath.Join(dir, "renditions", "07"), 0o750); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 1<<20+5000)
	for i := range data {
		data[i] = byte(i * 7)
	}
	size := int64(len(data))
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("renditions/07/7.m4a", data)
	write("renditions/07/8.m4a", data[:size-1])
	if err := os.WriteFile(filepath.Join(top, "secret"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../../secret", filepath.Join(dir, "renditions", "07", "9.m4a")); err != nil {
		t.Fatal(err)
	}

	core := func(dir string) *DfsCore {
		return New(t.Context(), &svc.ServiceContext{Config: config.Config{Music: config.MusicConf{Dir: dir}}})
	}
	const path = "renditions/07/7.m4a"
	for _, c := range []struct {
		name         string
		dir, path    string
		size, offset int64
		limit        int32
		want         []byte
		err          error
	}{
		{"the first part", dir, path, size, 0, 1 << 20, data[:1<<20], nil},
		{"a part in the middle", dir, path, size, 4096, 4096, data[4096:8192], nil},
		{"the last part", dir, path, size, 1 << 20, 1 << 20, data[1<<20:], nil},
		{"past the end", dir, path, size, 2 << 20, 4096, nil, nil},
		{"evicted", dir, "renditions/07/70.m4a", size, 0, 4096, nil, mtproto.ErrFileReferenceExpired},
		{"cut short", dir, "renditions/07/8.m4a", size, 0, 4096, nil, mtproto.ErrFileReferenceExpired},
		{"a directory", dir, "renditions/07", size, 0, 4096, nil, mtproto.ErrFileReferenceExpired},
		{"outside", dir, "../secret", size, 0, 4096, nil, mtproto.ErrFileReferenceExpired},
		{"a link outside", dir, "renditions/07/9.m4a", size, 0, 4096, nil, mtproto.ErrFileReferenceExpired},
		{"absolute", dir, filepath.Join(top, "secret"), size, 0, 4096, nil, mtproto.ErrFileReferenceExpired},
		{"no directory", "", path, size, 0, 4096, nil, mtproto.ErrFileReferenceExpired},
		{"too much at once", dir, path, size, 0, 1<<20 + 1, nil, mtproto.ErrLimitInvalid},
		{"a negative offset", dir, path, size, -1, 4096, nil, mtproto.ErrLimitInvalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := core(c.dir).DfsDownloadMusicFile(&dfs.TLDfsDownloadMusicFile{Path: c.path, Size: c.size, Offset: c.offset, Limit: c.limit})
			if !errors.Is(err, c.err) {
				t.Fatalf("error %v, want %v", err, c.err)
			}
			if err == nil && !bytes.Equal(f.GetBytes(), c.want) {
				t.Fatalf("%d bytes, want %d", len(f.GetBytes()), len(c.want))
			}
			if err == nil && f.GetType().GetPredicateName() != mtproto.Predicate_storage_filePartial {
				t.Errorf("the type of a sound: %v", f.GetType())
			}
		})
	}

	// A music video is answered as an uploaded mp4 is.
	if err := os.MkdirAll(filepath.Join(dir, "clips", "07"), 0o750); err != nil {
		t.Fatal(err)
	}
	write("clips/07/7.mp4", data)
	f, err := core(dir).DfsDownloadMusicFile(&dfs.TLDfsDownloadMusicFile{Path: "clips/07/7.mp4", Size: size, Offset: 4096, Limit: 4096})
	if err != nil || !bytes.Equal(f.GetBytes(), data[4096:8192]) || f.GetType().GetPredicateName() != mtproto.Predicate_storage_fileMp4 {
		t.Errorf("a video: %v, %v", f.GetType(), err)
	}
}
