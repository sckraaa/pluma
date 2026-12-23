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

// Command musicclips takes the music videos of the Music section from
// YouTube (task 155, ADR 0077 §10, docs/ops/music.md). The engine of the
// section gives sound alone, so this is a small service of its own: yt-dlp
// and ffmpeg behind three HTTP calls, which only the music service makes. It
// keeps nothing: a video is written to the work directory, sent and removed.
//
// Usage:
//
//	musicclips              serve
//	musicclips healthcheck  for the container's health check
//
// Calls:
//
//	GET /videos?q=TEXT           the videos YouTube Music finds, in its order
//	GET /videos/ID/clip.mp4      the video whole: H.264 and AAC in one MP4,
//	                             at most 720 lines, playable from its start
//	GET /videos/ID/sound.m4a     the sound of the video: AAC in MP4
//	GET /videos/ID/preview.jpg   the picture of the video
//
// and, of the open catalogs (catalog.go):
//
//	GET /songs?q=TEXT            the songs YouTube Music finds
//	GET /songs/ID/words          the words of a song with their times
//	GET /words?q=TEXT            the words people wrote down
//	GET /uploads?q=TEXT          what YouTube finds, by a line of words too
//	GET /artists?q=TEXT          artists by name
//	GET /artists/ID/picture.jpg  the picture of an artist
//	GET /tracks?q=TEXT           tracks by name
//	GET /tracks/ID/artists       everybody a track is by
//	GET /tracks/ID/picture.jpg   the picture of its album
//
// and, of a person who signed in to another music service (libraries.go):
//
//	POST /library                the liked tracks and the playlists
//
// A failure is a JSON object with "error": gone (404: this video cannot be
// had), limited (503, with Retry-After: YouTube refuses this address for
// now), busy (503) or failed (502).
//
// Environment:
//
//	CLIPS_LISTEN     listen address, default :9381
//	CLIPS_WORK       the directory videos are put together in, default /work
//	CLIPS_MAX_BYTES  the largest video, default 512 MiB
//	CLIPS_PARALLEL   videos at once, default 2
//	CLIPS_GOOGLE_CLIENT_ID, CLIPS_GOOGLE_CLIENT_SECRET,
//	CLIPS_SPOTIFY_CLIENT_ID, CLIPS_SPOTIFY_CLIENT_SECRET
//	                 our applications there, empty for none
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const defaultListen = ":9381"

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 0:
		err = serve()
	case len(args) == 1 && args[0] == "healthcheck":
		err = healthcheck()
	default:
		err = errors.New("usage: musicclips [healthcheck]")
	}
	if err != nil {
		log.Fatalf("musicclips: %v", err)
	}
}

type config struct {
	listen   string
	work     string
	maxBytes int64
	parallel int
	// account is the helper of the engine, which is signed in to YouTube;
	// empty without one.
	account string
	// google and spotify are our applications there, by which people let
	// their libraries be read.
	google, spotify application
}

func configFromEnv(getenv func(string) string) (config, error) {
	c := config{listen: getenv("CLIPS_LISTEN"), work: getenv("CLIPS_WORK"), maxBytes: 512 << 20, parallel: 2}
	if c.listen == "" {
		c.listen = defaultListen
	}
	if c.work == "" {
		c.work = "/work"
	}
	var err error
	if v := getenv("CLIPS_MAX_BYTES"); v != "" {
		if c.maxBytes, err = strconv.ParseInt(v, 10, 64); err != nil || c.maxBytes < 1<<20 {
			return c, errors.New("CLIPS_MAX_BYTES must be a number of bytes, at least 1 MiB")
		}
	}
	if v := getenv("CLIPS_PARALLEL"); v != "" {
		if c.parallel, err = strconv.Atoi(v); err != nil || c.parallel < 1 || c.parallel > 16 {
			return c, errors.New("CLIPS_PARALLEL must be a number from 1 to 16")
		}
	}
	c.google = application{id: getenv("CLIPS_GOOGLE_CLIENT_ID"), secret: getenv("CLIPS_GOOGLE_CLIENT_SECRET")}
	c.spotify = application{id: getenv("CLIPS_SPOTIFY_CLIENT_ID"), secret: getenv("CLIPS_SPOTIFY_CLIENT_SECRET")}
	if c.account = strings.TrimSuffix(getenv("CLIPS_ACCOUNT_URL"), "/"); c.account != "" {
		if u, err := url.Parse(c.account); err != nil || u.Scheme != "http" || u.Host == "" || u.Path != "" {
			return c, errors.New("CLIPS_ACCOUNT_URL must be http://host:port")
		}
	}
	return c, nil
}

func serve() error {
	cfg, err := configFromEnv(os.Getenv)
	if err != nil {
		return err
	}
	s, err := newService(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	// No WriteTimeout: a video takes as long as it takes, and a caller that
	// gives up ends its request, and the download with it.
	srv := &http.Server{
		Addr:              cfg.listen,
		Handler:           s.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		// The downloads that run are ended: the music service takes them up
		// again when somebody asks.
		_ = srv.Close()
	}()
	log.Printf("musicclips: listening on %s", cfg.listen)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	s.wait()
	return nil
}

func healthcheck() error {
	listen := os.Getenv("CLIPS_LISTEN")
	if listen == "" {
		listen = defaultListen
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1" + listen + "/healthz") //nolint:gosec // G704: an address of the configuration, not of a request
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
