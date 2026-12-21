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
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"
	"github.com/teamgram/teamgram-server/pkg/layercompat"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/zeromicro/go-zero/core/collection"
)

// MusicStore tells the documents of the Music section from the others
// (musicfiles.Store).
type MusicStore interface {
	// File returns the document of the Music section of id, nil for any
	// other document.
	File(ctx context.Context, id int64) (*musicfiles.File, error)
}

// MusicFiles checks the requests of upload.getFile for the documents of the
// Music section (task 135, ADR 0077 §4). The id of such a document, even
// with its access hash, does not give its file: plumaMusic.getTrackFile does,
// by a file_reference of the user who asked.
type MusicFiles struct {
	Store MusicStore
	key   *musicfiles.Key
	caps  *musicCaps
	now   func() time.Time
}

// newMusicFiles returns the check over the database db.
func newMusicFiles(secret string, db *sql.DB, auth authStates) (*MusicFiles, error) {
	key, err := musicfiles.NewKey(secret)
	if err != nil {
		return nil, err
	}
	store, err := musicfiles.NewStore(db)
	if err != nil {
		return nil, err
	}
	return NewMusicFiles(key, store, auth)
}

// NewMusicFiles returns the check of the documents of store by key; without
// a key every one of them is refused.
func NewMusicFiles(key *musicfiles.Key, store MusicStore, auth authStates) (*MusicFiles, error) {
	caps, err := newMusicCaps(auth)
	if err != nil {
		return nil, err
	}
	return &MusicFiles{Store: store, key: key, caps: caps, now: time.Now}, nil
}

// Allow checks that the caller of md may read the file f by loc: a client of
// the Music section, the access hash of the document, and a file_reference
// made for this user and this document that is still in force. A file that
// left the cache answers as a reference that ran out: either way the client
// asks plumaMusic.getTrackFile again. All the clients take FILE_REFERENCE_* so
// (Android FileRefController.java:2348-2358, tdesktop
// storage/download_manager_mtproto.cpp:1010-1024, iOS
// Network/MultipartFetch.swift:356).
func (m *MusicFiles) Allow(ctx context.Context, md *metadata.RpcMetadata, loc *mtproto.InputFileLocation, f *musicfiles.File) error {
	music, err := m.caps.music(ctx, md.GetPermAuthKeyId())
	if err != nil {
		return err
	}
	if !music || loc.GetAccessHash() != f.AccessHash {
		return mtproto.ErrFileIdInvalid
	}
	if m.key == nil || !f.Ready() || m.key.Check(loc.GetFileReference(), md.GetUserId(), f.DocumentID, m.now()) != nil {
		return mtproto.ErrFileReferenceExpired
	}
	return nil
}

// musicCaps tells the clients of the Music section by the initConnection
// params stored for their permanent auth key (layercompat.CapsFromParams),
// as cdnCaps tells those of the CDN. Only a yes is remembered: a client that
// was updated a moment ago must not wait for a no to be forgotten.
type musicCaps struct {
	auth  authStates
	cache *collection.Cache
}

func newMusicCaps(auth authStates) (*musicCaps, error) {
	cache, err := collection.NewCache(capsTTL, collection.WithLimit(capsKeys), collection.WithName("music_caps"))
	if err != nil {
		return nil, err
	}
	return &musicCaps{auth: auth, cache: cache}, nil
}

func (c *musicCaps) music(ctx context.Context, permAuthKeyID int64) (bool, error) {
	key := strconv.FormatInt(permAuthKeyID, 10)
	if _, ok := c.cache.Get(key); ok {
		return true, nil
	}
	data, err := c.auth.AuthsessionGetAuthStateData(ctx, &authsession.TLAuthsessionGetAuthStateData{AuthKeyId: permAuthKeyID})
	if err != nil {
		return false, fmt.Errorf("authsession.getAuthStateData: %w", err)
	}
	if layercompat.CapsFromParams(data.GetClient().GetParams()).Music < 1 {
		return false, nil
	}
	c.cache.Set(key, struct{}{})
	return true, nil
}
