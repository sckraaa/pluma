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

package dao

import (
	"context"
	"slices"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/userbox"
)

// The music of a profile (account.saveMusic): the list is kept in
// user_saved_music, the top first by order2 and then by the row id, and its
// first track in users.saved_music_id, which userFull.saved_music shows.
// Desktop puts the track of userFull at the front of its list and reloads
// the first page (data/data_saved_music.cpp:202-231), so the two are
// written in one transaction and never differ.

const savedMusicListQuery = "SELECT saved_music_id, order2 FROM user_saved_music WHERE user_id = ? AND deleted = 0 ORDER BY order2 DESC, id DESC"

type savedMusicRow struct {
	Id    int64 `db:"saved_music_id"`
	Order int64 `db:"order2"`
}

// SavedMusicIdList returns the ids of the music of userId's profile, the
// top first.
func (d *Dao) SavedMusicIdList(ctx context.Context, userId int64) ([]int64, error) {
	var rows []savedMusicRow
	if err := d.DB.QueryRowsPartial(ctx, &rows, savedMusicListQuery, userId); err != nil {
		return nil, err
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.Id
	}
	return ids, nil
}

// placeSavedMusic returns list with id put at the top, or right after
// after when after is not 0, and whether that can be done: after must be
// in the list and must not be id itself.
func placeSavedMusic(list []int64, id, after int64) ([]int64, bool) {
	out := make([]int64, 0, len(list)+1)
	if after == 0 {
		out = append(out, id)
	} else if after == id || !slices.Contains(list, after) {
		return nil, false
	}
	for _, v := range list {
		if v != id {
			out = append(out, v)
		}
		if v == after {
			out = append(out, id)
		}
	}
	return out, true
}

// SaveMusic changes the music of userId's profile in one box transaction
// of the account. Without unsave the track id goes to the top of the list,
// or right after the track after when after is not 0, whether it was in
// the list or not: "adding an already added song will never re-add it,
// only move it to the top of the song list" (core.telegram.org/api/profile);
// the clients reorder the list with the same call (Desktop
// data/data_saved_music.cpp:170-200, iOS
// TelegramEngine/Peers/SavedMusic.swift:141-156). With unsave the track
// leaves the list. users.saved_music_id follows the first track.
//
// It returns false, with nothing changed, when after is not a track of the
// list: "the method will return false if the passed after_id isn't an audio
// currently on the profile" (core.telegram.org/method/account.saveMusic).
// A call that changes nothing (the track is where it is asked to be, or is
// not in the list when unsaved) returns true: iOS takes anything else for
// a failure (SavedMusic.swift:159, :194).
//
// Every device of the account gets updateUser about the account with seq
// (ADR 0020), as for a change of the Business profile: Desktop and Web
// read the full user again on it (api/api_updates.cpp:2265-2272,
// appProfileManager.ts:1888-1890) and with it the list. Other users get
// nothing: they read userFull when they open the profile.
func (d *Dao) SaveMusic(ctx context.Context, userId, id, after int64, unsave bool) (bool, error) {
	me, err := d.GetImmutableUser(ctx, userId, false)
	if err != nil {
		return false, err
	}
	self := me.ToSelfUser()

	var ok bool
	_, err = d.RunBox(ctx, userId, []string{genCacheUserDataCacheKey(userId)}, func(b *userbox.Box) error {
		ok = false
		var rows []savedMusicRow
		if err := b.Tx().QueryRowsPartial(&rows, savedMusicListQuery, userId); err != nil {
			return err
		}
		list := make([]int64, len(rows))
		orders := make(map[int64]int64, len(rows))
		for i, r := range rows {
			list[i] = r.Id
			orders[r.Id] = r.Order
		}

		var next []int64
		if unsave {
			next = slices.DeleteFunc(slices.Clone(list), func(v int64) bool { return v == id })
		} else {
			var placed bool
			if next, placed = placeSavedMusic(list, id, after); !placed {
				return nil
			}
		}
		ok = true
		if slices.Equal(list, next) {
			return nil
		}

		switch {
		case unsave:
			if _, err := b.Tx().Exec("UPDATE user_saved_music SET deleted = 1, order2 = 0 WHERE user_id = ? AND saved_music_id = ?", userId, id); err != nil {
				return err
			}
		case after == 0:
			// One row is enough: above the track that was the first.
			order := int64(1)
			if len(rows) > 0 {
				order = rows[0].Order + 1
			}
			if err := putSavedMusic(b, userId, id, order); err != nil {
				return err
			}
		default:
			// A track put between two others: the list is numbered again,
			// from its length down to 1, and only the rows whose number
			// changes are written. Lists are short.
			for i, v := range next {
				order := int64(len(next) - i)
				if old, saved := orders[v]; saved && old == order && v != id {
					continue
				}
				if err := putSavedMusic(b, userId, v, order); err != nil {
					return err
				}
			}
		}

		var first int64
		if len(next) > 0 {
			first = next[0]
		}
		if _, err := b.Tx().Exec("UPDATE users SET saved_music_id = ? WHERE id = ? AND saved_music_id <> ?", first, userId, first); err != nil {
			return err
		}
		return d.EmitSeqUpdate(b, mtproto.MakeTLUpdateUser(&mtproto.Update{UserId: userId}).To_Update(), []*mtproto.User{self}, nil)
	})
	if err != nil {
		return false, err
	}
	return ok, nil
}

// putSavedMusic writes the track id of userId's list with its order,
// whether its row is new, was taken off the list or is in it.
func putSavedMusic(b *userbox.Box, userId, id, order int64) error {
	_, err := b.Tx().Exec("INSERT INTO user_saved_music (user_id, saved_music_id, order2) VALUES (?, ?, ?) AS new"+
		" ON DUPLICATE KEY UPDATE order2 = new.order2, deleted = 0", userId, id, order)
	return err
}
