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
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/app/service/dfs/internal/model"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
)

// DfsDownloadMusicFile
// dfs.downloadMusicFile path:string size:long offset:long limit:int = upload.File;
//
// pluma: reads a part of an audio file of the Music section from the music
// directory (task 135, ADR 0077 §4), a cache of whole files the music
// service keeps. The object storage is not asked and nothing is copied into
// it.
//
// Unlike dfs.downloadFile, which answers a file it cannot read with no
// bytes, a file that is not there or is not the one registered is an error,
// FILE_REFERENCE_EXPIRED: files leave the cache, and the client then asks
// plumaMusic.getTrackFile for the track's file again. Only an offset at the
// end of a file that is whole is answered with no bytes.
func (c *DfsCore) DfsDownloadMusicFile(in *dfs.TLDfsDownloadMusicFile) (*mtproto.Upload_File, error) {
	if in.GetLimit() <= 0 || in.GetLimit() > 1<<20 || in.GetOffset() < 0 || in.GetSize() <= 0 {
		c.Logger.Errorf("dfs.downloadMusicFile - size %d, offset %d, limit %d", in.GetSize(), in.GetOffset(), in.GetLimit())
		return nil, mtproto.ErrLimitInvalid
	}
	b, err := readMusicFile(c.svcCtx.Config.Music.Dir, in.GetPath(), in.GetSize(), in.GetOffset(), in.GetLimit())
	if err != nil {
		c.Logger.Errorf("dfs.downloadMusicFile - %v", err)
		return nil, mtproto.ErrFileReferenceExpired
	}
	// As an uploaded m4a or mp4 is answered (GetStorageFileTypeConstructor).
	storage := int32(mtproto.CRC32_storage_filePartial)
	if strings.HasSuffix(in.GetPath(), musicfiles.ClipExt) {
		storage = int32(mtproto.CRC32_storage_fileMp4)
	}
	return mtproto.MakeTLUploadFile(&mtproto.Upload_File{
		Type:  model.MakeStorageFileType(storage),
		Mtime: int32(time.Now().Unix()),
		Bytes: b,
	}).To_Upload_File(), nil
}

// readMusicFile reads at most limit bytes from offset of the file of path in
// dir, which must have size bytes. The path never leaves dir, whatever it
// or a link in it says.
func readMusicFile(dir, path string, size, offset int64, limit int32) ([]byte, error) {
	if dir == "" {
		return nil, fmt.Errorf("no music directory (Music.Dir)")
	}
	f, err := os.OpenInRoot(dir, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() != size {
		return nil, fmt.Errorf("a file of %d bytes, %d registered", fi.Size(), size)
	}
	if offset >= size {
		return []byte{}, nil
	}
	b := make([]byte, min(int64(limit), size-offset))
	if _, err := f.ReadAt(b, offset); err != nil && err != io.EOF {
		return nil, err
	}
	return b, nil
}
