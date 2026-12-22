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

package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/teamgram-server/pkg/conf"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/userbox"
)

// musicConfig is the part of the bff config music needs.
type musicConfig struct {
	Mysql sqlx.Config
}

func musicCommand(args []string, configFile string, stdout io.Writer) error {
	if len(args) < 2 {
		return errUsage
	}
	var ids []int64
	switch rest := args[2:]; args[1] {
	case "library-stats":
		if len(rest) != 0 {
			return errUsage
		}
	case "find":
		if len(rest) == 0 {
			return errUsage
		}
	case "remove-track", "restore-track":
		if len(rest) == 0 {
			return errUsage
		}
		for _, a := range rest {
			id, err := strconv.ParseInt(a, 10, 64)
			if err != nil || id <= 0 {
				return errUsage
			}
			ids = append(ids, id)
		}
	default:
		return errUsage
	}
	var c musicConfig
	if err := conf.Load(configFile, &c); err != nil {
		return fmt.Errorf("config %s: %w", configFile, err)
	}
	db, err := userbox.Open(c.Mysql.DSN)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	switch args[1] {
	case "find":
		return findTracks(ctx, db, strings.Join(args[2:], " "), stdout)
	case "remove-track":
		return removeTracks(ctx, db, ids, stdout)
	case "restore-track":
		if err := musicfiles.Restore(ctx, db, ids); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%d track(s) restored; their files are fetched when somebody plays them\n", len(ids))
		return nil
	}
	st, err := musiclibrary.New(db).Stats(ctx)
	if err != nil {
		return err
	}
	names, err := userNames(ctx, db, st.Users)
	if err != nil {
		return err
	}
	return renderLibraryStats(stdout, st, names)
}

const maxFound = 100

func findTracks(ctx context.Context, db *sql.DB, words string, stdout io.Writer) error {
	list, err := musicfiles.Find(ctx, db, words, maxFound)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "TRACK\tPERFORMER\tTITLE\tALBUM\tLENGTH\tFILES\tREMOVED")
	for _, t := range list {
		removed := ""
		if !t.RemovedAt.IsZero() {
			removed = t.RemovedAt.UTC().Format("2006-01-02")
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%d:%02d\t%d\t%s\n", t.ID, t.Performer, t.Title, t.Album, t.Seconds/60, t.Seconds%60, t.Files, removed)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if len(list) == maxFound {
		fmt.Fprintf(stdout, "\nThe first %d; more words find fewer.\n", maxFound)
	}
	return nil
}

func removeTracks(ctx context.Context, db *sql.DB, ids []int64, stdout io.Writer) error {
	paths, err := musicfiles.Remove(ctx, db, ids, time.Now())
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%d track(s) removed: they are not played, shown as videos or fetched any more.\n", len(ids))
	if len(paths) != 0 {
		fmt.Fprintln(stdout, "The music service deletes these files within two hours; to delete them now, run in its container, in the music directory: rm -f "+strings.Join(paths, " "))
	}
	return nil
}

// userNames reads the names of the users of list.
func userNames(ctx context.Context, db *sql.DB, list []musiclibrary.UserFigures) (map[int64]string, error) {
	names := make(map[int64]string, len(list))
	if len(list) == 0 {
		return names, nil
	}
	ids := make([]any, len(list))
	for i, u := range list {
		ids[i] = u.UserID
	}
	rows, err := db.QueryContext(ctx, "SELECT id, first_name, last_name FROM users WHERE id IN (?"+strings.Repeat(",?", len(ids)-1)+")", ids...) //nolint:gosec // only placeholders are joined into the query
	if err != nil {
		return nil, fmt.Errorf("the names of the users: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id          int64
			first, last string
		)
		if err := rows.Scan(&id, &first, &last); err != nil {
			return nil, fmt.Errorf("the names of the users: %w", err)
		}
		names[id] = strings.TrimSpace(first + " " + last)
	}
	return names, rows.Err()
}

func renderLibraryStats(out io.Writer, st *musiclibrary.LibraryStats, names map[int64]string) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "USER\tNAME\tTRACKS\tHOURS\tYOUTUBE 128\tAAC 256\tLOSSLESS ~900\tPLAYS 30D\tTRACKS PLAYED 30D\tPLAYS OF SAVED")
	line := func(id, name string, f musiclibrary.Figures) {
		share := "-"
		if f.Plays > 0 {
			share = fmt.Sprintf("%.0f%%", 100*f.SavedShare())
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%.1f\t%s\t%s\t%s\t%d\t%d\t%s\n", id, name, f.Tracks, float64(f.Seconds)/3600,
			gigabytes(f.Bytes(musiclibrary.KbpsYouTube)), gigabytes(f.Bytes(musiclibrary.KbpsAAC256)), gigabytes(f.Bytes(musiclibrary.KbpsLossless)),
			f.Plays, f.PlayedTracks, share)
	}
	for _, u := range st.Users {
		line(fmt.Sprint(u.UserID), names[u.UserID], u.Figures)
	}
	line("all", "(each track once)", st.All)
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(out, "\nA library is the saved tracks and the tracks of the saved albums and of the playlists in it, each once. The sizes are estimates from the length.")
	if st.UnreadAlbums > 0 {
		fmt.Fprintf(out, "%d saved album(s) are not counted: nobody has opened them yet, so their track lists are not known.\n", st.UnreadAlbums)
	}
	return nil
}

func gigabytes(n int64) string { return fmt.Sprintf("%.2f GB", float64(n)/1e9) }
