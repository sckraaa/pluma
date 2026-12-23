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
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"

	"github.com/zeromicro/go-zero/core/logx"
)

// AlbumFull returns the album of id with its tracks; the album is nil when
// the registry has none of that id. The track list is read from the engine
// the first time and again after AlbumTTL; while the engine does not
// answer, an album read before is answered as it was, one never read is
// ErrUnavailable.
func (r *Registry) AlbumFull(ctx context.Context, id int64) (*Album, []*Track, error) {
	a, err := r.album(ctx, id)
	if err != nil || a == nil {
		return nil, nil, err
	}
	if a.listed() && r.stale(a.loadedAt, AlbumTTL) {
		err := r.load(ctx, "album:"+strconv.FormatInt(id, 10), func(ctx context.Context) error {
			return r.loadAlbum(ctx, a)
		})
		switch {
		case err == nil:
			if a, err = r.album(ctx, id); err != nil {
				return nil, nil, err
			}
		case a.loadedAt == 0:
			return nil, nil, err
		default:
			logx.WithContext(ctx).Infof("registry: album %d answered as read before: %v", id, err)
		}
	}
	tracks, err := r.listTracks(ctx, "music_album_tracks", "album_id", id)
	if err != nil {
		return nil, nil, err
	}
	return a, tracks, nil
}

// ArtistFull returns the artist of id with its top tracks and albums; the
// artist is nil when the registry has none of that id. They are read from
// the engine as AlbumFull reads the track list, after ArtistTTL.
func (r *Registry) ArtistFull(ctx context.Context, id int64) (*Artist, []*Track, []*Album, error) {
	a, err := r.artist(ctx, id)
	if err != nil || a == nil {
		return nil, nil, nil, err
	}
	if r.stale(a.loadedAt, ArtistTTL) {
		err := r.load(ctx, "artist:"+strconv.FormatInt(id, 10), func(ctx context.Context) error {
			return r.loadArtist(ctx, a)
		})
		switch {
		case err == nil:
			if a, err = r.artist(ctx, id); err != nil {
				return nil, nil, nil, err
			}
		case a.loadedAt == 0:
			return nil, nil, nil, err
		default:
			logx.WithContext(ctx).Infof("registry: artist %d answered as read before: %v", id, err)
		}
	}
	top, err := r.listTracks(ctx, "music_artist_tracks", "artist_id", id)
	if err != nil {
		return nil, nil, nil, err
	}
	albums, err := r.artistAlbums(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	return a, top, albums, nil
}

// listed reports whether the engine lists the album: an upload is its own
// album (RegisterUpload).
func (a *Album) listed() bool { return !strings.HasPrefix(a.engineID, UploadPrefix) }

func (r *Registry) stale(loadedAt int64, ttl time.Duration) bool {
	return loadedAt == 0 || r.now().Sub(time.UnixMilli(loadedAt)) > ttl
}

// load runs fn once for all the requests of one key at a time. It runs to
// its end, within loadTimeout, even when the request that started it gives
// up: the next request finds the registry filled.
func (r *Registry) load(ctx context.Context, key string, fn func(context.Context) error) error {
	ch := r.loads.DoChan(key, func() (any, error) {
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadTimeout)
		defer cancel()
		return nil, fn(lctx)
	})
	select {
	case res := <-ch:
		return res.Err
	case <-ctx.Done():
		return fmt.Errorf("%w: %v", ErrUnavailable, ctx.Err())
	}
}

// errForgotten is an item the engine knows by none of the ids it gave it: its
// data was reset.
var errForgotten = fmt.Errorf("%w: it knows the item by no id", ErrUnavailable)

