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

package musiclibrary

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// PlaylistInfo is a playlist without its tracks.
type PlaylistInfo struct {
	ID         int64
	AccessHash int64
	OwnerID    int64
	Title      string
	About      string
	// CreatedAt is in unix milliseconds.
	CreatedAt   int64
	TracksCount int32
	// Duration of all its tracks, in seconds.
	Duration int32
	// CoverTrack is the first track whose album has a cover, 0 for none.
	CoverTrack int64
	// Cover is the protobuf of the mtproto.Photo of its own cover, set by
	// the owner (OwnCover) or drawn of the tracks CoverKey names.
	Cover    []byte
	OwnCover bool
	CoverKey string
	// ContentKey changes with the tracks and their order, empty without
	// any; CoverKey is that of the tracks the cover was drawn of.
	ContentKey string
}

// Edit is a change of a playlist, applied in the order of the fields.
type Edit struct {
	// Title and About replace the texts; nil keeps them.
	Title, About *string
	// Remove takes tracks out; one that is not there is no error.
	Remove []int64
	// Add puts tracks at the end; one that is there stays in its place.
	Add []int64
	// Order puts the tracks it names first, in its order; the rest follow
	// as they were. A track that is not in the playlist is passed over:
	// another device of the owner may have removed it.
	Order []int64
}

func checkTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > MaxTitle {
		return "", ErrTitle
	}
	return title, nil
}

func checkAbout(about string) (string, error) {
	about = strings.TrimSpace(about)
	if utf8.RuneCountInString(about) > MaxAbout {
		return "", ErrAbout
	}
	return about, nil
}

// newAccessHash returns a random positive number.
func newAccessHash() int64 {
	var b [8]byte
	_, _ = rand.Read(b[:]) // never fails (crypto/rand)
	return int64(binary.LittleEndian.Uint64(b[:])>>1) | 1
}

