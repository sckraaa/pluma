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

// Package renditions keeps the audio files of the tracks (task 135, ADR
// 0077 §4): a bounded cache on disk of whole recordings, each an immutable
// document of Pluma.
//
// A track without a file is fetched from the source through the engine,
// once for however many requests ask for it, by a lease in MySQL also across
// a restart or two processes of the service. A request waits for the fetch a
// little and is then told to ask again, while the fetch goes on: about one
// cold start in six takes 7 to 11 seconds
// (music-prototype eval/youtube/summary.md).
//
// The bytes under an id never change: a track fetched again after its file
// left the cache is a new document.
package renditions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/pkg/musicfiles"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// KindYT is the kind of every file of the first release: the sound of
	// YouTube.
	KindYT = "yt"
	// CodecAAC is its codec.
	CodecAAC = "aac"

	// Protected is how long a file handed out is kept while the disk
	// limit allows, so that a track does not break off while it plays.
	Protected = 24 * time.Hour
	// Recheck is when a track the source had no recording of is asked for
	// again.
	Recheck = 24 * time.Hour
	// keepEvicted is how long the row of a file that left the cache is
	// kept.
	keepEvicted = 30 * 24 * time.Hour
)

var (
	// ErrPreparing is a track whose file is still being fetched.
	ErrPreparing = errors.New("renditions: the file is being fetched")
	// ErrGone is a track the source has no recording of.
	ErrGone = errors.New("renditions: the source has no recording of the track")
	// ErrUnavailable is a source that cannot be asked now.
	ErrUnavailable = errors.New("renditions: the source does not answer")
	// ErrNoSpace is a disk that has no room for the file.
	ErrNoSpace = errors.New("renditions: no room on the disk")
)

