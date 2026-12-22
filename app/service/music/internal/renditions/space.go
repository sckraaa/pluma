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

package renditions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// sweepEvery is how often the cache is kept in order.
	sweepEvery = time.Hour
	// orphanAge is how old a file without a row, or a row without a file,
	// must be before the sweep takes it for lost and not for one being
	// registered.
	orphanAge = time.Hour
	// partAge is how long nothing was written to an unfinished file whose
	// writer is gone.
	partAge = 15 * time.Minute
	// trimTo is the part of the limit, in percent, the sweep makes room
	// down to with files not handed out within Protected, so that a fetch
	// seldom has to.
	trimTo = 90
	// recheckBatch bounds the unavailable tracks looked for in one sweep.
	recheckBatch = 20
)

// reserve makes room for a file of size bytes and keeps it until written is
// called, which is once the file is registered or given up. The files not
// asked for the longest go first; those handed out within Protected are the
// last, and go too when nothing else is left: the limit of the disk is
// stronger (ADR 0077 §4).
func (f *cache) reserve(ctx context.Context, size int64) (written func(), err error) {
	f.space.Lock()
	defer f.space.Unlock()
	for {
		used, _, err := f.used(ctx)
		if err != nil {
			return nil, err
		}
		free, err := freeBytes(f.cfg.Dir)
		if err != nil {
			return nil, err
		}
		if used+f.reserved+size <= f.cfg.MaxBytes && free-f.reserved-size >= f.cfg.MinFreeBytes {
			break
		}
		evicted, err := f.evictOldest(ctx, 0)
		if err != nil {
			return nil, err
		}
		if !evicted {
			return nil, fmt.Errorf("%w: %d bytes wanted, %d used, %d being written, %d free on the disk", ErrNoSpace, size, used, f.reserved, free)
		}
	}
	f.reserved += size
	return func() {
		f.space.Lock()
		f.reserved -= size
		f.space.Unlock()
	}, nil
}

// used is what the files of the cache take and how many they are.
func (f *cache) used(ctx context.Context) (bytes, files int64, err error) {
	err = f.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(size), 0), COUNT(*) FROM music_renditions WHERE state = ? AND kind = ?", musicfiles.StateReady, f.kind.name).Scan(&bytes, &files)
	if err != nil {
		return 0, 0, fmt.Errorf("renditions: %w", err)
	}
	f.kind.metrics.bytes.Set(float64(bytes))
	f.kind.metrics.files.Set(float64(files))
	return bytes, files, nil
}

func freeBytes(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("renditions: the disk of the music directory: %w", err)
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// evictOldest evicts the file not handed out for the longest, and only one
// not handed out since before when that is not 0; false when there is none.
func (f *cache) evictOldest(ctx context.Context, before int64) (bool, error) {
	for {
		query, args := "SELECT "+renditionColumns+" WHERE state = ? AND kind = ?", []any{musicfiles.StateReady, f.kind.name}
		if before != 0 {
			query, args = query+" AND handed_at < ?", append(args, before)
		}
		r, err := scanRendition(f.db.QueryRowContext(ctx, query+" ORDER BY handed_at, document_id LIMIT 1", args...).Scan)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("renditions: %w", err)
		}
		reason := reasonAge
		if f.now().Sub(time.UnixMilli(r.handedAt)) < Protected {
			reason = reasonLimit
		}
		ok, err := f.evict(ctx, r, reason)
		if ok || err != nil {
			return ok, err
		}
		// Handed out since it was read: the next oldest.
	}
}

// evict takes the file out of the cache unless it was handed out since r was
// read; false then. The row goes first: the file is not handed out any more
// when it is removed.
func (f *cache) evict(ctx context.Context, r *Rendition, reason string) (bool, error) {
	ok, err := f.exec(ctx, "UPDATE music_renditions SET state = ?, ready_track_id = NULL, evicted_at = ? WHERE document_id = ? AND state = ? AND handed_at = ?",
		musicfiles.StateEvicted, f.millis(), r.DocumentID, musicfiles.StateReady, r.handedAt)
	if err != nil || !ok {
		return false, err
	}
	f.kind.metrics.evictions.Inc(reason)
	if err := os.Remove(filepath.Join(f.cfg.Dir, filepath.FromSlash(r.path))); err != nil && !errors.Is(err, os.ErrNotExist) {
		// The sweep removes it as a file without a row.
		return true, fmt.Errorf("renditions: %w", err)
	}
	return true, nil
}

