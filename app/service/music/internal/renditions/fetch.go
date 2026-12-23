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
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// bookTimeout bounds the statements that must run though the fetch
	// they belong to ended.
	bookTimeout = 10 * time.Second
	// transfers is how many times a recording is read before a fetch that
	// breaks off fails.
	transfers = 2
	// probes is how many tracks fetched before are tried to tell whether
	// the source works.
	probes = 2
	// maxEngineIDs bounds the ids of a track the engine is asked by.
	maxEngineIDs = 5
)

var (
	errLeaseLost = errors.New("renditions: another process holds the track")
	errStalled   = errors.New("renditions: the source stopped sending")
	errShort     = errors.New("renditions: the recording broke off")
	errTooLarge  = errors.New("renditions: the recording is over the limit of a file")
)

// fetch fetches the track from the source into the cache. It returns nil
// once the track has a file, whoever fetched it.
func (f *cache) fetch(trackID int64) error {
	start := f.now()
	ctx, cancel := context.WithTimeoutCause(f.ctx, f.timing.total, errStalled)
	defer cancel()
	done, err := f.fetchLeased(ctx, trackID)
	if errors.Is(err, engine.ErrLimited) || errors.Is(err, clips.ErrLimited) {
		f.spare.refused(f.now())
	}
	switch {
	case err == nil && !done:
		return nil // another process fetched it
	case err == nil:
		f.kind.metrics.fetches.Inc("ok")
		f.kind.metrics.seconds.ObserveFloat(f.now().Sub(start).Seconds())
		return nil
	case f.ctx.Err() != nil:
		f.kind.metrics.fetches.Inc("interrupted")
		return fmt.Errorf("%w: the service is stopping", ErrUnavailable)
	case errors.Is(err, ErrGone):
		f.kind.metrics.fetches.Inc("gone")
		logx.Infof("renditions: track %d has no %s at the source: %v", trackID, f.kind.name, err)
		return err
	case errors.Is(err, ErrNoSpace):
		f.kind.metrics.fetches.Inc("no_space")
	case errors.Is(err, ErrUnavailable):
		f.kind.metrics.fetches.Inc("unavailable")
		logx.Infof("renditions: the %s of track %d not fetched: %v", f.kind.name, trackID, err)
		return err
	default:
		f.kind.metrics.fetches.Inc("error")
	}
	logx.Errorf("renditions: the %s of track %d not fetched: %v", f.kind.name, trackID, err)
	return err
}

// fetchLeased takes the lease of the track, waiting while another process
// holds it, and fetches the track. It returns false without an error when
// the track got a file meanwhile.
func (f *cache) fetchLeased(ctx context.Context, trackID int64) (bool, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return false, fmt.Errorf("renditions: %w", err)
	}
	owner := hex.EncodeToString(id[:])
	for {
		ok, err := f.acquire(ctx, trackID, owner)
		if err != nil {
			return false, err
		}
		// Looked at with the lease held or not: the holder before may just
		// have finished.
		r, rerr := f.ready(ctx, trackID)
		gone, gerr := f.source.gone(ctx, trackID)
		if ok {
			defer f.letGo(trackID, owner)
		}
		switch {
		case rerr != nil || gerr != nil:
			return false, errors.Join(rerr, gerr)
		case r != nil:
			return false, nil
		case gone:
			return false, ErrGone
		}
		if ok {
			break
		}
		select {
		case <-time.After(f.timing.poll):
		case <-ctx.Done():
			return false, fmt.Errorf("%w: %w", ErrUnavailable, context.Cause(ctx))
		}
	}

	ctx, cancel := context.WithCancelCause(ctx)
	renewed := make(chan struct{})
	go func() {
		defer close(renewed)
		f.renew(ctx, trackID, owner, cancel)
	}()
	defer func() {
		cancel(nil)
		<-renewed
	}()

	release, err := f.source.slot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	for attempt := 1; ; attempt++ {
		err = f.transfer(ctx, cancel, trackID, owner)
		if err == nil {
			return true, nil
		}
		if attempt == transfers || ctx.Err() != nil || !errors.Is(err, errShort) {
			return false, err
		}
	}
}

