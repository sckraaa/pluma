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
	"database/sql"
	"errors"
	"fmt"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
)

// execer is what the upserts need of a *sql.DB or a *sql.Tx.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// RegisterSongs registers songs of the engine and returns the ids of their
// tracks in the same order; a song without a title gets 0. One song is one
// transaction: a failure leaves the songs before it registered.
func (r *Registry) RegisterSongs(ctx context.Context, songs []engine.Song) ([]int64, error) {
	ids := make([]int64, len(songs))
	for i := range songs {
		id, err := r.registerSongRetrying(ctx, &songs[i], 0)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}

// RegisterSearch registers the rows of a search and returns the ids of each
// kind in the order of its rows, 0 for a row without a name. A row whose
// engine id is known is not written again: a search tells no more of it than
// was registered with that id, and the rows of a popular search come often.
func (r *Registry) RegisterSearch(ctx context.Context, res *engine.SearchResult) (tracks, albums, artists []int64, err error) {
	artists, err = registerRows(ctx, r, kindArtist, res.Artists,
		func(a *engine.Artist) string { return a.ID },
		func(a *engine.Artist) (int64, error) { return r.upsertArtist(ctx, r.db, a.Name, a.ID) })
	if err != nil {
		return nil, nil, nil, err
	}
	albums, err = registerRows(ctx, r, kindAlbum, res.Albums,
		func(a *engine.Album) string { return a.ID },
		func(a *engine.Album) (int64, error) {
			main := a.MainArtist()
			artistID, err := r.upsertArtist(ctx, r.db, main.Name, main.ID)
			if err != nil {
				return 0, err
			}
			return r.upsertAlbum(ctx, r.db, listedAlbum(a, artistID))
		})
	if err != nil {
		return nil, nil, nil, err
	}
	tracks, err = registerRows(ctx, r, kindTrack, res.Songs,
		func(s *engine.Song) string { return s.ID },
		func(s *engine.Song) (int64, error) { return r.registerSong(ctx, s, 0) })
	if err != nil {
		return nil, nil, nil, err
	}
	return tracks, albums, artists, nil
}

// registerRows returns the ids of rows: of the refs their engine ids have,
// and of register for the others.
func registerRows[T any](ctx context.Context, r *Registry, kind int, rows []T, engineID func(*T) string, register func(*T) (int64, error)) ([]int64, error) {
	args := []any{kind}
	for i := range rows {
		if id := engineID(&rows[i]); id != "" {
			args = append(args, id)
		}
	}
	known := map[string]int64{}
	if len(args) > 1 {
		var err error
		if known, err = r.refs(ctx, args); err != nil {
			return nil, err
		}
	}
	ids := make([]int64, len(rows))
	for i := range rows {
		if id, ok := known[engineID(&rows[i])]; ok {
			ids[i] = id
			continue
		}
		id, err := retrying(func() (int64, error) { return register(&rows[i]) })
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}

// refs returns the items of engine ids; args are the kind and the ids.
func (r *Registry) refs(ctx context.Context, args []any) (map[string]int64, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT engine_id, item_id FROM music_engine_refs WHERE kind = ? AND engine_id IN ("+placeholders(len(args)-1)+")", args...) //nolint:gosec // only placeholders are joined into the query
	if err != nil {
		return nil, fmt.Errorf("registry: refs: %w", err)
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var (
			engineID string
			id       int64
		)
		if err := rows.Scan(&engineID, &id); err != nil {
			return nil, fmt.Errorf("registry: refs: %w", err)
		}
		out[engineID] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("registry: refs: %w", err)
	}
	return out, nil
}

// maxAttempts bounds the attempts of one registration.
const maxAttempts = 3

// registerSongRetrying registers one song, again when MySQL gave up a
// statement on a deadlock or another registration took its ISRC between the
// lookup and the insert: every step is an upsert or a lookup, so running it
// again is safe, and the next attempt finds what the other one added.
func (r *Registry) registerSongRetrying(ctx context.Context, s *engine.Song, albumID int64) (int64, error) {
	return retrying(func() (int64, error) { return r.registerSong(ctx, s, albumID) })
}

// retrying runs fn, again while it fails on a deadlock or a duplicate key,
// at most maxAttempts times in all. fn must be safe to run again: upserts
// and lookups.
func retrying(fn func() (int64, error)) (int64, error) {
	for attempt := 1; ; attempt++ {
		id, err := fn()
		if err == nil || attempt == maxAttempts || (!isDeadlock(err) && !isDuplicate(err)) {
			return id, err
		}
	}
}

// registerSong registers one song; albumID, when not 0, is the album the
// song was listed in, which wins over the album the song names.
func (r *Registry) registerSong(ctx context.Context, s *engine.Song, albumID int64) (int64, error) {
	title := cut(s.Title)
	if title == "" {
		return 0, nil
	}
	main := s.MainArtist()
	performer := cut(s.Artist)
	if performer == "" {
		performer = cut(main.Name)
	}
	artistID, err := r.upsertArtist(ctx, r.db, main.Name, main.ID)
	if err != nil {
		return 0, err
	}
	if albumID == 0 && cut(s.Album) != "" {
		aa := s.AlbumArtist()
		albumArtistID := artistID
		if identity.ArtistKey(aa.Name) != identity.ArtistKey(main.Name) {
			if albumArtistID, err = r.upsertArtist(ctx, r.db, aa.Name, aa.ID); err != nil {
				return 0, err
			}
		}
		albumID, err = r.upsertAlbum(ctx, r.db, albumRecord{
			title:     s.Album,
			performer: aa.Name,
			artistID:  albumArtistID,
			engineID:  s.AlbumID,
			year:      s.Year,
		})
		if err != nil {
			return 0, err
		}
	}
	t := trackRecord{
		title:     title,
		performer: performer,
		duration:  max(s.Duration, 0),
		albumID:   albumID,
		artistID:  artistID,
		explicit:  s.Explicit(),
		engineID:  s.ID,
	}
	for _, code := range s.ISRC {
		if c, ok := identity.ValidISRC(code); ok {
			t.isrc = c
			break
		}
	}
	return r.registerTrack(ctx, &t)
}

// upsertArtist returns the id of the artist of name, adding it if new; the
// engine's id is kept among its refs. An empty name is no artist (0).
func (r *Registry) upsertArtist(ctx context.Context, q execer, name, engineID string) (int64, error) {
	name = cutTo(name, maxName)
	key := identity.ArtistKey(name)
	if key == "" {
		return 0, nil
	}
	now := r.millis()
	res, err := q.ExecContext(ctx,
		"INSERT INTO music_artists (name, key_hash, search_key, engine_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE id = LAST_INSERT_ID(id), engine_id = IF(engine_id = '', VALUES(engine_id), engine_id)",
		name, hash(key), searchKey(name), engineID, now, now)
	if err != nil {
		return 0, fmt.Errorf("registry: artist: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id == 0 {
		return 0, fmt.Errorf("registry: artist: no id (%v)", err)
	}
	return id, r.addRef(ctx, q, kindArtist, engineID, id)
}

type albumRecord struct {
	title, performer string
	artistID         int64
	engineID         string
	year             int32
	// tracksCount and duration as the engine lists the album, until its
	// track list is read.
	tracksCount, duration int32
}

// albumPerformer is whom a listed album is by.
func albumPerformer(a *engine.Album) string {
	if a.Artist != "" {
		return a.Artist
	}
	return a.MainArtist().Name
}

// listedAlbum is the record of an album of a list of the engine: a search,
// the albums of an artist.
func listedAlbum(a *engine.Album, artistID int64) albumRecord {
	return albumRecord{
		title:       a.Name,
		performer:   albumPerformer(a),
		artistID:    artistID,
		engineID:    a.ID,
		year:        a.Year,
		tracksCount: a.SongCount,
		duration:    a.Duration,
	}
}

// upsertAlbum returns the id of the album, adding it if new. What a new
// record knows and the row does not (the year, the artist, the counts
// before the track list is read) is filled in.
func (r *Registry) upsertAlbum(ctx context.Context, q execer, a albumRecord) (int64, error) {
	title, performer := cut(a.title), cut(a.performer)
	if identity.Normalize(title) == "" {
		return 0, nil
	}
	now := r.millis()
	res, err := q.ExecContext(ctx,
		"INSERT INTO music_albums (title, performer, artist_id, year, key_hash, search_key, engine_id, tracks_count, duration, created_at, updated_at)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE id = LAST_INSERT_ID(id),"+
			" artist_id = IF(artist_id = 0, VALUES(artist_id), artist_id),"+
			" year = IF(year = 0, VALUES(year), year),"+
			" engine_id = IF(engine_id = '', VALUES(engine_id), engine_id),"+
			" tracks_count = IF(loaded_at = 0 AND VALUES(tracks_count) > 0, VALUES(tracks_count), tracks_count),"+
			" duration = IF(loaded_at = 0 AND VALUES(duration) > 0, VALUES(duration), duration)",
		title, performer, a.artistID, max(a.year, 0), hash(identity.AlbumKey(performer, title)),
		searchKey(performer, title), a.engineID, max(a.tracksCount, 0), max(a.duration, 0), now, now)
	if err != nil {
		return 0, fmt.Errorf("registry: album: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id == 0 {
		return 0, fmt.Errorf("registry: album: no id (%v)", err)
	}
	return id, r.addRef(ctx, q, kindAlbum, a.engineID, id)
}

func (r *Registry) addRef(ctx context.Context, q execer, kind int, engineID string, id int64) error {
	if engineID == "" {
		return nil
	}
	if _, err := q.ExecContext(ctx, "INSERT IGNORE INTO music_engine_refs (kind, engine_id, item_id) VALUES (?, ?, ?)", kind, engineID, id); err != nil {
		return fmt.Errorf("registry: engine id: %w", err)
	}
	return nil
}

type trackRecord struct {
	title, performer string
	duration         int32
	albumID          int64
	artistID         int64
	explicit         bool
	isrc             string
	engineID         string
}

// registerTrack finds the track of t or adds it (ADR 0077 §4): by the
// engine's id it was seen under before, by its ISRC, by its identity key
// and length; else it is a new track. The key's row in music_track_keys is
// locked meanwhile, so one song registered twice at once is one track.
func (r *Registry) registerTrack(ctx context.Context, t *trackRecord) (int64, error) {
	if t.engineID != "" {
		var id int64
		err := r.db.QueryRowContext(ctx, "SELECT item_id FROM music_engine_refs WHERE kind = ? AND engine_id = ?", kindTrack, t.engineID).Scan(&id)
		switch {
		case err == nil:
			return id, r.fillTrack(ctx, r.db, id, t)
		case !errors.Is(err, sql.ErrNoRows):
			return 0, fmt.Errorf("registry: track by engine id: %w", err)
		}
	}
	key := identity.TrackKey(t.performer, t.title)
	keyHash := hash(key)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("registry: track: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "INSERT INTO music_track_keys (key_hash) VALUES (?) ON DUPLICATE KEY UPDATE key_hash = key_hash", keyHash); err != nil {
		return 0, fmt.Errorf("registry: track key: %w", err)
	}
	id, err := r.findTrack(ctx, tx, t, keyHash)
	if err != nil {
		return 0, err
	}
	if id != 0 {
		if err := r.fillTrack(ctx, tx, id, t); err != nil {
			return 0, err
		}
	} else {
		now := r.millis()
		var isrc any
		if t.isrc != "" {
			isrc = t.isrc
		}
		res, err := tx.ExecContext(ctx,
			"INSERT INTO music_tracks (title, performer, duration, album_id, artist_id, explicit, isrc, identity_key, key_hash, search_key, engine_id, created_at, updated_at)"+
				" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			t.title, t.performer, t.duration, t.albumID, t.artistID, t.explicit, isrc, key, keyHash,
			searchKey(t.performer, t.title), t.engineID, now, now)
		if err != nil {
			return 0, fmt.Errorf("registry: new track: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, fmt.Errorf("registry: new track: %w", err)
		}
	}
	if err := r.addRef(ctx, tx, kindTrack, t.engineID, id); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("registry: track: %w", err)
	}
	return id, nil
}

// findTrack looks for the track of t by its ISRC, then among the tracks of
// its key: the closest length within the tolerance, never one with another
// ISRC (another ISRC is another recording).
func (r *Registry) findTrack(ctx context.Context, tx *sql.Tx, t *trackRecord, keyHash []byte) (int64, error) {
	if t.isrc != "" {
		var id int64
		err := tx.QueryRowContext(ctx, "SELECT id FROM music_tracks WHERE isrc = ?", t.isrc).Scan(&id)
		switch {
		case err == nil:
			return id, nil
		case !errors.Is(err, sql.ErrNoRows):
			return 0, fmt.Errorf("registry: track by ISRC: %w", err)
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, duration, isrc FROM music_tracks WHERE key_hash = ? ORDER BY id", keyHash)
	if err != nil {
		return 0, fmt.Errorf("registry: tracks of a key: %w", err)
	}
	defer rows.Close()
	var best int64
	bestDelta := int32(-1)
	for rows.Next() {
		var (
			id       int64
			duration int32
			isrc     sql.NullString
		)
		if err := rows.Scan(&id, &duration, &isrc); err != nil {
			return 0, fmt.Errorf("registry: tracks of a key: %w", err)
		}
		if t.isrc != "" && isrc.Valid && isrc.String != t.isrc {
			continue
		}
		if !identity.SameTrack(duration, t.duration) {
			continue
		}
		delta := duration - t.duration
		if delta < 0 {
			delta = -delta
		}
		if bestDelta < 0 || delta < bestDelta {
			best, bestDelta = id, delta
		}
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("registry: tracks of a key: %w", err)
	}
	return best, nil
}

// fillTrack gives the track what the new record knows and it does not: an
// ISRC, a length, an album, an artist, the explicit mark. Its names stay as
// first registered. An ISRC another track has already is left out: the
// registry keeps the tracks it made.
func (r *Registry) fillTrack(ctx context.Context, q execer, id int64, t *trackRecord) error {
	now := r.millis()
	if _, err := q.ExecContext(ctx,
		"UPDATE music_tracks SET"+
			" duration = IF(duration = 0, ?, duration),"+
			" album_id = IF(album_id = 0, ?, album_id),"+
			" artist_id = IF(artist_id = 0, ?, artist_id),"+
			" explicit = explicit OR ?,"+
			" updated_at = ?"+
			" WHERE id = ?",
		t.duration, t.albumID, t.artistID, t.explicit, now, id); err != nil {
		return fmt.Errorf("registry: track %d: %w", id, err)
	}
	if t.isrc == "" {
		return nil
	}
	_, err := q.ExecContext(ctx, "UPDATE music_tracks SET isrc = ? WHERE id = ? AND isrc IS NULL", t.isrc, id)
	if err != nil && !isDuplicate(err) {
		return fmt.Errorf("registry: ISRC of track %d: %w", id, err)
	}
	return nil
}