// every runs job now and then once in period, until ctx is done.
func every(ctx context.Context, period time.Duration, job func(context.Context)) {
	t := time.NewTicker(period)
	defer t.Stop()
	for {
		job(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// sweep does each of the upkeeps; one that fails is logged and does not keep
// the others from running.
func (f *cache) sweep(ctx context.Context) {
	for _, job := range []struct {
		name string
		run  func(context.Context) error
	}{
		{"files without a row", f.sweepFiles},
		{"room", f.trim},
		{"old rows", f.purge},
	} {
		if err := job.run(ctx); err != nil && ctx.Err() == nil {
			logx.WithContext(ctx).Errorf("renditions: %s: the sweep of %s: %v", f.kind.name, job.name, err)
		}
	}
}

// Run keeps the cache in order until ctx is done.
func (f *Files) Run(ctx context.Context) { every(ctx, sweepEvery, f.sweep) }

func (f *Files) sweep(ctx context.Context) {
	f.cache.sweep(ctx)
	if err := f.recheck(ctx); err != nil && ctx.Err() == nil {
		logx.WithContext(ctx).Errorf("renditions: the unavailable tracks: %v", err)
	}
}

// sweepFiles removes the unfinished files whose writer is gone and the files
// no row names, and evicts the rows whose file is not there.
func (f *cache) sweepFiles(ctx context.Context) error {
	parts, err := os.ReadDir(f.tmp())
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range parts {
		if old, err := olderThan(e, f.now(), partAge); err != nil {
			errs = append(errs, err)
		} else if old && strings.HasSuffix(e.Name(), ".part") {
			errs = append(errs, os.Remove(filepath.Join(f.tmp(), e.Name())))
		}
	}

	ready := map[int64]*Rendition{}
	rows, err := f.db.QueryContext(ctx, "SELECT "+renditionColumns+" WHERE state = ? AND kind = ?", musicfiles.StateReady, f.kind.name)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRendition(rows.Scan)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		ready[r.DocumentID] = r
	}
	if err := rows.Err(); err != nil {
		return errors.Join(append(errs, err)...)
	}

	onDisk := map[int64]bool{}
	root, err := os.OpenRoot(f.root())
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		id, ours := f.kind.documentOf(e.Name())
		if e.IsDir() || !ours {
			return nil
		}
		if ready[id] != nil {
			onDisk[id] = true
			return nil
		}
		old, err := olderThan(e, f.now(), orphanAge)
		if err != nil || !old {
			return err
		}
		return root.Remove(path)
	})
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	if len(onDisk) == 0 && len(ready) > 0 {
		return errors.Join(append(errs, fmt.Errorf("none of the %d files is in %s: is its disk mounted?", len(ready), f.root()))...)
	}
	for id, r := range ready {
		if !onDisk[id] && f.now().Sub(r.CreatedAt) > orphanAge {
			_, err := f.evict(ctx, r, reasonLost)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// olderThan reports whether nothing was written to e for age; false for one
// that is gone meanwhile.
func olderThan(e fs.DirEntry, now time.Time, age time.Duration) (bool, error) {
	fi, err := e.Info()
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return now.Sub(fi.ModTime()) > age, nil
}

// trim makes room down to trimTo of the limit with the files not handed out
// within Protected.
func (f *cache) trim(ctx context.Context) error {
	f.space.Lock()
	defer f.space.Unlock()
	for {
		used, _, err := f.used(ctx)
		if err != nil {
			return err
		}
		if used <= f.cfg.MaxBytes/100*trimTo {
			return nil
		}
		evicted, err := f.evictOldest(ctx, f.now().Add(-Protected).UnixMilli())
		if err != nil || !evicted {
			return err
		}
	}
}

// purge forgets the files that left the cache long ago and the leases
// nobody let go.
func (f *cache) purge(ctx context.Context) error {
	now := f.now()
	_, err := f.exec(ctx, "DELETE FROM music_renditions WHERE state = ? AND evicted_at < ?", musicfiles.StateEvicted, now.Add(-keepEvicted).UnixMilli())
	_, lerr := f.exec(ctx, "DELETE FROM music_fetches WHERE lease_until < ?", now.Add(-time.Hour).UnixMilli())
	return errors.Join(err, lerr)
}

// recheck asks the source again for the tracks it had no recording of a day
// ago, a few at a time and only while no user waits for a turn. A track it
// has again loses the mark; its file is fetched when someone asks for it.
func (f *Files) recheck(ctx context.Context) error {
	var n int64
	if err := f.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM music_unavailable_tracks").Scan(&n); err != nil {
		return err
	}
	metricUnavailable.Set(float64(n))
	ids, err := f.dueRechecks(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		release, ok := f.engine.TryStreamSlot()
		if !ok {
			return nil
		}
		err := f.recheckTrack(ctx, id)
		release()
		if err != nil {
			return err
		}
	}
	return nil
}

func (f *Files) dueRechecks(ctx context.Context) ([]int64, error) {
	rows, err := f.db.QueryContext(ctx, "SELECT track_id FROM music_unavailable_tracks WHERE checked_at <= ? AND removed_at = 0 ORDER BY checked_at LIMIT ?",
		f.now().Add(-Recheck).UnixMilli(), recheckBatch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (f *Files) recheckTrack(ctx context.Context, trackID int64) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	alive, stop := f.watch(cancel)
	defer stop()
	s, err := f.openAny(ctx, trackID, alive)
	switch {
	case err == nil:
		s.Body.Close()
		_, err = f.exec(ctx, "DELETE FROM music_unavailable_tracks WHERE track_id = ? AND removed_at = 0", trackID)
		return err
	case errors.Is(err, engine.ErrNoSource), errors.Is(err, engine.ErrFormat):
		return f.mark(ctx, trackID)
	}
	return cause(ctx, err)
}