// CreatePlaylist makes a playlist of userID with tracks, each once, and
// puts it into the library. It returns the id.
func (s *Store) CreatePlaylist(ctx context.Context, userID int64, title, about string, tracks []int64) (int64, error) {
	title, err := checkTitle(title)
	if err != nil {
		return 0, err
	}
	if about, err = checkAbout(about); err != nil {
		return 0, err
	}
	if tracks = unique(tracks); len(tracks) > MaxPlaylistTracks {
		return 0, ErrTooMany
	}
	var id int64
	err = s.inTx(ctx, "create a playlist", func(tx *sql.Tx) error {
		if err := checkTracks(ctx, tx, tracks); err != nil {
			return err
		}
		now := s.now().UnixMilli()
		res, err := tx.ExecContext(ctx,
			"INSERT INTO music_playlists (access_hash, owner_id, title, about, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			newAccessHash(), userID, title, about, now, now)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := addTracks(ctx, tx, id, tracks, 0); err != nil {
			return err
		}
		return s.add(ctx, tx, userID, Playlist, id)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// EditPlaylist changes the playlist of id and accessHash, which must be
// userID's own.
func (s *Store) EditPlaylist(ctx context.Context, userID, id, accessHash int64, e Edit) error {
	if e.Title != nil {
		title, err := checkTitle(*e.Title)
		if err != nil {
			return err
		}
		e.Title = &title
	}
	if e.About != nil {
		about, err := checkAbout(*e.About)
		if err != nil {
			return err
		}
		e.About = &about
	}
	for _, list := range []*[]int64{&e.Remove, &e.Add, &e.Order} {
		if *list = unique(*list); len(*list) > MaxPlaylistTracks {
			return ErrTooMany
		}
	}
	return s.inTx(ctx, "edit a playlist", func(tx *sql.Tx) error {
		// The edits of a playlist go one after the other.
		owner, err := lockPlaylist(ctx, tx, id, accessHash, "FOR UPDATE")
		if err != nil {
			return err
		}
		if owner != userID {
			return ErrPlaylist
		}
		if err := editTracks(ctx, tx, id, e); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"UPDATE music_playlists SET title = COALESCE(?, title), about = COALESCE(?, about), updated_at = ? WHERE id = ?",
			e.Title, e.About, s.now().UnixMilli(), id)
		return err
	})
}

func editTracks(ctx context.Context, tx *sql.Tx, id int64, e Edit) error {
	if len(e.Remove) == 0 && len(e.Add) == 0 && len(e.Order) == 0 {
		return nil
	}
	if err := checkTracks(ctx, tx, e.Add); err != nil {
		return err
	}
	for chunk := range slices.Chunk(e.Remove, batch) {
		if _, err := tx.ExecContext(ctx, "DELETE FROM music_playlist_tracks WHERE playlist_id = ? AND track_id IN ("+placeholders(len(chunk))+")", //nolint:gosec // only placeholders are joined into the query
			append([]any{id}, anys(chunk)...)...); err != nil {
			return err
		}
	}
	if len(e.Add) == 0 && len(e.Order) == 0 {
		return nil
	}
	has, err := queryIDs(ctx, tx, "SELECT track_id FROM music_playlist_tracks WHERE playlist_id = ? ORDER BY position", id)
	if err != nil {
		return err
	}
	list := unique(append(slices.Clone(has), e.Add...))
	if len(list) > MaxPlaylistTracks {
		return ErrTooMany
	}
	ordered := reorder(list, e.Order)
	if slices.Equal(ordered, list) {
		var last sql.NullInt64
		if err := tx.QueryRowContext(ctx, "SELECT MAX(position) FROM music_playlist_tracks WHERE playlist_id = ?", id).Scan(&last); err != nil {
			return err
		}
		return addTracks(ctx, tx, id, list[len(has):], last.Int64+1)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM music_playlist_tracks WHERE playlist_id = ?", id); err != nil {
		return err
	}
	return addTracks(ctx, tx, id, ordered, 0)
}

// reorder returns list with the tracks order names first, in its order.
func reorder(list, order []int64) []int64 {
	in := make(map[int64]bool, len(list))
	for _, id := range list {
		in[id] = true
	}
	out := make([]int64, 0, len(list))
	for _, id := range append(slices.Clone(order), list...) {
		if in[id] {
			in[id] = false
			out = append(out, id)
		}
	}
	return out
}

// addTracks writes tracks from position on.
func addTracks(ctx context.Context, tx *sql.Tx, id int64, tracks []int64, position int64) error {
	for chunk := range slices.Chunk(tracks, batch) {
		args := make([]any, 0, 3*len(chunk))
		for _, t := range chunk {
			args = append(args, id, t, position)
			position++
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO music_playlist_tracks (playlist_id, track_id, position) VALUES "+ //nolint:gosec // only placeholders are joined into the query
			strings.TrimSuffix(strings.Repeat("(?,?,?),", len(chunk)), ","), args...); err != nil {
			return err
		}
	}
	return nil
}

// checkTracks is ErrNotFound unless the registry has every one of tracks.
func checkTracks(ctx context.Context, tx *sql.Tx, tracks []int64) error {
	for chunk := range slices.Chunk(tracks, batch) {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM music_tracks WHERE id IN ("+placeholders(len(chunk))+")", anys(chunk)...).Scan(&n); err != nil {
			return err
		}
		if n != len(chunk) {
			return ErrNotFound
		}
	}
	return nil
}

// DeletePlaylist deletes the playlist of id and accessHash, which must be
// userID's own: it leaves every library.
func (s *Store) DeletePlaylist(ctx context.Context, userID, id, accessHash int64) error {
	return s.inTx(ctx, "delete a playlist", func(tx *sql.Tx) error {
		owner, err := lockPlaylist(ctx, tx, id, accessHash, "FOR UPDATE")
		if err != nil {
			return err
		}
		if owner != userID {
			return ErrPlaylist
		}
		return deletePlaylist(ctx, tx, id)
	})
}

func deletePlaylist(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM music_playlists WHERE id = ?", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM music_playlist_tracks WHERE playlist_id = ?", id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM music_library WHERE kind = ? AND item_id = ?", Playlist, id)
	return err
}

// lockPlaylist locks the row of a playlist and returns its owner. A wrong
// access hash is answered as a playlist that is not there, to its owner as
// well.
func lockPlaylist(ctx context.Context, tx *sql.Tx, id, accessHash int64, lock string) (int64, error) {
	var owner int64
	err := tx.QueryRowContext(ctx, "SELECT owner_id FROM music_playlists WHERE id = ? AND access_hash = ? "+lock, id, accessHash).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrPlaylist
	}
	return owner, err
}