// acquire takes the lease of the track for owner; false while another holds
// it.
func (f *cache) acquire(ctx context.Context, trackID int64, owner string) (bool, error) {
	now := f.millis()
	until := now + f.timing.lease.Milliseconds()
	ok, err := f.exec(ctx, "INSERT IGNORE INTO music_fetches (track_id, kind, owner, lease_until, started_at) VALUES (?, ?, ?, ?, ?)",
		trackID, f.kind.name, owner, until, now)
	if ok || err != nil {
		return ok, err
	}
	return f.exec(ctx, "UPDATE music_fetches SET owner = ?, lease_until = ?, started_at = ? WHERE track_id = ? AND kind = ? AND lease_until <= ?",
		owner, until, now, trackID, f.kind.name, now)
}

// renew keeps the lease until ctx ends; a lease that is lost ends ctx.
func (f *cache) renew(ctx context.Context, trackID int64, owner string, cancel context.CancelCauseFunc) {
	t := time.NewTicker(f.timing.renew)
	defer t.Stop()
	until := f.now().Add(f.timing.lease)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		next := f.now().Add(f.timing.lease)
		ok, err := f.exec(ctx, "UPDATE music_fetches SET lease_until = ? WHERE track_id = ? AND kind = ? AND owner = ?",
			next.UnixMilli(), trackID, f.kind.name, owner)
		switch {
		case ok:
			until = next
		case err == nil, f.now().After(until):
			cancel(errLeaseLost)
			return
		}
	}
}

// letGo gives the lease up, also when the service stops: the next process
// need not wait for it to run out.
func (f *cache) letGo(trackID int64, owner string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(f.ctx), bookTimeout)
	defer cancel()
	if _, err := f.exec(ctx, "DELETE FROM music_fetches WHERE track_id = ? AND kind = ? AND owner = ?", trackID, f.kind.name, owner); err != nil {
		logx.Errorf("renditions: the lease of track %d: %v", trackID, err)
	}
}

// watch ends ctx through cancel when nothing arrived from the source for
// timing.stall; alive puts it off.
func (f *cache) watch(cancel context.CancelCauseFunc) (alive func(), stop func()) {
	t := time.AfterFunc(f.timing.stall, func() { cancel(errStalled) })
	return func() { t.Reset(f.timing.stall) }, func() { t.Stop() }
}

// transfer takes the recording of the track from the source once and stores
// it.
func (f *cache) transfer(ctx context.Context, cancel context.CancelCauseFunc, trackID int64, owner string) error {
	alive, stop := f.watch(cancel)
	defer stop()
	s, err := f.source.open(ctx, trackID, alive)
	if err != nil {
		return cause(ctx, err)
	}
	defer s.Body.Close()
	switch {
	case s.Size <= 0:
		// The engine always says it (summary.md, "Реклама"); without it a
		// recording cut short could not be told from a whole one.
		return fmt.Errorf("%w: a recording of unknown length", ErrUnavailable)
	case s.Size > f.cfg.MaxFileBytes || s.Size > f.cfg.MaxBytes:
		return errors.Join(fmt.Errorf("%w: %w: %d bytes", ErrGone, errTooLarge, s.Size), f.source.mark(ctx, trackID))
	}
	written, err := f.reserve(ctx, s.Size)
	if err != nil {
		return err
	}
	defer written()

	part := filepath.Join(f.tmp(), owner+".part")
	defer func() { _ = os.Remove(part) }() // moved away when all went well
	info, err := f.write(part, s, alive)
	switch {
	case errors.Is(err, errNotWhole):
		// The bytes came in full and are not in the format: such a recording
		// cannot be played on every client (ADR 0077 §4).
		return errors.Join(fmt.Errorf("%w: %w", ErrGone, err), f.source.mark(ctx, trackID))
	case err != nil:
		return cause(ctx, err)
	}
	if s.prepare != nil {
		s.prepare(ctx, info)
		alive()
	}
	return cause(ctx, f.register(ctx, trackID, owner, part, s.Size, info))
}

