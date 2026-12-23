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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	// errGone is a video that cannot be had: removed, private, closed to
	// this country or by age, longer or larger than the limits, or without
	// a format every client plays.
	errGone = errors.New("the video cannot be had")
	// errLimited is YouTube refusing this address for a while.
	errLimited = errors.New("YouTube limits the rate of this address")
	// errBusy is a request past the videos at once.
	errBusy = errors.New("other videos are being taken")
)

type service struct {
	cfg       config
	youtube   *youtube
	catalogs  *catalogs
	lists     *lists
	libraries *libraries
	slots     chan struct{}
	cooldown  *cooldown
	running   sync.WaitGroup
}

func newService(cfg config) (*service, error) {
	if err := clearWork(cfg.work); err != nil {
		return nil, err
	}
	s := &service{
		cfg:      cfg,
		youtube:  newYouTube(cfg),
		catalogs: newCatalogs(cfg.account),
		slots:    make(chan struct{}, cfg.parallel),
		cooldown: newCooldown(time.Now),
	}
	s.lists = newLists(s.youtube, s.asking)
	s.libraries = newLibraries(cfg.google, cfg.spotify)
	return s, nil
}

// wait returns once no request runs.
func (s *service) wait() { s.running.Wait() }

func (s *service) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /videos", s.search)
	mux.HandleFunc("GET /videos/{id}/clip.mp4", s.take(picture))
	mux.HandleFunc("GET /videos/{id}/sound.m4a", s.take(sound))
	mux.HandleFunc("GET /videos/{id}/preview.jpg", s.preview)
	s.catalogRoutes(mux)
	mux.HandleFunc("POST /library", s.library)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.running.Add(1)
		defer s.running.Done()
		mux.ServeHTTP(w, r)
	})
}

func (s *service) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 1000 {
		answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	var list []Video
	err := s.asking(func() (err error) {
		list, err = s.youtube.search(r.Context(), q)
		return err
	})
	if err != nil {
		s.fail(w, r, "a search", err)
		return
	}
	answer(w, http.StatusOK, map[string]any{"videos": list})
}

// take serves a video in the form f.
func (s *service) take(f form) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { s.send(w, r, f) }
}

func (s *service) send(w http.ResponseWriter, r *http.Request, form form) {
	id := r.PathValue("id")
	if !validID(id) {
		answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		s.fail(w, r, "video "+id, errBusy)
		return
	}
	start := time.Now()
	dir, err := os.MkdirTemp(s.cfg.work, workPrefix)
	if err != nil {
		s.fail(w, r, "video "+id, err)
		return
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("musicclips: %v", err)
		}
	}()
	var path string
	err = s.asking(func() (err error) {
		path, err = s.youtube.download(r.Context(), id, dir, form)
		return err
	})
	if err != nil {
		s.fail(w, r, "video "+id, err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		s.fail(w, r, "video "+id, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		s.fail(w, r, "video "+id, err)
		return
	}
	log.Printf("musicclips: video %s: %d bytes in %.1f s", id, fi.Size(), time.Since(start).Seconds()) //nolint:gosec // G706: id passed validID
	w.Header().Set("Content-Type", form.mime)
	w.Header().Set("Content-Length", strconv.FormatInt(fi.Size(), 10))
	if _, err := io.Copy(w, f); err != nil && r.Context().Err() == nil {
		log.Printf("musicclips: video %s: sending: %v", id, err) //nolint:gosec // G706: id passed validID
	}
}

func (s *service) preview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	// The picture is on a host of its own, which the cooldown is not about.
	img, err := s.youtube.preview(r.Context(), id)
	if err != nil {
		s.fail(w, r, "the picture of "+id, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(img)))
	if _, err := w.Write(img); err != nil && r.Context().Err() == nil { //nolint:gosec // G705: a picture, answered as image/jpeg
		log.Printf("musicclips: the picture of %s: sending: %v", id, err) //nolint:gosec // G706: id passed validID
	}
}

// asking runs fn, a request to YouTube, unless YouTube refused this address
// a moment ago, and keeps what came of it for the next.
func (s *service) asking(fn func() error) error {
	if left := s.cooldown.left(); left > 0 {
		return limited(left)
	}
	err := fn()
	switch {
	case errors.Is(err, errLimited):
		return limited(s.cooldown.hit())
	case err == nil, errors.Is(err, errGone):
		s.cooldown.clear()
	}
	return err
}

// limitedError is errLimited with the time to wait.
type limitedError struct{ left time.Duration }

func limited(left time.Duration) error { return limitedError{left} }

func (e limitedError) Error() string { return fmt.Sprintf("%v for %v", errLimited, e.left) }

func (limitedError) Unwrap() error { return errLimited }

// fail answers err. What was looked for is not logged.
func (s *service) fail(w http.ResponseWriter, r *http.Request, what string, err error) {
	if r.Context().Err() != nil {
		return // nobody reads the answer
	}
	log.Printf("musicclips: %s: %v", what, err) //nolint:gosec // G706: what is a constant or has a valid id
	var l limitedError
	switch {
	case errors.As(err, &l):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(l.left.Seconds()))))
		answer(w, http.StatusServiceUnavailable, map[string]any{"error": "limited"})
	case errors.Is(err, errBusy):
		w.Header().Set("Retry-After", "5")
		answer(w, http.StatusServiceUnavailable, map[string]any{"error": "busy"})
	case errors.Is(err, errClosed):
		answer(w, http.StatusForbidden, map[string]any{"error": "refused"})
	case errors.Is(err, errQuota):
		answer(w, http.StatusServiceUnavailable, map[string]any{"error": "limited"})
	case errors.Is(err, errGone):
		answer(w, http.StatusNotFound, map[string]any{"error": "gone"})
	default:
		answer(w, http.StatusBadGateway, map[string]any{"error": "failed"})
	}
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("musicclips: an answer: %v", err)
	}
}

const (
	cooldownFirst   = time.Minute
	cooldownLongest = 15 * time.Minute
)

// cooldown leaves YouTube alone after it refused this address: for a minute
// at first, twice as long after each refusal that follows the last without a
// success between, up to a quarter of an hour. Asking on would only make the
// refusals last.
type cooldown struct {
	mu    sync.Mutex
	now   func() time.Time
	until time.Time
	next  time.Duration
}

func newCooldown(now func() time.Time) *cooldown { return &cooldown{now: now, next: cooldownFirst} }

// left is how long YouTube is left alone yet.
func (c *cooldown) left() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return max(0, c.until.Sub(c.now()))
}

// hit starts a cooldown, unless one runs, and returns what is left of it.
func (c *cooldown) hit() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if left := c.until.Sub(c.now()); left > 0 {
		return left
	}
	d := c.next
	c.until, c.next = c.now().Add(d), min(2*d, cooldownLongest)
	return d
}

// clear forgets the refusals after a success; one of a request that began
// before the refusal does not end the cooldown.
func (c *cooldown) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.until.After(c.now()) {
		c.next = cooldownFirst
	}
}

// remote reads a small answer of YouTube whole.
func remote(ctx context.Context, client *http.Client, req *http.Request, limit int64) ([]byte, int, error) {
	req = req.WithContext(ctx)
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req) //nolint:gosec // G704: the hosts are constants of youtube.go
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, 0, err
	}
	if int64(len(b)) > limit {
		return nil, 0, fmt.Errorf("an answer over %d bytes", limit)
	}
	return b, resp.StatusCode, nil
}
