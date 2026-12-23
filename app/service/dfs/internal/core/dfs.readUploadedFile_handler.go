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
	"errors"
	"io"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/app/service/dfs/internal/model"
)

// DfsReadUploadedFile
// dfs.readUploadedFile creator:long file:InputFile offset:long limit:int = upload.File;
//
// pluma: a part of a file a client uploaded for the server to read, a list of
// another music service (task 157). Nothing is stored.
func (c *DfsCore) DfsReadUploadedFile(in *dfs.TLDfsReadUploadedFile) (*mtproto.Upload_File, error) {
	file := in.GetFile()
	if file == nil || in.GetOffset() < 0 || in.GetLimit() <= 0 || in.GetLimit() > 1<<20 {
		return nil, mtproto.ErrLimitInvalid
	}
	if err := model.CheckFileParts(file.GetParts()); err != nil {
		return nil, err
	}
	r, err := c.svcCtx.Dao.OpenFile(c.ctx, in.GetCreator(), file.GetId_INT64(), file.GetParts())
	if err != nil {
		c.Logger.Errorf("dfs.readUploadedFile - open the file: %v", err)
		return nil, err
	}
	b := make([]byte, max(0, min(int64(in.GetLimit()), r.Size()-in.GetOffset())))
	if n, err := r.ReadAt(b, in.GetOffset()); len(b) > 0 && n < len(b) {
		c.Logger.Errorf("dfs.readUploadedFile - read the file: %v", errors.Join(err, io.ErrUnexpectedEOF))
		return nil, mtproto.ErrInternalServerError
	}
	return mtproto.MakeTLUploadFile(&mtproto.Upload_File{
		Type:  model.MakeStorageFileType(int32(mtproto.CRC32_storage_filePartial)),
		Bytes: b,
	}).To_Upload_File(), nil
}
