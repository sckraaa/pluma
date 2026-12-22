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
	"context"
	"errors"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/bff/files/internal/svc"
	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"
	"github.com/teamgram/teamgram-server/app/service/dfs/dfs"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/zeromicro/go-zero/core/jsonx"
)

// musicStore is a svc.MusicStore in memory; err fails every read.
type musicStore struct {
	files map[int64]*musicfiles.File
	err   error
}

func (s *musicStore) File(_ context.Context, id int64) (*musicfiles.File, error) {
	return s.files[id], s.err
}

// musicAuth gives the initConnection params of each key: the keys of it
// declared pluma_music.
type musicAuth struct {
	keys map[int64]bool
	err  error
}

func (a *musicAuth) AuthsessionGetAuthStateData(_ context.Context, in *authsession.TLAuthsessionGetAuthStateData) (*authsession.AuthKeyStateData, error) {
	if a.err != nil {
		return nil, a.err
	}
	params := ""
	if a.keys[in.GetAuthKeyId()] {
		var err error
		if params, err = jsonx.MarshalToString(mtproto.MakeTLJsonObject(&mtproto.JSONValue{Value_VECTORJSONOBJECTVALUE: []*mtproto.JSONObjectValue{
			mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{
				Key:   "pluma_music",
				Value: mtproto.MakeTLJsonNumber(&mtproto.JSONValue{Value_FLOAT64: 1}).To_JSONValue(),
			}).To_JSONObjectValue(),
		}}).To_JSONValue()); err != nil {
			return nil, err
		}
	}
	return authsession.MakeTLAuthKeyStateData(&authsession.AuthKeyStateData{
		Client: authsession.MakeTLClientSession(&authsession.ClientSession{Params: params}).To_ClientSession(),
	}).To_AuthKeyStateData(), nil
}

// musicDfs records what dfs is asked for.
type musicDfs struct {
	fakeDfs
	music    *dfs.TLDfsDownloadMusicFile
	ordinary *mtproto.InputFileLocation
	err      error
}

func (d *musicDfs) DfsDownloadMusicFile(_ context.Context, in *dfs.TLDfsDownloadMusicFile) (*mtproto.Upload_File, error) {
	d.music = in
	if d.err != nil {
		return nil, d.err
	}
	return mtproto.MakeTLUploadFile(&mtproto.Upload_File{
		Type:  mtproto.MakeTLStorageFilePartial(nil).To_Storage_FileType(),
		Bytes: []byte("sound"),
	}).To_Upload_File(), nil
}

func (d *musicDfs) DfsDownloadFile(ctx context.Context, in *dfs.TLDfsDownloadFile) (*mtproto.Upload_File, error) {
	d.ordinary = in.GetLocation()
	return d.fakeDfs.DfsDownloadFile(ctx, in)
}

const (
	musicUser  = int64(7) // of cdnCore
	musicDoc   = int64(1<<60 + 5)
	musicHash  = int64(0x0102030405060708)
	musicOther = int64(0x7e57_0000_0000_0099) // a key without pluma_music
)

type musicEnv struct {
	t     *testing.T
	key   *musicfiles.Key
	store *musicStore
	auth  *musicAuth
	dfs   *musicDfs
	core  *FilesCore
}

func newMusicEnv(t *testing.T) *musicEnv {
	t.Helper()
	key, err := musicfiles.NewKey(randomHex(t, 32))
	if err != nil {
		t.Fatal(err)
	}
	e := &musicEnv{
		t:   t,
		key: key,
		store: &musicStore{files: map[int64]*musicfiles.File{musicDoc: {
			DocumentID: musicDoc, AccessHash: musicHash, Path: musicfiles.Path(musicDoc), Size: 5 << 20, State: musicfiles.StateReady, CoverPhotoID: 99,
		}}},
		auth: &musicAuth{keys: map[int64]bool{cdnTestKey: true}},
		dfs:  &musicDfs{},
	}
	e.core = cdnCore(nil, nil)
	e.core.svcCtx.Dao.DfsClient = e.dfs
	if e.core.svcCtx.MusicFiles, err = svc.NewMusicFiles(key, e.store, e.auth); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *musicEnv) reference(user, document int64) []byte {
	return e.key.Reference(user, document, time.Now())
}

func (e *musicEnv) get(id, hash int64, ref []byte, thumb string) (*mtproto.Upload_File, error) {
	return e.core.UploadGetFile(&mtproto.TLUploadGetFile{
		Location: mtproto.MakeTLInputDocumentFileLocation(&mtproto.InputFileLocation{Id: id, AccessHash: hash, FileReference: ref, ThumbSize: thumb}).To_InputFileLocation(),
		Limit:    4096, Offset_INT64: 8192,
	})
}

