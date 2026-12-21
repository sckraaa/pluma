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
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/pkg/cdn"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
)

// getMusicFile answers upload.getFile for a document of the Music section
// (task 135, ADR 0077 §4); false for any other document, which it leaves
// alone.
func (c *FilesCore) getMusicFile(in *mtproto.TLUploadGetFile, offset int64) (*mtproto.Upload_File, bool, error) {
	music := c.svcCtx.MusicFiles
	if music == nil {
		return nil, false, nil
	}
	loc := in.GetLocation()
	// The file_reference of an ordinary document is empty: one of the
	// Music section says what the document was, known here or not.
	marked := musicfiles.IsReference(loc.GetFileReference())
	f, err := music.Store.File(c.ctx, loc.GetId())
	switch {
	case err != nil && !marked:
		// Not known to be music: served as any document. dfs has no file
		// of a music document under its id, so nothing is given away.
		c.Logger.Errorf("upload.getFile - %v", err)
		return nil, false, nil
	case err != nil:
		c.Logger.Errorf("upload.getFile - %v", err)
		return nil, true, mtproto.ErrInternalServerError
	case f == nil && marked:
		// Out of the cache for so long that its row is gone too.
		return nil, true, mtproto.ErrFileReferenceExpired
	case f == nil:
		return nil, false, nil
	}
	if err := music.Allow(c.ctx, c.MD, loc, f); err != nil {
		if mtproto.StatusErrEqual(err, mtproto.ErrFileIdInvalid) || mtproto.StatusErrEqual(err, mtproto.ErrFileReferenceExpired) {
			c.Logger.Infof("upload.getFile - music document %d: %v", f.DocumentID, err)
			return nil, true, err
		}
		c.Logger.Errorf("upload.getFile - music document %d: %v", f.DocumentID, err)
		return nil, true, mtproto.ErrInternalServerError
	}

	if thumb := loc.GetThumbSize(); thumb != "" {
		cover := f.CoverLocation(thumb)
		if cover == nil {
			return nil, true, mtproto.ErrLocationInvalid
		}
		r, err := c.svcCtx.Dao.DfsClient.DfsDownloadFile(c.ctx, &dfs.TLDfsDownloadFile{Location: cover, Offset: offset, Limit: in.GetLimit()})
		if err != nil {
			c.Logger.Errorf("upload.getFile - the cover of music document %d: %v", f.DocumentID, err)
		}
		return r, true, err
	}

	if c.svcCtx.CDN != nil {
		if cdn.Wants(in) {
			redirect, _ := c.svcCtx.CDN.RedirectMusic(c.ctx, c.MD.GetPermAuthKeyId(), c.MD.GetUserId(), c.MD.GetClientAddr(), f.DocumentID, offset)
			if redirect != nil {
				return redirect, true, nil
			}
		} else if !in.GetCdnSupported() && c.MD.GetTakeout().GetId() == 0 {
			c.svcCtx.CDN.ServedHomeMusic(c.MD.GetPermAuthKeyId(), f.DocumentID)
		}
	}
	r, err := c.svcCtx.Dao.DfsClient.DfsDownloadMusicFile(c.ctx, &dfs.TLDfsDownloadMusicFile{Path: f.Path, Size: f.Size, Offset: offset, Limit: in.GetLimit()})
	if err != nil {
		c.Logger.Errorf("upload.getFile - music document %d: %v", f.DocumentID, err)
	}
	return r, true, err
}
