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

package registry

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/pkg/webfetch"

	"google.golang.org/protobuf/proto"
)

// sizedPhotos stores a picture as dfs does: the same picture gives the same
// sizes under another id.
type sizedPhotos struct {
	n    int64
	fail bool
}

func (p *sizedPhotos) UploadPhoto(_ context.Context, jpeg []byte) ([]byte, error) {
	if p.fail {
		return nil, errors.New("media is down")
	}
	p.n++
	sum := sha256.Sum256(jpeg)
	return proto.Marshal(&mtproto.Photo{
		PredicateName: mtproto.Predicate_photo,
		Id:            p.n,
		Sizes: []*mtproto.PhotoSize{
			{PredicateName: mtproto.Predicate_photoStrippedSize, Type: "i", Bytes: sum[:]},
			{PredicateName: mtproto.Predicate_photoSize, Type: "x", W: 600, H: 600, Size2: int32(len(jpeg))},
		},
	})
}

// TestDropPlaceholders: the engine's pictures of a missing cover that were
// stored as covers are forgotten, with the files that show them; the other
// covers stay, and a second run has nothing to do.
func TestDropPlaceholders(t *testing.T) {
	f := setup(t, nil)
	ctx := context.Background()
	store := &sizedPhotos{}
	f.r.photos = store

	upload := func(picture []byte) (int64, []byte) {
		t.Helper()
		jpeg, _, _, err := webfetch.PictureJPEG(picture)
		if err != nil {
			t.Fatal(err)
		}
		b, err := store.UploadPhoto(ctx, jpeg)
		if err != nil {
			t.Fatal(err)
		}
		return store.n, b
	}
	markedID, marked := upload(enginetest.Drawn(600, true))
	_, plain := upload(enginetest.Drawn(600, false))
	realID, realCover := upload(jpegOf(t, 600))

	ids, err := f.r.RegisterSongs(ctx, []engine.Song{
		song("s1", "V $ X V PRiNCE", "Суета", 150, "Суета", "al1"),
		song("s2", "Кино", "Кукушка", 400, "Звезда по имени Солнце", "al2"),
		song("s3", "Кино", "Группа крови", 236, "Последний герой", "al3"),
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.r.Tracks(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := f.db.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	for i, photo := range [][]byte{marked, plain, realCover} {
		exec("UPDATE music_albums SET cover_state = 1, cover_photo = ? WHERE id = ?", photo, list[i].AlbumID)
	}
	exec("UPDATE music_artists SET cover_state = 1, cover_photo = ? WHERE id = ?", marked, list[0].ArtistID)
	for i, photoID := range []int64{markedID, realID} {
		exec("INSERT INTO music_renditions (document_id, access_hash, track_id, kind, codec, bitrate, duration, path, size, state, created_at, handed_at, cover_photo_id)"+
			" VALUES (?, 1, ?, 'cache', 'aac', 128, 150, ?, 1, 1, 1, 1, ?)", 100+i, list[i].ID, fmt.Sprintf("f%d", i), photoID)
	}

	// Media does not answer: nothing is touched.
	store.fail = true
	if _, err := f.r.DropPlaceholders(ctx); err == nil {
		t.Error("no error with media down")
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_albums WHERE cover_state = 1 AND cover_recognized = 0"); n != 3 {
		t.Errorf("%d covers left to look at, want 3", n)
	}
	store.fail = false

	n, err := f.r.DropPlaceholders(ctx)
	if err != nil || n != 3 {
		t.Fatalf("dropped %d, %v, want 3", n, err)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_albums WHERE cover_state = 2 AND cover_photo IS NULL"); n != 2 {
		t.Errorf("%d albums without a cover, want 2", n)
	}
	if n := f.count(t, "SELECT COUNT(*) FROM music_artists WHERE cover_state = 2 AND cover_photo IS NULL"); n != 1 {
		t.Errorf("%d artists without a cover, want 1", n)
	}
	list, err = f.r.Tracks(ctx, ids)
	if err != nil || list[0].Cover.Photo != nil || list[1].Cover.Photo != nil || string(list[2].Cover.Photo) != string(realCover) {
		t.Errorf("the covers after: %v", err)
	}
	if id := f.count(t, "SELECT cover_photo_id FROM music_renditions WHERE document_id = 100"); id != 0 {
		t.Errorf("the file still shows photo %d", id)
	}
	if id := f.count(t, "SELECT cover_photo_id FROM music_renditions WHERE document_id = 101"); int64(id) != realID {
		t.Errorf("the file of the other cover shows photo %d, want %d", id, realID)
	}

	calls := f.engine.CallsOf("getCoverArt")
	if n, err := f.r.DropPlaceholders(ctx); err != nil || n != 0 {
		t.Errorf("again: %d, %v", n, err)
	}
	if n := f.engine.CallsOf("getCoverArt"); n != calls {
		t.Errorf("a run with nothing to look at asked the engine %d times", n-calls)
	}
}
