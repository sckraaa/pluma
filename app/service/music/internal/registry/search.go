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
	"strconv"
	"strings"

	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicquery"
)

// Search returns the records whose names have every one of words
// (musicquery.KeyWords), or the start of a word for it: at most limit of a
// kind, those with the shortest names first, as rows to be ranked whose ID
// is the id of the registry. With a user only what is in their library is
// looked at. The engine is not asked.
func (r *Registry) Search(ctx context.Context, words []string, user int64, limit int) (musicquery.Results, error) {
	var out musicquery.Results
	if len(words) == 0 {
		return out, nil
	}
	err := errors.Join(
		r.searchRows(ctx, "x.title, COALESCE(NULLIF(x.credits, ''), x.performer), COALESCE(a.title, ''), x.duration FROM music_tracks x LEFT JOIN music_albums a ON a.id = x.album_id",
			musiclibrary.Track, words, user, limit, func(rows *sql.Rows) error {
				var (
					id int64
					s  musicquery.Song
				)
				err := rows.Scan(&id, &s.Title, &s.Artist, &s.Album, &s.Duration)
				s.ID = strconv.FormatInt(id, 10)
				out.Songs = append(out.Songs, s)
				return err
			}),
		r.searchRows(ctx, "x.title, x.performer, x.tracks_count, x.year FROM music_albums x",
			musiclibrary.Album, words, user, limit, func(rows *sql.Rows) error {
				var (
					id int64
					a  musicquery.Album
				)
				err := rows.Scan(&id, &a.Name, &a.Artist, &a.SongCount, &a.Year)
				a.ID = strconv.FormatInt(id, 10)
				out.Albums = append(out.Albums, a)
				return err
			}),
		r.searchRows(ctx, "x.name FROM music_artists x",
			musiclibrary.Artist, words, user, limit, func(rows *sql.Rows) error {
				var (
					id int64
					a  musicquery.Artist
				)
				err := rows.Scan(&id, &a.Name)
				a.ID = strconv.FormatInt(id, 10)
				out.Artists = append(out.Artists, a)
				return err
			}),
	)
	if err != nil {
		return musicquery.Results{}, err
	}
	return out, nil
}

// searchRows calls scan for the rows of a table x found by its search_key;
// from is the columns after x.id and the tables.
func (r *Registry) searchRows(ctx context.Context, from string, kind musiclibrary.Kind, words []string, user int64, limit int, scan func(*sql.Rows) error) error {
	var (
		query strings.Builder
		args  []any
	)
	query.WriteString("SELECT x.id, " + from)
	if user != 0 {
		query.WriteString(" JOIN music_library l ON l.user_id = ? AND l.kind = ? AND l.item_id = x.id")
		args = append(args, user, kind)
	}
	for i, w := range words {
		if i == 0 {
			query.WriteString(" WHERE ")
		} else {
			query.WriteString(" AND ")
		}
		// A word is letters and digits (musicquery.SearchKey): no wildcard
		// of LIKE can be in it.
		query.WriteString("(x.search_key LIKE CONCAT(?, '%') OR x.search_key LIKE CONCAT('% ', ?, '%'))")
		args = append(args, w, w)
	}
	if kind == musiclibrary.Album {
		// An upload is a track, its album is only for the picture.
		query.WriteString(" AND x.engine_id NOT LIKE '" + UploadPrefix + "%'")
	}
	query.WriteString(" ORDER BY CHAR_LENGTH(x.search_key), x.id LIMIT ?")
	rows, err := r.db.QueryContext(ctx, query.String(), append(args, limit)...)
	if err != nil {
		return fmt.Errorf("registry: search: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return fmt.Errorf("registry: search: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("registry: search: %w", err)
	}
	return nil
}