// Playlist returns the playlist of id and accessHash.
func (s *Store) Playlist(ctx context.Context, id, accessHash int64) (*PlaylistInfo, error) {
	list, err := s.Playlists(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 || list[0].AccessHash != accessHash {
		return nil, ErrPlaylist
	}
	return list[0], nil
}

// Playlists returns the playlists of ids in their order; one that is not
// there is left out. It checks no access: the ids are of a library.
func (s *Store) Playlists(ctx context.Context, ids []int64) ([]*PlaylistInfo, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	// cover_state 1 is an album whose cover is stored
	// (migrate-20261221-music.sql).
	rows, err := s.db.QueryContext(ctx, "SELECT p.id, p.access_hash, p.owner_id, p.title, p.about, p.created_at, p.cover_photo, p.own_cover, p.cover_key,"+
		" IF(COUNT(l.track_id) = 0, '', LEFT(SHA2(CONCAT(COUNT(l.track_id), ':', GROUP_CONCAT(l.track_id ORDER BY l.position)), 256), 60)),"+ //nolint:gosec // only placeholders are joined into the query
		" COUNT(l.track_id), LEAST(COALESCE(SUM(t.duration), 0), 2147483647),"+
		" COALESCE((SELECT cl.track_id FROM music_playlist_tracks cl JOIN music_tracks ct ON ct.id = cl.track_id"+
		" JOIN music_albums ca ON ca.id = ct.album_id AND ca.cover_state = 1"+
		" WHERE cl.playlist_id = p.id ORDER BY cl.position LIMIT 1), 0)"+
		" FROM music_playlists p LEFT JOIN music_playlist_tracks l ON l.playlist_id = p.id LEFT JOIN music_tracks t ON t.id = l.track_id"+
		" WHERE p.id IN ("+placeholders(len(ids))+") GROUP BY p.id", anys(ids)...)
	if err != nil {
		return nil, fmt.Errorf("music library: playlists: %w", err)
	}
	defer rows.Close()
	byID := make(map[int64]*PlaylistInfo, len(ids))
	for rows.Next() {
		p := &PlaylistInfo{}
		if err := rows.Scan(&p.ID, &p.AccessHash, &p.OwnerID, &p.Title, &p.About, &p.CreatedAt, &p.Cover, &p.OwnCover, &p.CoverKey, &p.ContentKey, &p.TracksCount, &p.Duration, &p.CoverTrack); err != nil {
			return nil, fmt.Errorf("music library: playlists: %w", err)
		}
		byID[p.ID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: playlists: %w", err)
	}
	out := make([]*PlaylistInfo, 0, len(byID))
	for _, id := range ids {
		if p := byID[id]; p != nil {
			out = append(out, p)
		}
	}
	return out, nil
}

// PlaylistTracks returns the ids of at most limit tracks of a playlist
// after the first offset, in its order.
func (s *Store) PlaylistTracks(ctx context.Context, id int64, offset, limit int) ([]int64, error) {
	ids, err := queryIDs(ctx, s.db, "SELECT track_id FROM music_playlist_tracks WHERE playlist_id = ? ORDER BY position LIMIT ? OFFSET ?", id, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("music library: tracks of a playlist: %w", err)
	}
	return ids, nil
}

// PlaylistTitle is a playlist by its title.
type PlaylistTitle struct {
	ID    int64
	Title string
}

// PlaylistTitles returns the playlists in the library of userID, the last
// saved first, for a search among them.
func (s *Store) PlaylistTitles(ctx context.Context, userID int64) ([]PlaylistTitle, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT p.id, p.title FROM music_library l JOIN music_playlists p ON p.id = l.item_id WHERE l.user_id = ? AND l.kind = ? ORDER BY l.id DESC LIMIT ?",
		userID, Playlist, MaxIDs)
	if err != nil {
		return nil, fmt.Errorf("music library: titles of playlists: %w", err)
	}
	defer rows.Close()
	var out []PlaylistTitle
	for rows.Next() {
		var p PlaylistTitle
		if err := rows.Scan(&p.ID, &p.Title); err != nil {
			return nil, fmt.Errorf("music library: titles of playlists: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("music library: titles of playlists: %w", err)
	}
	return out, nil
}
