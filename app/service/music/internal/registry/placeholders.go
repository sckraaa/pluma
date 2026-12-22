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

package registry

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/webfetch"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/protobuf/proto"
)

// placeholderPage is how many covers are read at once.
const placeholderPage = 200

// DropPlaceholders forgets the covers that are the picture the engine draws
// for a missing cover, stored before all of its pictures were recognized
// (cover_recognized 0), and returns how many there were. Each cover is
// looked at once: a run that finishes leaves nothing for the next, which
// then does not ask the engine.
//
// A photo is told by its sizes: one picture always becomes the same photo
// (webfetch.PictureJPEG and dfs use nothing random), so the engine's pictures are
// stored as covers are and compared with what is there.
func (r *Registry) DropPlaceholders(ctx context.Context) (int, error) {
	tables := []string{"music_albums", "music_artists"}
	left := false
	for _, table := range tables {
		var n int
		if err := r.db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM (SELECT 1 FROM "+table+" WHERE cover_state = ? AND cover_recognized = 0 LIMIT 1) x",
			coverStored).Scan(&n); err != nil {
			return 0, fmt.Errorf("registry: covers of %s: %w", table, err)
		}
		left = left || n != 0
	}
	if !left {
		return 0, nil
	}
	drawn, err := r.placeholderPhotos(ctx)
	if err != nil {
		return 0, err
	}
	dropped := 0
	for _, table := range tables {
		n, err := r.dropPlaceholdersOf(ctx, table, drawn)
		dropped += n
		if err != nil {
			return dropped, err
		}
	}
	return dropped, nil
}

// placeholderPhotos are the engine's pictures of a missing cover as photos.
func (r *Registry) placeholderPhotos(ctx context.Context) ([]*mtproto.Photo, error) {
	pictures, err := r.engine.Placeholders(ctx)
	if err != nil {
		return nil, fmt.Errorf("registry: the pictures of a missing cover: %w", err)
	}
	photos := make([]*mtproto.Photo, 0, len(pictures))
	for _, p := range pictures {
		jpeg, _, _, err := webfetch.PictureJPEG(p)
		if err != nil {
			// Never stored either: fetchCover takes it for no cover.
			continue
		}
		b, err := r.photos.UploadPhoto(ctx, jpeg)
		if err != nil {
			return nil, fmt.Errorf("registry: the picture of a missing cover: %w", err)
		}
		photo := &mtproto.Photo{}
		if err := proto.Unmarshal(b, photo); err != nil {
			return nil, fmt.Errorf("registry: the photo of a missing cover: %w", err)
		}
		photos = append(photos, photo)
	}
	return photos, nil
}

func (r *Registry) dropPlaceholdersOf(ctx context.Context, table string, drawn []*mtproto.Photo) (int, error) {
	dropped := 0
	for after := int64(0); ; {
		ids, blobs, err := r.unrecognizedCovers(ctx, table, after)
		if err != nil || len(ids) == 0 {
			return dropped, err
		}
		for i, id := range ids {
			photo := &mtproto.Photo{}
			if err := proto.Unmarshal(blobs[i], photo); err != nil {
				return dropped, fmt.Errorf("registry: the cover of %s %d: %w", table, id, err)
			}
			placeholder := isPhotoOf(photo, drawn)
			if err := r.recognized(ctx, table, id, photo, placeholder); err != nil {
				return dropped, err
			}
			if placeholder {
				dropped++
			}
		}
		after = ids[len(ids)-1]
	}
}

func (r *Registry) unrecognizedCovers(ctx context.Context, table string, after int64) (ids []int64, blobs [][]byte, err error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, cover_photo FROM "+table+" WHERE id > ? AND cover_state = ? AND cover_recognized = 0 ORDER BY id LIMIT ?", //nolint:gosec // table is a constant of the callers
		after, coverStored, placeholderPage)
	if err != nil {
		return nil, nil, fmt.Errorf("registry: covers of %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id   int64
			blob []byte
		)
		if err := rows.Scan(&id, &blob); err != nil {
			return nil, nil, fmt.Errorf("registry: covers of %s: %w", table, err)
		}
		ids, blobs = append(ids, id), append(blobs, blob)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("registry: covers of %s: %w", table, err)
	}
	return ids, blobs, nil
}

// recognized records that the cover was looked at. A placeholder goes, from
// the audio files that show it too, and the engine is asked for the cover
// again after coverRecheck, as for any item it has none for. The files go
// first: a cover still stored is looked at again by the next run.
func (r *Registry) recognized(ctx context.Context, table string, id int64, photo *mtproto.Photo, placeholder bool) error {
	const looked = " AND cover_state = ? AND cover_recognized = 0"
	var err error
	if placeholder {
		if _, err = r.db.ExecContext(ctx, "UPDATE music_renditions SET cover_photo_id = 0 WHERE cover_photo_id = ?", photo.GetId()); err == nil {
			_, err = r.db.ExecContext(ctx,
				"UPDATE "+table+" SET cover_state = ?, cover_photo = NULL, cover_checked_at = ?, cover_recognized = 1 WHERE id = ?"+looked, //nolint:gosec // table is a constant of the callers
				coverNone, r.millis(), id, coverStored)
		}
	} else {
		_, err = r.db.ExecContext(ctx, "UPDATE "+table+" SET cover_recognized = 1 WHERE id = ?"+looked, id, coverStored) //nolint:gosec // as above
	}
	if err != nil {
		return fmt.Errorf("registry: the cover of %s %d: %w", table, id, err)
	}
	return nil
}

func isPhotoOf(photo *mtproto.Photo, drawn []*mtproto.Photo) bool {
	for _, d := range drawn {
		if sameSizes(photo.GetSizes(), d.GetSizes()) {
			return true
		}
	}
	return false
}

// sameSizes reports whether two photos have the same sizes, to the byte.
func sameSizes(a, b []*mtproto.PhotoSize) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].GetType() != b[i].GetType() || a[i].GetW() != b[i].GetW() || a[i].GetH() != b[i].GetH() ||
			a[i].GetSize2() != b[i].GetSize2() || !bytes.Equal(a[i].GetBytes(), b[i].GetBytes()) {
			return false
		}
	}
	return true
}

// KeepDroppingPlaceholders runs DropPlaceholders until it finishes: at the
// start of the service the engine, dfs and media may not answer yet.
func (r *Registry) KeepDroppingPlaceholders(ctx context.Context) {
	for wait := time.Minute; ; wait = min(2*wait, time.Hour) {
		n, err := r.DropPlaceholders(ctx)
		if n > 0 {
			logx.Infof("music: %d covers were the engine's picture of a missing cover, dropped", n)
		}
		if err == nil || ctx.Err() != nil {
			return
		}
		logx.Errorf("music: %v", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