// Config is Renditions of music.yaml.
type Config struct {
	// Dir is the music directory; the files are in its renditions/. dfs
	// reads the same directory (Music.Dir of dfs.yaml).
	Dir string
	// MaxBytes bounds the files kept.
	MaxBytes int64 `json:",default=21474836480"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// MinFreeBytes is what must stay free on the disk of Dir.
	MinFreeBytes int64 `json:",default=1073741824"` //nolint:staticcheck // as above
	// MaxFileBytes bounds one file: at 128 kbit/s 512 MiB are nine hours.
	MaxFileBytes int64 `json:",default=536870912"` //nolint:staticcheck // as above
	// Wait is how long a request waits for a fetch.
	Wait time.Duration `json:",default=8s"` //nolint:staticcheck // as above
}

// IDs gives the ids of the documents.
type IDs interface {
	NextId(ctx context.Context) (int64, error)
}

// Rendition is a file of a track.
type Rendition struct {
	DocumentID int64
	AccessHash int64
	Size       int64
	// Duration is the length of the file in seconds, 0 when it did not say.
	Duration     int32
	CoverPhotoID int64
	CreatedAt    time.Time

	path     string
	handedAt int64
}

// Files is the cache. It is safe for concurrent use.
type Files struct {
	cfg    Config
	db     *sql.DB
	engine *engine.Client
	reg    *registry.Registry
	ids    IDs
	now    func() time.Time
	timing timing

	// ctx ends the fetches when the service stops.
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	stopped bool
	flights map[int64]*flight
	// lastOK is when the source last gave a recording.
	lastOK time.Time

	space    sync.Mutex // held while room is made for a file
	reserved int64      // the bytes of the files being written; guarded by space
}

// timing are the times of a fetch, shorter in the tests.
type timing struct {
	// lease is how long a fetch holds a track without renewing; renew is
	// how often it renews, poll how often one that waits for another
	// holder looks.
	lease, renew, poll time.Duration
	// total bounds a fetch, stall the time without a byte: the source
	// may take 45 s to give its helper a turn and twice 15 s to find the
	// sound (its yt-dlp-shim/app.py, GATE_WAIT_SEC and _run_with_client).
	total, stall time.Duration
	// secondLook is the wait before a source that had no recording is
	// asked again.
	secondLook time.Duration
	// works is how recent a recording must be to show that the source
	// works.
	works time.Duration
}

var defaultTiming = timing{
	lease:      20 * time.Second,
	renew:      5 * time.Second,
	poll:       300 * time.Millisecond,
	total:      15 * time.Minute,
	stall:      90 * time.Second,
	secondLook: 2 * time.Second,
	works:      10 * time.Minute,
}

// flight is a fetch of a track the requests of this process wait for.
type flight struct {
	done chan struct{}
	err  error // once done is closed
}

// New returns the cache in c.Dir over db, filled through e with the tracks
// of r.
func New(c Config, db *sql.DB, e *engine.Client, r *registry.Registry, ids IDs) (*Files, error) {
	if c.Dir == "" || c.MaxBytes <= 0 || c.MaxFileBytes <= 0 || c.MinFreeBytes < 0 || c.Wait <= 0 {
		return nil, fmt.Errorf("renditions: dir %q, limits %d, %d, %d, wait %v", c.Dir, c.MaxBytes, c.MaxFileBytes, c.MinFreeBytes, c.Wait)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &Files{
		cfg:     c,
		db:      db,
		engine:  e,
		reg:     r,
		ids:     ids,
		now:     time.Now,
		timing:  defaultTiming,
		ctx:     ctx,
		cancel:  cancel,
		flights: map[int64]*flight{},
	}
	// Both are on the disk of Dir, so that a file is moved into its place
	// at once.
	for _, dir := range []string{f.root(), f.tmp()} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			cancel()
			return nil, fmt.Errorf("renditions: %w", err)
		}
	}
	metricCacheLimit.Set(float64(c.MaxBytes))
	return f, nil
}

func (f *Files) root() string { return filepath.Join(f.cfg.Dir, musicfiles.RenditionsDir) }

func (f *Files) tmp() string { return filepath.Join(f.cfg.Dir, "tmp") }

func (f *Files) millis() int64 { return f.now().UnixMilli() }

// Stop ends the fetches, letting go of their tracks, and waits for them.
func (f *Files) Stop() {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
	f.cancel()
	f.wg.Wait()
}

// Get returns the file of the track of trackID, which the registry has, and
// counts it as handed out. Without one it is fetched: Get waits for it at
// most Config.Wait and then returns ErrPreparing, and the fetch goes on.
func (f *Files) Get(ctx context.Context, trackID int64) (*Rendition, error) {
	r, result, err := f.get(ctx, trackID)
	metricRequests.Inc(result)
	return r, err
}

func (f *Files) get(ctx context.Context, trackID int64) (*Rendition, string, error) {
	r, err := f.hand(ctx, trackID)
	if err != nil {
		return nil, "error", err
	}
	if r != nil {
		return r, "cached", nil
	}
	gone, err := f.gone(ctx, trackID)
	if err != nil {
		return nil, "error", err
	}
	if gone {
		return nil, "gone", ErrGone
	}

	fl := f.fetching(trackID)
	if fl == nil {
		return nil, "unavailable", fmt.Errorf("%w: the service is stopping", ErrUnavailable)
	}
	wait := time.NewTimer(f.cfg.Wait)
	defer wait.Stop()
	select {
	case <-fl.done:
	case <-wait.C:
		return nil, "preparing", ErrPreparing
	case <-ctx.Done():
		return nil, "preparing", ErrPreparing
	}
	switch {
	case errors.Is(fl.err, ErrGone):
		return nil, "gone", fl.err
	case errors.Is(fl.err, ErrUnavailable), errors.Is(fl.err, ErrNoSpace):
		return nil, "unavailable", fl.err
	case fl.err != nil:
		return nil, "error", fl.err
	}
	r, err = f.hand(ctx, trackID)
	if err != nil {
		return nil, "error", err
	}
	if r == nil {
		// Out of the cache again before it was handed out: the disk is
		// full of files fetched at this moment.
		return nil, "preparing", ErrPreparing
	}
	return r, "fetched", nil
}

// hand returns the file of the track, nil without one, and marks it handed
// out now, which an eviction respects. A file that is missing or damaged on
// the disk leaves the cache here, so that the track is fetched anew instead
// of the same broken document being handed out for ever.
func (f *Files) hand(ctx context.Context, trackID int64) (*Rendition, error) {
	r, err := f.ready(ctx, trackID)
	if err != nil || r == nil {
		return nil, err
	}
	fi, err := os.Stat(filepath.Join(f.cfg.Dir, filepath.FromSlash(r.path)))
	switch {
	case err == nil && fi.Mode().IsRegular() && fi.Size() == r.Size:
	case err == nil || errors.Is(err, os.ErrNotExist):
		// Without its directory nothing is known about the files: a disk
		// that is not mounted must not empty the cache.
		if _, derr := os.Stat(f.root()); derr != nil {
			return nil, fmt.Errorf("renditions: the music directory: %w", derr)
		}
		logx.WithContext(ctx).Errorf("renditions: the file of document %d is missing or damaged, the track is fetched again", r.DocumentID)
		_, err := f.evict(ctx, r, reasonLost)
		return nil, err
	default:
		return nil, fmt.Errorf("renditions: document %d: %w", r.DocumentID, err)
	}
	// Always a change, by a millisecond at least: the affected rows tell
	// whether the file was still in the cache.
	ok, err := f.exec(ctx, "UPDATE music_renditions SET handed_at = GREATEST(handed_at + 1, ?) WHERE document_id = ? AND state = ?",
		f.millis(), r.DocumentID, musicfiles.StateReady)
	if err != nil || !ok {
		return nil, err
	}
	return r, nil
}

const renditionColumns = "document_id, access_hash, size, duration, cover_photo_id, created_at, path, handed_at FROM music_renditions"

func scanRendition(scan func(...any) error) (*Rendition, error) {
	r := &Rendition{}
	var created int64
	if err := scan(&r.DocumentID, &r.AccessHash, &r.Size, &r.Duration, &r.CoverPhotoID, &created, &r.path, &r.handedAt); err != nil {
		return nil, err
	}
	r.CreatedAt = time.UnixMilli(created)
	return r, nil
}

// ready returns the file of the track in the cache, nil without one.
func (f *Files) ready(ctx context.Context, trackID int64) (*Rendition, error) {
	r, err := scanRendition(f.db.QueryRowContext(ctx, "SELECT "+renditionColumns+" WHERE ready_track_id = ? AND kind = ?", trackID, KindYT).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("renditions: track %d: %w", trackID, err)
	}
	return r, nil
}

// gone reports whether the track is marked as one the source has no
// recording of and was looked for within Recheck.
func (f *Files) gone(ctx context.Context, trackID int64) (bool, error) {
	var checked int64
	err := f.db.QueryRowContext(ctx, "SELECT checked_at FROM music_unavailable_tracks WHERE track_id = ?", trackID).Scan(&checked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("renditions: track %d: %w", trackID, err)
	}
	return f.now().Sub(time.UnixMilli(checked)) < Recheck, nil
}

// SetCover makes photoID the cover of a document that was stored before its
// album had one.
func (f *Files) SetCover(ctx context.Context, documentID, photoID int64) error {
	_, err := f.exec(ctx, "UPDATE music_renditions SET cover_photo_id = ? WHERE document_id = ? AND cover_photo_id = 0", photoID, documentID)
	return err
}

// fetching returns the fetch of the track of this process, starting one if
// there is none; nil once the service stops.
func (f *Files) fetching(trackID int64) *flight {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fl, ok := f.flights[trackID]; ok {
		return fl
	}
	if f.stopped {
		return nil
	}
	fl := &flight{done: make(chan struct{})}
	f.flights[trackID] = fl
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		fl.err = f.fetch(trackID)
		f.mu.Lock()
		delete(f.flights, trackID)
		f.mu.Unlock()
		close(fl.done)
	}()
	return fl
}

// exec runs a statement and reports whether it changed a row.
func (f *Files) exec(ctx context.Context, query string, args ...any) (bool, error) {
	res, err := f.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("renditions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("renditions: %w", err)
	}
	return n > 0, nil
}
