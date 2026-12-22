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
	"fmt"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/cdn"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
	"github.com/teamgram/teamgram-server/pkg/secretchat"

	"github.com/zeromicro/go-zero/core/logx"
)

// The sources of the CDN at home (task 102): the sizes of the files from
// media and the secret chats' table, their bytes from dfs.

// mediaSource is what cdnFiles asks media.
type mediaSource interface {
	MediaGetDocument(ctx context.Context, in *media.TLMediaGetDocument) (*mtproto.Document, error)
	MediaGetPhoto(ctx context.Context, in *media.TLMediaGetPhoto) (*mtproto.Photo, error)
}

// encryptedFiles is what cdnFiles asks the secret chats' table.
type encryptedFiles interface {
	File(ctx context.Context, id int64) (*secretchat.File, error)
}

// dfsSource is what cdnFiles asks dfs.
type dfsSource interface {
	DfsDownloadFile(ctx context.Context, in *dfs.TLDfsDownloadFile) (*mtproto.Upload_File, error)
	DfsDownloadMusicFile(ctx context.Context, in *dfs.TLDfsDownloadMusicFile) (*mtproto.Upload_File, error)
}

// cdnFiles is the cdn.Sizer and cdn.FileReader of files.
type cdnFiles struct {
	media     mediaSource
	encrypted encryptedFiles
	dfs       dfsSource
	// music tells the documents of the Music section, which dfs reads from
	// its music directory (task 135); nil: there are none.
	music MusicStore
}

var (
	_ cdn.Sizer      = (*cdnFiles)(nil)
	_ cdn.FileReader = (*cdnFiles)(nil)
)

// FileSize returns the size of a document, of one size of a photo, or of a
// secret chat file.
func (s *cdnFiles) FileSize(ctx context.Context, loc *mtproto.InputFileLocation) (int64, error) {
	switch loc.GetPredicateName() {
	case mtproto.Predicate_inputDocumentFileLocation:
		music, unknown := s.musicFile(ctx, loc)
		if music != nil {
			return music.Size, nil
		}
		doc, err := s.media.MediaGetDocument(ctx, &media.TLMediaGetDocument{Id: loc.GetId()})
		if err != nil {
			return 0, fmt.Errorf("media.getDocument: %w", err)
		}
		if doc == nil || doc.GetPredicateName() != mtproto.Predicate_document {
			if unknown != nil {
				return 0, unknown // it may be music
			}
			return 0, cdn.ErrNoFile
		}
		return doc.GetSize2_INT64(), nil
	case mtproto.Predicate_inputPhotoFileLocation:
		photo, err := s.media.MediaGetPhoto(ctx, &media.TLMediaGetPhoto{PhotoId: loc.GetId()})
		if err != nil {
			return 0, fmt.Errorf("media.getPhoto: %w", err)
		}
		if photo == nil || photo.GetPredicateName() != mtproto.Predicate_photo {
			return 0, cdn.ErrNoFile
		}
		return photoSize(photo, loc.GetThumbSize())
	case mtproto.Predicate_inputEncryptedFileLocation:
		f, err := s.encrypted.File(ctx, loc.GetId())
		if err != nil {
			return 0, fmt.Errorf("encrypted file: %w", err)
		}
		if f == nil {
			return 0, cdn.ErrNoFile
		}
		return f.Size, nil
	}
	return 0, cdn.ErrNoFile
}

// photoSize is the size of the file of one size of photo: the bytes of a
// photoSize or videoSize, the last (full) one of a photoSizeProgressive
// (core.telegram.org/api/files#progressive-jpegs). The sizes with their
// bytes inline (stripped, cached, path) have no file.
func photoSize(photo *mtproto.Photo, thumb string) (int64, error) {
	for _, sz := range photo.GetSizes() {
		if sz.GetType() != thumb {
			continue
		}
		switch sz.GetPredicateName() {
		case mtproto.Predicate_photoSize:
			return int64(sz.GetSize2()), nil
		case mtproto.Predicate_photoSizeProgressive:
			if n := len(sz.GetSizes()); n > 0 {
				return int64(sz.GetSizes()[n-1]), nil
			}
			return int64(sz.GetSize2()), nil
		}
	}
	for _, sz := range photo.GetVideoSizes() {
		if sz.GetType() == thumb && sz.GetPredicateName() == mtproto.Predicate_videoSize {
			return int64(sz.GetSize2()), nil
		}
	}
	return 0, cdn.ErrNoFile
}

// ReadPart reads a part of a file from dfs, as upload.getFile does.
func (s *cdnFiles) ReadPart(ctx context.Context, loc *mtproto.InputFileLocation, offset int64, limit int32) ([]byte, error) {
	// One that could not be looked up is read as any document: dfs has no
	// file under the id of a music document, and the caller tries again
	// after a part without bytes.
	if music, _ := s.musicFile(ctx, loc); music != nil {
		return s.readMusic(ctx, music, offset, limit)
	}
	f, err := s.dfs.DfsDownloadFile(ctx, &dfs.TLDfsDownloadFile{Location: loc, Offset: offset, Limit: limit})
	if err != nil {
		return nil, err
	}
	return f.GetBytes(), nil
}

// musicFile returns the document of the Music section loc names, nil for
// any other file. An error, which is logged here, says that it is not known
// whether the document is of the section: the ordinary files must not fail
// with the music tables (as in getMusicFile of the core).
func (s *cdnFiles) musicFile(ctx context.Context, loc *mtproto.InputFileLocation) (*musicfiles.File, error) {
	if s.music == nil || loc.GetPredicateName() != mtproto.Predicate_inputDocumentFileLocation {
		return nil, nil
	}
	f, err := s.music.File(ctx, loc.GetId())
	if err != nil {
		logx.WithContext(ctx).Errorf("cdn: %v", err)
		return nil, err
	}
	return f, nil
}

// readMusic reads a part of an audio file; cdn.ErrNoFile once it left the
// cache of the music service.
func (s *cdnFiles) readMusic(ctx context.Context, m *musicfiles.File, offset int64, limit int32) ([]byte, error) {
	if !m.Ready() {
		return nil, cdn.ErrNoFile
	}
	f, err := s.dfs.DfsDownloadMusicFile(ctx, &dfs.TLDfsDownloadMusicFile{Path: m.Path, Size: m.Size, Offset: offset, Limit: limit})
	if mtproto.StatusErrEqual(err, mtproto.ErrFileReferenceExpired) {
		return nil, cdn.ErrNoFile
	}
	if err != nil {
		return nil, err
	}
	return f.GetBytes(), nil
}
