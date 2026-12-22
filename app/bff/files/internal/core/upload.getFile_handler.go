// Copyright 2022 Teamgram Authors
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
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package core

import (
	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/pkg/cdn"
)

// UploadGetFile
// upload.getFile#b15a9afc flags:# precise:flags.0?true cdn_supported:flags.1?true location:InputFileLocation offset:int limit:int = upload.File;
func (c *FilesCore) UploadGetFile(in *mtproto.TLUploadGetFile) (*mtproto.Upload_File, error) {
	var (
		location = in.GetLocation()
		offset   = in.GetOffset_INT64()
		limit    = in.GetLimit()
	)

	if offset == 0 {
		offset = int64(in.GetOffset_INT32())
	}
	if err := checkFileRange(offset, limit, in.GetPrecise()); err != nil {
		c.Logger.Errorf("upload.getFile - offset %d, limit %d, precise %v: %v", offset, limit, in.GetPrecise(), err)
		return nil, err
	}

	switch location.GetPredicateName() {
	case mtproto.Predicate_inputFileLocation:
		// inputFileLocation#dfdaabe1
		//	volume_id:long
		//	local_id:int
		//	secret:long
		//	file_reference:bytes = InputFileLocation;

		err := mtproto.ErrInputRequestInvalid
		c.Logger.Errorf("upload.getFile - error: %v inputFileLocation", err)
		return nil, err
	case mtproto.Predicate_inputEncryptedFileLocation:
		// inputEncryptedFileLocation#f5235d55
		//	id:long
		//	access_hash:long = InputFileLocation;
		ok, err := c.svcCtx.Dao.SecretChats.CheckFile(c.ctx, location.GetId(), location.GetAccessHash())
		if err != nil {
			c.Logger.Errorf("upload.getFile - encrypted file: %v", err)
			return nil, mtproto.ErrInternalServerError
		}
		if !ok {
			return nil, mtproto.ErrFileIdInvalid
		}

	case mtproto.Predicate_inputDocumentFileLocation:
		// inputDocumentFileLocation#bad07584
		//	id:long
		//	access_hash:long
		//	file_reference:bytes
		//	thumb_size:string = InputFileLocation;
		//
		if r, music, err := c.getMusicFile(in, offset); music {
			return r, err
		}
	case mtproto.Predicate_inputSecureFileLocation:
		// inputSecureFileLocation#cbc7ee28
		//	id:long
		//	access_hash:long = InputFileLocation;
		//
	case mtproto.Predicate_inputTakeoutFileLocation:
		// inputTakeoutFileLocation#29be5899 = InputFileLocation;
		//
	case mtproto.Predicate_inputPhotoFileLocation:
		// inputPhotoFileLocation#40181ffe
		//	id:long
		//	access_hash:long
		//	file_reference:bytes
		//	thumb_size:string = InputFileLocation;
		//
	case mtproto.Predicate_inputPeerPhotoFileLocation:
		// inputPeerPhotoFileLocation#37257e99 flags:#
		//	big:flags.0?true
		//	peer:InputPeer
		//	photo_id:long = InputFileLocation;
		//
	case mtproto.Predicate_inputStickerSetThumb:
		// inputStickerSetThumb#9d84f3db
		//	stickerset:InputStickerSet
		//	thumb_version:int = InputFileLocation;
		if c.svcCtx.Plugin1 != nil {
			location2, err := c.svcCtx.Plugin1.GetStickerSetThumbFileLocation(c.ctx,
				c.MD.UserId,
				location.GetStickerset(),
				location.GetThumbVersion())
			if err != nil {
				c.Logger.Errorf("upload.getFile - error: %v inputFileLocation", err)
				return nil, mtproto.ErrStickerIdInvalid
			}
			location = location2
		} else {
			c.Logger.Errorf("upload.getFile blocked, License key from https://teamgram.net required to unlock enterprise features.")
			return nil, mtproto.ErrEnterpriseIsBlocked
		}
	case mtproto.Predicate_inputGroupCallStream:
		// inputGroupCallStream#bba51639
		//	call:InputGroupCall
		//	time_ms:long
		//	scale:int = InputFileLocation;
		//
		if c.svcCtx.Plugin2 != nil {
			uploadFile, err := c.svcCtx.Plugin2.GetGroupCallStreamFile(
				c.ctx,
				c.MD.UserId,
				in.GetLocation())
			if err != nil {
				c.Logger.Errorf("upload.getFile - error: %v inputFileLocation", err)
				return nil, err
			}
			return uploadFile, nil
		}
	default:
		c.Logger.Errorf("upload.getFile - error: invalid location")
		return nil, mtproto.ErrLocationInvalid
	}

	// Whoever knows the id of a document or a photo gets it, by any
	// access_hash: counted here, to be refused later (task 162).
	c.svcCtx.Access.Look(c.ctx, c.MD.GetLangpack(), location, offset)

	// A large file prepared for the origin is redirected to an HTTPS
	// delivery when the client sent pluma_cdn (task 107, ADR 0071); any
	// other is served from home, and queued for its preparation if it may
	// go through the CDN. A request without cdn_supported may be a patched
	// client falling back from the delivery, which its key then avoids;
	// one under invokeWithTakeout is a data export, which never asks for
	// the CDN (tdesktop export/export_api_wrap.cpp:760-766 sends flags 0).
	// The delivery is picked by the country of the client's address (task
	// 109): delivery 202 of the Russian node for a client from Russia.
	if c.svcCtx.CDN != nil {
		if cdn.Wants(in) {
			if redirect, _ := c.svcCtx.CDN.Redirect(c.ctx, c.MD.GetPermAuthKeyId(), c.MD.GetClientAddr(), location, offset); redirect != nil {
				return redirect, nil
			}
		} else if !in.GetCdnSupported() && c.MD.GetTakeout().GetId() == 0 {
			c.svcCtx.CDN.ServedHome(c.MD.GetPermAuthKeyId(), location)
		}
	}

	uploadFile, err := c.svcCtx.Dao.DfsClient.DfsDownloadFile(c.ctx, &dfs.TLDfsDownloadFile{
		Location: location,
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		c.Logger.Errorf("upload.getFile - error: %v", err.Error())
		// err = mtproto.ErrOffsetInvalid
		return nil, err
	}
	if uploadFile.GetType().GetPredicateName() == mtproto.Predicate_storage_fileUnknown {
		uploadFile.Type.PredicateName = mtproto.Predicate_storage_filePartial
	}

	return uploadFile, nil
}

// checkFileRange applies the rules of upload.getFile
// (core.telegram.org/api/files, task 057): without precise, offset and
// limit are divisible by 4 KB and 1 MB by limit; with it, both are divisible
// by 1 KB and limit is at most 1 MB; either way the range stays within one
// 1 MB chunk. dfs allocates limit bytes for the answer: without these
// checks a client could make it take 2 GB at once.
func checkFileRange(offset int64, limit int32, precise bool) error {
	const chunk = 1 << 20
	switch {
	case limit <= 0, limit > chunk:
		return mtproto.ErrLimitInvalid
	case offset < 0:
		return mtproto.ErrOffsetInvalid
	}
	if precise {
		if offset%1024 != 0 {
			return mtproto.ErrOffsetInvalid
		}
		if limit%1024 != 0 {
			return mtproto.ErrLimitInvalid
		}
	} else {
		if offset%4096 != 0 {
			return mtproto.ErrOffsetInvalid
		}
		if limit%4096 != 0 || chunk%limit != 0 {
			return mtproto.ErrLimitInvalid
		}
	}
	if offset/chunk != (offset+int64(limit)-1)/chunk {
		return mtproto.ErrLimitInvalid
	}
	return nil
}