// cause is err with the reason ctx ended, if it did.
func cause(ctx context.Context, err error) error {
	if err == nil || ctx.Err() == nil {
		return err
	}
	return fmt.Errorf("%w: %w: %w", ErrUnavailable, context.Cause(ctx), err)
}

// write writes the recording to path and checks that it is whole.
func (f *cache) write(path string, s *incoming, alive func()) (*media, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("renditions: %w", err)
	}
	defer file.Close()
	n, err := io.Copy(file, &aliveReader{r: io.LimitReader(s.Body, s.Size), alive: alive})
	var pe *os.PathError
	switch {
	case errors.As(err, &pe):
		return nil, fmt.Errorf("renditions: %w", err)
	case err != nil:
		return nil, fmt.Errorf("%w: %w: %v", ErrUnavailable, errShort, err)
	case n != s.Size:
		return nil, fmt.Errorf("%w: %w: %d bytes of %d", ErrUnavailable, errShort, n, s.Size)
	}
	if err := file.Sync(); err != nil {
		return nil, fmt.Errorf("renditions: %w", err)
	}
	info, err := f.source.inspect(file, s.Size)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("renditions: %w", err)
	}
	return info, nil
}

// aliveReader calls alive with every read that brought something.
type aliveReader struct {
	r     io.Reader
	alive func()
}

func (a *aliveReader) Read(p []byte) (int, error) {
	n, err := a.r.Read(p)
	if n > 0 {
		a.alive()
	}
	return n, err
}