// TestMusicFileAccess: a document of the Music section is read by the
// user its file_reference was made for, from a client that knows the
// section, and by nobody who merely knows its id.
func TestMusicFileAccess(t *testing.T) {
	expired := func(e *musicEnv) []byte {
		return e.key.Reference(musicUser, musicDoc, time.Now().Add(-musicfiles.ReferenceTTL-time.Second))
	}
	for _, c := range []struct {
		name string
		prep func(e *musicEnv)
		hash int64
		ref  func(e *musicEnv) []byte
		want error
	}{
		{"its reference", nil, musicHash, func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, nil},
		{"the id and the hash alone", nil, musicHash, func(*musicEnv) []byte { return nil }, mtproto.ErrFileReferenceExpired},
		{"another user's reference", nil, musicHash, func(e *musicEnv) []byte { return e.reference(musicUser+1, musicDoc) }, mtproto.ErrFileReferenceExpired},
		{"another document's reference", nil, musicHash, func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc+1) }, mtproto.ErrFileReferenceExpired},
		{"a reference that ran out", nil, musicHash, expired, mtproto.ErrFileReferenceExpired},
		{"a forged reference", nil, musicHash, func(e *musicEnv) []byte {
			ref := e.reference(musicUser, musicDoc)
			ref[len(ref)-1] ^= 1
			return ref
		}, mtproto.ErrFileReferenceExpired},
		{"another access hash", nil, musicHash + 1, func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, mtproto.ErrFileIdInvalid},
		{"a client without the section", func(e *musicEnv) { e.core.MD.PermAuthKeyId = musicOther }, musicHash,
			func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, mtproto.ErrFileIdInvalid},
		{"evicted", func(e *musicEnv) { e.store.files[musicDoc].State = musicfiles.StateEvicted }, musicHash,
			func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, mtproto.ErrFileReferenceExpired},
		{"evicted long ago", func(e *musicEnv) { delete(e.store.files, musicDoc) }, musicHash,
			func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, mtproto.ErrFileReferenceExpired},
		{"gone from the disk", func(e *musicEnv) { e.dfs.err = mtproto.ErrFileReferenceExpired }, musicHash,
			func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, mtproto.ErrFileReferenceExpired},
		{"the params cannot be read", func(e *musicEnv) { e.auth.err = errors.New("authsession is down") }, musicHash,
			func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, mtproto.ErrInternalServerError},
		{"the rows cannot be read", func(e *musicEnv) { e.store.err = errors.New("mysql is down") }, musicHash,
			func(e *musicEnv) []byte { return e.reference(musicUser, musicDoc) }, mtproto.ErrInternalServerError},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newMusicEnv(t)
			if c.prep != nil {
				c.prep(e)
			}
			f, err := e.get(musicDoc, c.hash, c.ref(e), "")
			if e.dfs.ordinary != nil {
				t.Error("read as an ordinary document")
			}
			if c.want != nil {
				if !sameError(err, c.want) {
					t.Fatalf("%v, want %v", err, c.want)
				}
				if e.dfs.err == nil && e.dfs.music != nil {
					t.Error("the file was read")
				}
				return
			}
			if err != nil || string(f.GetBytes()) != "sound" {
				t.Fatalf("%v, %v", f, err)
			}
			if in := e.dfs.music; in.GetPath() != musicfiles.Path(musicDoc) || in.GetSize() != 5<<20 || in.GetOffset() != 8192 || in.GetLimit() != 4096 {
				t.Errorf("dfs was asked for %v", in)
			}
		})
	}

	// Without the key of the references nothing is served.
	e := newMusicEnv(t)
	var err error
	if e.core.svcCtx.MusicFiles, err = svc.NewMusicFiles(nil, e.store, e.auth); err != nil {
		t.Fatal(err)
	}
	if _, err := e.get(musicDoc, musicHash, e.reference(musicUser, musicDoc), ""); !sameError(err, mtproto.ErrFileReferenceExpired) {
		t.Errorf("without a key: %v", err)
	}
}

// TestMusicThumb: a thumbnail of a track's document is a size of its cover,
// under the same check.
func TestMusicThumb(t *testing.T) {
	e := newMusicEnv(t)
	if _, err := e.get(musicDoc, musicHash, nil, "m"); !sameError(err, mtproto.ErrFileReferenceExpired) || e.dfs.ordinary != nil {
		t.Fatalf("without a reference: %v", err)
	}
	if _, err := e.get(musicDoc, musicHash, e.reference(musicUser, musicDoc), "m"); err != nil {
		t.Fatal(err)
	}
	if l := e.dfs.ordinary; l.GetPredicateName() != mtproto.Predicate_inputPhotoFileLocation || l.GetId() != 99 || l.GetThumbSize() != "m" {
		t.Errorf("dfs was asked for %v", l)
	}
	e.store.files[musicDoc].CoverPhotoID = 0
	if _, err := e.get(musicDoc, musicHash, e.reference(musicUser, musicDoc), "m"); !sameError(err, mtproto.ErrLocationInvalid) {
		t.Errorf("without a cover: %v", err)
	}
}

// TestOrdinaryDocumentUntouched: a document that is not music is served as
// before, also when it cannot be told: its request reaches dfs as it came.
func TestOrdinaryDocumentUntouched(t *testing.T) {
	for name, fail := range map[string]error{"known": nil, "the rows cannot be read": errors.New("mysql is down")} {
		t.Run(name, func(t *testing.T) {
			e := newMusicEnv(t)
			e.store.err = fail
			e.auth.err = errors.New("not to be asked")
			if _, err := e.get(42, 1, []byte{}, ""); err != nil {
				t.Fatal(err)
			}
			if l := e.dfs.ordinary; e.dfs.music != nil || l.GetId() != 42 || l.GetPredicateName() != mtproto.Predicate_inputDocumentFileLocation {
				t.Errorf("dfs was asked for %v, %v", l, e.dfs.music)
			}
		})
	}
}