// fromEngine asks the engine for an item by each id it gave it in turn: an
// engine that forgot one id may know the item by another. An item without
// an id is one it forgot.
func fromEngine[T any](ctx context.Context, ids []string, get func(context.Context, string) (T, error)) (T, error) {
	var zero T
	for _, id := range ids {
		v, err := get(ctx, id)
		switch {
		case err == nil:
			return v, nil
		case !errors.Is(err, engine.ErrNotFound):
			return zero, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
	}
	return zero, errForgotten
}

func (r *Registry) loadAlbum(ctx context.Context, a *Album) error {
	ids, err := r.engineIDs(ctx, kindAlbum, a.ID, a.engineID)
	if err != nil {
		return err
	}
	ea, err := fromEngine(ctx, ids, r.engine.Album)
	if errors.Is(err, errForgotten) {
		var id string
		if id, err = r.findAlbumAgain(ctx, a); err != nil {
			return err
		}
		ea, err = fromEngine(ctx, []string{id}, r.engine.Album)
	}
	if err != nil {
		return err
	}
	var trackIDs []int64
	var duration int32
	for i := range ea.Songs {
		s := &ea.Songs[i]
		id, err := r.registerSongRetrying(ctx, s, a.ID)
		if err != nil {
			return err
		}
		if id != 0 {
			trackIDs = append(trackIDs, id)
			duration += max(s.Duration, 0)
		}
	}
	if ea.Duration > 0 {
		duration = ea.Duration
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("registry: album %d: %w", a.ID, err)
	}
	defer func() { _ = tx.Rollback() }()
	count, err := replaceList(ctx, tx, "music_album_tracks", "album_id", a.ID, trackIDs)
	if err != nil {
		return err
	}
	now := r.millis()
	genre := cutTo(ea.Genre, maxGenre)
	if _, err := tx.ExecContext(ctx,
		"UPDATE music_albums SET tracks_count = ?, duration = ?, year = IF(? > 0, ?, year), genre = IF(? <> '', ?, genre), loaded_at = ?, updated_at = ? WHERE id = ?",
		count, duration, ea.Year, ea.Year, genre, genre, now, now, a.ID); err != nil {
		return fmt.Errorf("registry: album %d: %w", a.ID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("registry: album %d: %w", a.ID, err)
	}
	return nil
}

func (r *Registry) loadArtist(ctx context.Context, a *Artist) error {
	ids, err := r.engineIDs(ctx, kindArtist, a.ID, a.engineID)
	if err != nil {
		return err
	}
	ea, err := fromEngine(ctx, ids, r.engine.Artist)
	if errors.Is(err, errForgotten) {
		var id string
		if id, err = r.findArtistAgain(ctx, a); err != nil {
			return err
		}
		ea, err = fromEngine(ctx, []string{id}, r.engine.Artist)
	}
	if err != nil {
		return err
	}
	top, err := r.engine.TopSongs(ctx, ea.Name, TopTracks)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	for i := range ea.Albums {
		al := &ea.Albums[i]
		main := al.MainArtist()
		artistID := a.ID
		if identity.ArtistKey(main.Name) != "" && identity.ArtistKey(main.Name) != identity.ArtistKey(ea.Name) {
			// Loads of artists alongside upsert the same albums and
			// artists and may meet in a deadlock: retried as songs are.
			if artistID, err = retrying(func() (int64, error) { return r.upsertArtist(ctx, r.db, main.Name, main.ID) }); err != nil {
				return err
			}
		}
		record := listedAlbum(al, artistID)
		if _, err := retrying(func() (int64, error) { return r.upsertAlbum(ctx, r.db, record) }); err != nil {
			return err
		}
	}
	topIDs, err := r.RegisterSongs(ctx, top)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("registry: artist %d: %w", a.ID, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := replaceList(ctx, tx, "music_artist_tracks", "artist_id", a.ID, topIDs); err != nil {
		return err
	}
	now := r.millis()
	if _, err := tx.ExecContext(ctx, "UPDATE music_artists SET loaded_at = ?, updated_at = ? WHERE id = ?", now, now, a.ID); err != nil {
		return fmt.Errorf("registry: artist %d: %w", a.ID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("registry: artist %d: %w", a.ID, err)
	}
	return nil
}

// replaceList writes the list of a table of positions (music_album_tracks,
// music_artist_tracks) anew: the ids that are not 0, each once, in order.
// It returns how many it wrote.
func replaceList(ctx context.Context, q execer, table, owner string, id int64, trackIDs []int64) (int, error) {
	if _, err := q.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+owner+" = ?", id); err != nil { // table and owner are constants of this package
		return 0, fmt.Errorf("registry: %s of %d: %w", table, id, err)
	}
	seen := map[int64]bool{}
	pos := 0
	for _, t := range trackIDs {
		if t == 0 || seen[t] {
			continue
		}
		seen[t] = true
		if _, err := q.ExecContext(ctx, "INSERT INTO "+table+" ("+owner+", position, track_id) VALUES (?, ?, ?)", id, pos, t); err != nil { // as above
			return 0, fmt.Errorf("registry: %s of %d: %w", table, id, err)
		}
		pos++
	}
	return pos, nil
}
