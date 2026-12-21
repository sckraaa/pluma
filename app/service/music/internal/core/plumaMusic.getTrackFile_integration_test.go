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

//go:build integration

package core

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/config"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/renditions"
	"github.com/teamgram/teamgram-server/app/service/music/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
	"github.com/teamgram/teamgram-server/pkg/testinfra"

	_ "github.com/go-sql-driver/mysql"
	"google.golang.org/protobuf/proto"
)

var testMySQL *testinfra.MySQL

// TestMain starts one MySQL for the package.
func TestMain(m *testing.M) {
	ctx := context.Background()
	var err error
	if testMySQL, err = testinfra.StartMySQL(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "mysql:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = testMySQL.Terminate(ctx)
	os.Exit(code)
}

// photos stores every cover as the photo 77.
type photos struct{}

func (photos) UploadPhoto(context.Context, []byte) ([]byte, error) {
	size := func(typ string, side int32) *mtproto.PhotoSize {
		return mtproto.MakeTLPhotoSize(&mtproto.PhotoSize{Type: typ, W: side, H: side, Size2: 1000}).To_PhotoSize()
	}
	return proto.Marshal(mtproto.MakeTLPhoto(&mtproto.Photo{Id: 77, Sizes: []*mtproto.PhotoSize{
		mtproto.MakeTLPhotoStrippedSize(&mtproto.PhotoSize{Type: "i", Bytes: []byte{1, 2, 3}}).To_PhotoSize(),
		size("m", 320), size("x", 800), size("y", 1000),
	}}).To_Photo())
}

// jpegBytes is a JPEG picture large enough for a cover.
func jpegBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 400, 400)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type ids struct{ n int64 }

func (i *ids) NextId(context.Context) (int64, error) { i.n++; return i.n, nil }

// TestGetTrackFile: the answer is the track with its file as an ordinary
// document: its names, its length, its cover; the same one from the cache;
// and the errors of the protocol for a track that is not there yet or not at
// all.
func TestGetTrackFile(t *testing.T) {
	ctx := t.Context()
	if err := testMySQL.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", testMySQL.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e := enginetest.New()
	defer e.Close()
	ec := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef0123456789abcdef", Slots: 4, Queue: 16, StreamQueue: 16, Timeout: 5 * time.Second}
	e.User, e.Password = ec.User, ec.Password
	client, err := engine.New(ec)
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New(db, client, photos{})
	files, err := renditions.New(renditions.Config{Dir: t.TempDir(), MaxBytes: 1 << 30, MaxFileBytes: 1 << 20, Wait: 500 * time.Millisecond}, db, client, reg, &ids{n: 1 << 60})
	if err != nil {
		t.Fatal(err)
	}
	defer files.Stop()
	c := New(ctx, &svc.ServiceContext{Config: config.Config{CoverWait: 2 * time.Second}, Engine: client, Registry: reg, Files: files})
	get := func(id int64) (*mtproto.PlumaMusic_TrackFile, error) {
		return c.PlumaMusicGetTrackFile(&mtproto.TLPlumaMusicGetTrackFile{Id: id, Quality: mtproto.MakeTLPlumaMusicQualityHigh(nil).To_PlumaMusicQuality()})
	}

	tracks, err := reg.RegisterSongs(ctx, []engine.Song{
		{ID: "s1", Title: "Звезда/Солнце", Artist: "Кино", Album: "Звезда", AlbumID: "al1", Duration: 225},
		{ID: "s2", Title: "Slow", Artist: "Кино", Duration: 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	e.Lock()
	e.Covers["al1"] = jpegBytes(t)
	e.Recordings["s1"] = &enginetest.Recording{Data: enginetest.M4A(226, 5000, 1)}
	hold := make(chan struct{})
	e.Recordings["s2"] = &enginetest.Recording{Data: enginetest.M4A(100, 5000, 2), Hold: hold}
	e.Unlock()

	r, err := get(tracks[0])
	if err != nil {
		t.Fatal(err)
	}
	d := r.GetDocument()
	if r.GetTrack().GetId() != tracks[0] || r.GetBetterPending() || r.GetQuality().GetPredicateName() != mtproto.Predicate_plumaMusicQualityHigh {
		t.Errorf("the answer: %v", r)
	}
	if d.GetPredicateName() != mtproto.Predicate_document || d.GetId() == 0 || d.GetAccessHash() == 0 || d.GetMimeType() != musicfiles.MimeType || d.GetSize2_INT64() == 0 || len(d.GetFileReference()) != 0 {
		t.Errorf("the document: %v", d)
	}
	audio, name := d.GetAttributes()[0], d.GetAttributes()[1]
	if audio.GetTitle().GetValue() != "Звезда/Солнце" || audio.GetPerformer().GetValue() != "Кино" || audio.GetDuration_INT32() != 226 || audio.GetVoice() {
		t.Errorf("the sound: %v", audio)
	}
	if name.GetFileName() != "Кино - Звезда_Солнце.m4a" {
		t.Errorf("the file name %q", name.GetFileName())
	}
	var thumbs string
	for _, s := range d.GetThumbs() {
		thumbs += s.GetType()
	}
	if thumbs != "imx" {
		t.Errorf("thumbnails %q, want the sizes of the cover up to %d", thumbs, maxThumbSide)
	}
	store, err := musicfiles.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	if f, err := store.File(ctx, d.GetId()); err != nil || f == nil || f.CoverPhotoID != 77 || f.AccessHash != d.GetAccessHash() || f.Size != d.GetSize2_INT64() {
		t.Errorf("the row of the document: %+v, %v", f, err)
	}
	var stored int
	if err := db.QueryRow("SELECT COUNT(*) FROM documents WHERE document_id = ?", d.GetId()).Scan(&stored); err != nil || stored != 0 {
		t.Errorf("%d rows in documents, %v: the document could be sent as a file", stored, err)
	}

	again, err := get(tracks[0])
	if err != nil || !proto.Equal(again.GetDocument(), d) {
		t.Errorf("from the cache: %v, %v", again, err)
	}

	if _, err := get(tracks[1]); !errors.Is(err, mtproto.ErrMusicTrackPreparing) {
		t.Errorf("a slow source: %v", err)
	}
	close(hold)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		r, err := get(tracks[1])
		if err == nil {
			if len(r.GetDocument().GetThumbs()) != 0 {
				t.Error("a cover from nowhere")
			}
			break
		}
		if !errors.Is(err, mtproto.ErrMusicTrackPreparing) || time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{0, -1, 1 << 40} {
		if _, err := get(id); !errors.Is(err, mtproto.ErrMusicTrackInvalid) {
			t.Errorf("track %d: %v", id, err)
		}
	}
	gone, err := reg.RegisterSongs(ctx, []engine.Song{{ID: "s3", Title: "Gone", Artist: "Кино", Duration: 100}})
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		_, err := get(gone[0])
		if errors.Is(err, mtproto.ErrMusicTrackUnavailable) {
			break
		}
		if !errors.Is(err, mtproto.ErrMusicTrackPreparing) || time.Now().After(deadline) {
			t.Fatalf("a track that is gone: %v", err)
		}
	}
	list, err := c.PlumaMusicGetTracks(&mtproto.TLPlumaMusicGetTracks{Id: []int64{tracks[0], gone[0]}})
	if err != nil || len(list.Datas) != 2 || list.Datas[0].GetUnavailable() || !list.Datas[1].GetUnavailable() {
		t.Errorf("the marks: %v, %v", list, err)
	}
}
