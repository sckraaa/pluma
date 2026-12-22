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

// Package musicfiles is what the services share about the audio files of the
// Music section (task 135, ADR 0077 §4): where a file lies in the music
// directory, which documents are such files, and the file_reference that
// lets one user read one of them for a while.
//
// The music service (app/service/music) writes the files and the rows, bff
// checks the requests of upload.getFile, dfs reads the bytes.
package musicfiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/teamgram/proto/mtproto"

	"github.com/zeromicro/go-zero/core/collection"
)

const (
	// RenditionsDir is the directory of the audio files in the music
	// directory.
	RenditionsDir = "renditions"
	// MimeType is the type of every audio file: AAC in MP4 (ADR 0077 §4).
	MimeType = "audio/mp4"
	// Ext is the extension of every audio file.
	Ext = ".m4a"

	// ClipsDir is the directory of the music videos (task 155), H.264 and
	// AAC in MP4, ClipMimeType their type and ClipExt their extension.
	ClipsDir     = "clips"
	ClipMimeType = "video/mp4"
	ClipExt      = ".mp4"

	// shards is into how many directories the files are spread.
	shards = 256
)

// Path is the path of the file of a document in the music directory, with
// slashes: renditions/<shard>/<document id>.m4a.
func Path(documentID int64) string { return pathOf(RenditionsDir, Ext, documentID) }

// ClipPath is Path of a music video.
func ClipPath(documentID int64) string { return pathOf(ClipsDir, ClipExt, documentID) }

func pathOf(dir, ext string, documentID int64) string {
	return fmt.Sprintf("%s/%02x/%d%s", dir, uint64(documentID)%shards, documentID, ext)
}

// DocumentOf is the document of a file name Path makes, false for another
// name.
func DocumentOf(name string) (int64, bool) { return documentOf(name, Ext) }

// ClipOf is DocumentOf of a music video.
func ClipOf(name string) (int64, bool) { return documentOf(name, ClipExt) }

func documentOf(name, ext string) (int64, bool) {
	digits, ok := strings.CutSuffix(name, ext)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(digits, 10, 64)
	return id, err == nil && id > 0
}

// The states of music_renditions.
const (
	// StateReady is a file in the cache.
	StateReady = 1
	// StateEvicted is a file that left the cache; its row is kept for a
	// while so that a request of the old document is told to ask again.
	StateEvicted = 2
)

// File is a document of the Music section: a row of music_renditions.
type File struct {
	DocumentID int64
	AccessHash int64
	// TrackID is the track the file is of.
	TrackID int64
	Path    string
	Size    int64
	State   int8
	// CoverPhotoID is the photo of the cover, whose sizes are the
	// thumbnails of the document; 0 without one.
	CoverPhotoID int64
}

// Ready reports whether the file is in the cache.
func (f *File) Ready() bool { return f.State == StateReady }

// CoverLocation is the location of a size of the cover, which is what a
// thumbnail of the document is; nil without a cover.
func (f *File) CoverLocation(thumb string) *mtproto.InputFileLocation {
	if f.CoverPhotoID == 0 {
		return nil
	}
	return mtproto.MakeTLInputPhotoFileLocation(&mtproto.InputFileLocation{
		Id: f.CoverPhotoID,
		// The high half of an access hash names the type of the file in
		// the answer (dfs.downloadFile).
		AccessHash:    int64(mtproto.CRC32_storage_fileJpeg) << 32,
		FileReference: []byte{},
		ThumbSize:     thumb,
	}).To_InputFileLocation()
}

const (
	// cacheTTL is how long the store remembers what a document is; an
	// eviction shows after it at the latest, and until then the read of the
	// file itself fails.
	cacheTTL = 10 * time.Second
	// otherTTL is how long it remembers that a document is not of the
	// Music section, which never changes: the row of one is written before
	// any client learns its id.
	otherTTL = 30 * time.Minute
	// cacheSize bounds each of the two memories.
	cacheSize = 20000
)

// Store reads the documents of the Music section. It is safe for concurrent
// use.
type Store struct {
	db     *sql.DB
	files  *collection.Cache
	others *collection.Cache
}

// NewStore returns the store over db, the database of music_renditions.
func NewStore(db *sql.DB) (*Store, error) {
	files, err := collection.NewCache(cacheTTL, collection.WithLimit(cacheSize), collection.WithName("music_files"))
	if err != nil {
		return nil, fmt.Errorf("musicfiles: %w", err)
	}
	others, err := collection.NewCache(otherTTL, collection.WithLimit(cacheSize), collection.WithName("other_files"))
	if err != nil {
		return nil, fmt.Errorf("musicfiles: %w", err)
	}
	return &Store{db: db, files: files, others: others}, nil
}

// File returns the document of the Music section of id; nil for any other
// document.
func (s *Store) File(ctx context.Context, id int64) (*File, error) {
	key := strconv.FormatInt(id, 10)
	if v, ok := s.files.Get(key); ok {
		return v.(*File), nil
	}
	if _, ok := s.others.Get(key); ok {
		return nil, nil
	}
	f := &File{DocumentID: id}
	err := s.db.QueryRowContext(ctx,
		"SELECT access_hash, track_id, path, size, state, cover_photo_id FROM music_renditions WHERE document_id = ?", id).
		Scan(&f.AccessHash, &f.TrackID, &f.Path, &f.Size, &f.State, &f.CoverPhotoID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		s.others.Set(key, struct{}{})
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("musicfiles: document %d: %w", id, err)
	}
	s.files.Set(key, f)
	return f, nil
}

// TrackOfDocument returns the track the document of id is a file of, 0 for
// any other document (musicmedia.Copies). A file that left the cache is told
// too, as long as its row is kept (renditions, keepEvicted).
func (s *Store) TrackOfDocument(ctx context.Context, id int64) (int64, error) {
	f, err := s.File(ctx, id)
	if err != nil || f == nil {
		return 0, err
	}
	return f.TrackID, nil
}
