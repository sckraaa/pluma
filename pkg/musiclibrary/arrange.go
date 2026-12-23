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
	"database/sql"
	"slices"
	"sort"
	"strings"
)

// movedTrack is a track of a list that was moved: added by the transfer, or
// there before it.
type movedTrack struct {
	id    int64
	added bool
}

// arrange returns the tracks of now with those a transfer added in the order
// of its list. What the person has put together stays as it is: only the
// added ones change their places.
//
// A list moved again finds most of its tracks there, in its own order; what
// was missing then goes between the same neighbours as in the list, and what
// the list got since goes to the end. A list moved for the first time among
// other tracks stays together where it was added, however many of its tracks
// were there.
func arrange(now []int64, list []movedTrack) []int64 {
	place := make(map[int64]int, len(now))
	for i, id := range now {
		place[id] = i
	}
	added := map[int64]bool{}
	for _, t := range list {
		if t.added {
			added[t.id] = true
		}
	}
	// ours are the tracks of the list that are there, each once, old the
	// places of those that were there before.
	var ours []int64
	var old []int
	seen := map[int64]bool{}
	for _, t := range list {
		if i, there := place[t.id]; there && !seen[t.id] {
			seen[t.id] = true
			ours = append(ours, t.id)
			if !added[t.id] {
				old = append(old, i)
			}
		}
	}
	inOrder := rising(old)
	others := 0 // the tracks that were there before
	for _, id := range now {
		if !added[id] {
			others++
		}
	}
	// Its own order is there when most of the list is, or when most of what
	// is there is of the list: a playlist that got less than half of it.
	if 2*len(inOrder) < len(ours) && 2*len(inOrder) <= others {
		return refill(now, ours, added)
	}
	anchors := make(map[int64]bool, len(inOrder))
	for _, i := range inOrder {
		anchors[now[i]] = true
	}
	// before and after are what goes next to an anchor, last what follows
	// the last one.
	before, after := map[int64][]int64{}, map[int64][]int64{}
	var last []int64
	var anchor int64
	for _, id := range ours {
		switch {
		case added[id]:
			last = append(last, id)
		case anchors[id]:
			if anchor == 0 {
				before[id] = last
			} else {
				after[anchor] = last
			}
			anchor, last = id, nil
		}
	}
	out := make([]int64, 0, len(now))
	for _, id := range now {
		if added[id] && seen[id] {
			continue
		}
		out = append(append(append(out, before[id]...), id), after[id]...)
	}
	return append(out, last...)
}

// refill puts the added ones of ours, in its order, into the places the added
// ones have in now.
func refill(now, ours []int64, added map[int64]bool) []int64 {
	next := slices.DeleteFunc(slices.Clone(ours), func(id int64) bool { return !added[id] })
	out := slices.Clone(now)
	for i, id := range now {
		if added[id] && len(next) > 0 {
			out[i], next = next[0], next[1:]
		}
	}
	return out
}

// rising returns the longest part of places that only grows.
func rising(places []int) []int {
	var ends []int // of the best parts of each length, as indexes of places
	from := make([]int, len(places))
	for i, p := range places {
		n := sort.Search(len(ends), func(k int) bool { return places[ends[k]] >= p })
		from[i] = -1
		if n > 0 {
			from[i] = ends[n-1]
		}
		if n == len(ends) {
			ends = append(ends, i)
		} else {
			ends[n] = i
		}
	}
	out := make([]int, len(ends))
	if len(ends) == 0 {
		return out
	}
	for i, k := ends[len(ends)-1], len(ends)-1; k >= 0; i, k = from[i], k-1 {
		out[k] = places[i]
	}
	return out
}

// arrangeMoved puts what the finished transfer t added into the order of its
// list.
func arrangeMoved(ctx context.Context, tx *sql.Tx, t *Transfer) error {
	rows, err := tx.QueryContext(ctx, "SELECT track_id, added FROM music_transfer_tracks WHERE transfer_id = ? AND state = ? AND track_id > 0 ORDER BY position", t.ID, transferMoved)
	if err != nil {
		return err
	}
	defer rows.Close()
	var list []movedTrack
	some := false
	for rows.Next() {
		var m movedTrack
		if err := rows.Scan(&m.id, &m.added); err != nil {
			return err
		}
		list = append(list, m)
		some = some || m.added
	}
	if err := rows.Err(); err != nil || !some {
		return err
	}
	if t.Favorites {
		return arrangeLiked(ctx, tx, t.UserID, list)
	}
	now, err := queryIDs(ctx, tx, "SELECT track_id FROM music_playlist_tracks WHERE playlist_id = ? ORDER BY position", t.PlaylistID)
	if err != nil {
		return err
	}
	want := arrange(now, list)
	if slices.Equal(now, want) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM music_playlist_tracks WHERE playlist_id = ?", t.PlaylistID); err != nil {
		return err
	}
	return addTracks(ctx, tx, t.PlaylistID, want, 0)
}

// arrangeLiked does it to the liked tracks. The order of a library is that of
// the ids of its rows, so the rows that change places are written anew with
// each other's ids. The albums, artists and playlists among them stay between
// their neighbours.
func arrangeLiked(ctx context.Context, tx *sql.Tx, userID int64, list []movedTrack) error {
	rows, err := tx.QueryContext(ctx, "SELECT id, kind, item_id, saved_at FROM music_library WHERE user_id = ? ORDER BY id FOR UPDATE", userID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		kind     Kind
		item, at int64
	}
	var ids, now []int64
	library := map[int64]row{} // a track by its id, another row by its own, negative
	for rows.Next() {
		var id int64
		var r row
		if err := rows.Scan(&id, &r.kind, &r.item, &r.at); err != nil {
			return err
		}
		key := r.item
		if r.kind != Track {
			key = -id
		}
		ids, now = append(ids, id), append(now, key)
		library[key] = r
	}
	if err := rows.Err(); err != nil {
		return err
	}
	want := arrange(now, list)
	var moved []int
	for i := range now {
		if now[i] != want[i] {
			moved = append(moved, i)
		}
	}
	for chunk := range slices.Chunk(moved, batch) {
		args := make([]any, len(chunk))
		for i, n := range chunk {
			args[i] = ids[n]
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM music_library WHERE id IN ("+placeholders(len(chunk))+")", args...); err != nil { //nolint:gosec // only placeholders are joined into the query
			return err
		}
	}
	for chunk := range slices.Chunk(moved, batch) {
		args := make([]any, 0, 5*len(chunk))
		for _, n := range chunk {
			r := library[want[n]]
			args = append(args, ids[n], userID, r.kind, r.item, r.at)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO music_library (id, user_id, kind, item_id, saved_at) VALUES "+ //nolint:gosec // only placeholders are joined into the query
			strings.TrimSuffix(strings.Repeat("(?,?,?,?,?),", len(chunk)), ","), args...); err != nil {
			return err
		}
	}
	return nil
}