// register moves the file into its place and makes it the track's: a new
// document. The file is there before the row, so a row never names a file
// that was not written; a file without its row (a crash between the two) is
// removed by sweep.
func (f *cache) register(ctx context.Context, trackID int64, owner, part string, size int64, info *media) error {
	id, err := f.ids.NextId(ctx)
	if err != nil {
		return fmt.Errorf("renditions: an id for a document: %w", err)
	}
	hash, err := accessHash(f.kind.storage)
	if err != nil {
		return err
	}
	name := f.kind.path(id)
	path := filepath.Join(f.cfg.Dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("renditions: %w", err)
	}
	if err := os.Rename(part, path); err != nil {
		return fmt.Errorf("renditions: %w", err)
	}
	if err := f.insert(ctx, trackID, owner, id, hash, name, size, info); err != nil {
		// Whether a commit that failed was applied is not known: a row
		// left without its file is found out by hand.
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func (f *cache) insert(ctx context.Context, trackID int64, owner string, id, hash int64, name string, size int64, info *media) error {
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("renditions: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var held string
	if err := tx.QueryRowContext(ctx, "SELECT owner FROM music_fetches WHERE track_id = ? AND kind = ? FOR UPDATE", trackID, f.kind.name).Scan(&held); err != nil {
		return fmt.Errorf("renditions: the lease of track %d: %w", trackID, err)
	}
	if held != owner {
		return fmt.Errorf("%w: %w", ErrUnavailable, errLeaseLost)
	}
	now := f.millis()
	bitrate := int64(0)
	if info.seconds > 0 {
		bitrate = int64(math.Round(float64(size) * 8 / info.seconds / 1000))
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO music_renditions (document_id, access_hash, track_id, kind, codec, bitrate, duration, path, size, state, ready_track_id, created_at, handed_at, width, height, cover_photo_id, preview)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, hash, trackID, f.kind.name, f.kind.codec, bitrate, int64(math.Round(info.seconds)), name, size, musicfiles.StateReady, trackID, now, now,
		info.width, info.height, info.previewID, info.preview); err != nil {
		return fmt.Errorf("renditions: %w", err)
	}
	// Removed for good while its recording came: the row is locked, so a
	// removal that comes after this commit finds the file.
	var removed int64
	switch err := tx.QueryRowContext(ctx, "SELECT removed_at FROM music_unavailable_tracks WHERE track_id = ? FOR UPDATE", trackID).Scan(&removed); {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return fmt.Errorf("renditions: %w", err)
	case removed != 0:
		return fmt.Errorf("%w: the track was removed", ErrGone)
	case f.kind.name == KindYT:
		if _, err := tx.ExecContext(ctx, "DELETE FROM music_unavailable_tracks WHERE track_id = ?", trackID); err != nil {
			return fmt.Errorf("renditions: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("renditions: %w", err)
	}
	return nil
}

// accessHash makes the access hash of a document as dfs makes those of
// uploaded files: the type of the storage in the high half
// (GetStorageFileTypeConstructor of dfs: storage.filePartial for an m4a,
// storage.fileMp4 for an mp4), and 32 random bits.
func accessHash(storage int32) (int64, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, fmt.Errorf("renditions: %w", err)
	}
	return int64(storage)<<32 | int64(binary.BigEndian.Uint32(b[:])), nil
}

// slot takes a turn at the source, which the music videos share.
func (f *Files) slot(ctx context.Context) (func(), error) {
	release, err := f.engine.StreamSlot(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return release, nil
}

func (f *Files) inspect(r io.ReaderAt, size int64) (*media, error) { return inspectAudio(r, size) }

// open asks the source for the recording of the track. The word that there
// is none is taken only when it was given at least twice, by every id the
// engine knows the track by and after the catalog was searched for it again,
// and while the source plays another track, asked for after this one was
// refused: the engine answers "no source" too when its helper is
// away for a moment, when YouTube is out of reach and for an id it forgot.
// The track is then marked and ErrGone returned.
func (f *Files) open(ctx context.Context, trackID int64, alive func()) (*incoming, error) {
	ids, err := f.reg.TrackEngineIDs(ctx, trackID)
	if errors.Is(err, registry.ErrUnavailable) {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if video, ok := strings.CutPrefix(id, registry.UploadPrefix); ok {
			return f.openUpload(ctx, trackID, video)
		}
	}
	if len(ids) == 0 {
		// The engine has no such track, so there is nothing to ask it twice.
		s, err := f.openFound(ctx, trackID)
		if errors.Is(err, engine.ErrNoSource) {
			return nil, errors.Join(fmt.Errorf("%w: %w", ErrGone, err), f.mark(ctx, trackID))
		}
		if err != nil {
			return nil, err
		}
		return &incoming{Stream: s}, nil
	}
	s, err := f.openTwice(ctx, trackID, alive)
	if err != nil {
		return nil, err
	}
	return &incoming{Stream: s}, nil
}

// openUpload asks for the sound of an upload of YouTube: there is one place
// to ask, and its word that the upload is gone is taken at once.
func (f *Files) openUpload(ctx context.Context, trackID int64, video string) (*incoming, error) {
	if f.uploads == nil {
		return nil, fmt.Errorf("%w: no source of uploads", ErrUnavailable)
	}
	s, err := f.uploads.Sound(ctx, video)
	switch {
	case err == nil:
		return &incoming{Stream: s}, nil
	case errors.Is(err, clips.ErrGone):
		return nil, errors.Join(fmt.Errorf("%w: %w", ErrGone, err), f.mark(ctx, trackID))
	}
	return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
}

func (f *Files) openTwice(ctx context.Context, trackID int64, alive func()) (*engine.Stream, error) {
	s, err := f.openAny(ctx, trackID, alive)
	if !errors.Is(err, engine.ErrNoSource) {
		return s, f.opened(ctx, trackID, err)
	}
	refused := f.now()
	select {
	case <-time.After(f.timing.secondLook):
	case <-ctx.Done():
		return nil, err
	}
	alive()
	if ferr := f.reg.FindTrackAgain(ctx, trackID); ferr != nil {
		if errors.Is(ferr, registry.ErrUnavailable) {
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, ferr)
		}
		return nil, ferr
	}
	s, err = f.openAny(ctx, trackID, alive)
	if !errors.Is(err, engine.ErrNoSource) {
		return s, f.opened(ctx, trackID, err)
	}
	works, perr := f.sourceWorks(ctx, trackID, refused, alive)
	if perr != nil {
		return nil, perr
	}
	if !works {
		return nil, fmt.Errorf("%w: no source, and no other track shows that the source works", ErrUnavailable)
	}
	// Ids the search found anew were asked by only once, and one refusal
	// may be the engine's own trouble with its helper.
	if s, err = f.openAny(ctx, trackID, alive); !errors.Is(err, engine.ErrNoSource) {
		return s, f.opened(ctx, trackID, err)
	}
	if s, err = f.openFound(ctx, trackID); !errors.Is(err, engine.ErrNoSource) {
		return s, err
	}
	return nil, errors.Join(fmt.Errorf("%w: %w", ErrGone, err), f.mark(ctx, trackID))
}

// openFound asks YouTube itself for the recording of a track the engine gives
// none of: a list moved from another service has tracks the engine does not
// know, or knows of another length only. ErrNoSource is the word that YouTube
// has none either.
func (f *Files) openFound(ctx context.Context, trackID int64) (*engine.Stream, error) {
	if f.uploads == nil {
		return nil, engine.ErrNoSource
	}
	video, err := f.reg.FindVideo(ctx, trackID)
	if errors.Is(err, registry.ErrUnavailable) {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if err != nil {
		return nil, err
	}
	if video == "" {
		return nil, engine.ErrNoSource
	}
	s, err := f.uploads.Sound(ctx, video)
	switch {
	case err == nil:
		return s, nil
	case errors.Is(err, clips.ErrGone):
		return nil, fmt.Errorf("%w: %w", engine.ErrNoSource, err)
	}
	return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
}

// opened turns the error of an attempt that gave no "no source" into one of
// this package.
func (f *Files) opened(ctx context.Context, trackID int64, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, engine.ErrFormat):
		// A recording in another format is none for the clients (ADR 0077
		// §4), and it did come from the source.
		return errors.Join(fmt.Errorf("%w: %w", ErrGone, err), f.mark(ctx, trackID))
	case errors.Is(err, engine.ErrUnavailable):
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return err
}

// openAny asks for the track by each id of the engine in turn.
func (f *Files) openAny(ctx context.Context, trackID int64, alive func()) (*engine.Stream, error) {
	ids, err := f.reg.TrackEngineIDs(ctx, trackID)
	if err != nil {
		return nil, err
	}
	none := engine.ErrNoSource
	for _, id := range ids[:min(len(ids), maxEngineIDs)] {
		alive()
		asked := f.now()
		s, err := f.engine.OpenStream(ctx, id)
		switch {
		case err == nil:
			f.sourceWorked(asked)
			return s, nil
		case errors.Is(err, engine.ErrFormat):
			none = err
		case !errors.Is(err, engine.ErrNoSource):
			return nil, err
		}
	}
	return nil, none
}

// sourceWorked keeps when the source was asked for a recording it gave.
func (f *Files) sourceWorked(asked time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if asked.After(f.lastOK) {
		f.lastOK = asked
	}
}

// sourceWorks tells whether the source gives recordings after the moment it
// refused one: it gave one it was asked for since, or it gives one of the
// tracks fetched last, which is asked for and not read. What it gave before
// proves nothing: a source that goes away refuses the next track at once.
func (f *Files) sourceWorks(ctx context.Context, except int64, refused time.Time, alive func()) (bool, error) {
	f.mu.Lock()
	since := f.lastOK.After(refused)
	f.mu.Unlock()
	if since {
		return true, nil
	}
	rows, err := f.db.QueryContext(ctx,
		"SELECT track_id FROM music_renditions WHERE track_id <> ? AND kind = ? GROUP BY track_id ORDER BY MAX(created_at) DESC LIMIT ?", except, KindYT, probes)
	if err != nil {
		return false, fmt.Errorf("renditions: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return false, fmt.Errorf("renditions: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("renditions: %w", err)
	}
	for _, id := range ids {
		s, err := f.openAny(ctx, id, alive)
		switch {
		case err == nil:
			s.Body.Close()
			return true, nil
		case errors.Is(err, engine.ErrFormat):
			return true, nil
		case !errors.Is(err, engine.ErrNoSource):
			return false, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
	}
	return false, nil
}

// mark marks the track as one the source has no recording of.
func (f *Files) mark(ctx context.Context, trackID int64) error {
	now := f.millis()
	_, err := f.exec(ctx, "INSERT INTO music_unavailable_tracks (track_id, since, checked_at) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE checked_at = VALUES(checked_at)",
		trackID, now, now)
	return err
}
