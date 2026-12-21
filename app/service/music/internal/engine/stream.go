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

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var (
	// ErrNoSource is a song the source has no recording of, as far as this
	// answer goes. The engine answers the same when its helper could not be
	// reached for a moment (one of 54 streams on the stand,
	// music-prototype eval/youtube/summary.md) and for an id it does not
	// know, so one answer is not yet the word on the song.
	ErrNoSource = errors.New("engine: no source plays the song")
	// ErrFormat is a recording in another format than AAC in MP4.
	ErrFormat = errors.New("engine: the recording is not AAC in MP4")
)

// Stream is a recording of a song coming from the source.
type Stream struct {
	// Body gives the bytes; the caller closes it.
	Body io.ReadCloser
	// Size is the length in bytes, -1 when the engine did not say.
	Size int64
}

// StreamSlot takes a turn at the source, waiting for one while ctx allows:
// whoever takes a recording from the source holds one meanwhile and
// releases it after. It is the one bound of the whole service on them
// (Config.Streams).
func (c *Client) StreamSlot(ctx context.Context) (func(), error) {
	release, err := c.streams.acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w: %w", ErrUnavailable, ErrNoSlot, err)
	}
	return release, nil
}

// TryStreamSlot takes a turn at the source if one is free now: for what no
// user waits for.
func (c *Client) TryStreamSlot() (func(), bool) { return c.streams.tryAcquire() }

// OpenStream asks the engine for the recording of the song of id, whole and
// from its first byte: with a Range the engine would keep a copy of the
// song on its own disk (its services/prefetch/preview_copies.rs). The
// caller holds a StreamSlot, and ctx bounds the reading of the body too. The
// answer comes once the source gave the sound: from a second to more than
// ten (music-prototype eval/youtube/summary.md).
//
// The engine looks for another recording by itself when the one it chose is
// gone (its services/soulseek/soulseek_download_service.rs,
// after_dead_pick); ErrNoSource comes when it found none.
func (c *Client) OpenStream(ctx context.Context, id string) (*Stream, error) {
	var s *Stream
	start := c.now()
	err := c.withAccount(ctx, func(ctx context.Context) error {
		var err error
		s, err = c.openStream(ctx, id)
		return err
	})
	metricSeconds.ObserveFloat(c.now().Sub(start).Seconds(), "stream")
	switch {
	case err == nil:
		metricCalls.Inc("stream", "ok")
	case errors.Is(err, ErrNoSource), errors.Is(err, ErrFormat):
		metricCalls.Inc("stream", "not_found")
	default:
		metricCalls.Inc("stream", "unavailable")
	}
	return s, err
}

func (c *Client) openStream(ctx context.Context, id string) (*Stream, error) {
	resp, err := c.send(ctx, "stream", url.Values{"id": {id}})
	if err != nil {
		return nil, err
	}
	mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode == http.StatusOK && strings.HasPrefix(mt, "audio/") {
		if mt != "audio/mp4" && mt != "audio/x-m4a" && mt != "audio/m4a" {
			resp.Body.Close()
			return nil, fmt.Errorf("%w: %s", ErrFormat, mt)
		}
		return &Stream{Body: resp.Body, Size: resp.ContentLength}, nil
	}
	defer resp.Body.Close()
	return nil, streamError(resp)
}

// streamError reads why the engine gave no recording: a Subsonic error
// under HTTP 200, 404 or 429 (its controllers/subsonic/media.rs,
// play_external, rate_limited_answer, web_blocked_answer).
func streamError(resp *http.Response) error {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDrain))
	if err != nil {
		return fmt.Errorf("%w: stream: reading an answer: %v", ErrUnavailable, err)
	}
	var env struct {
		Response struct {
			Error *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.Response.Error == nil {
		return fmt.Errorf("%w: stream answered HTTP %d without a recording", ErrUnavailable, resp.StatusCode)
	}
	switch e := env.Response.Error; {
	case e.Code == codeWrongCredentials:
		return errCredentials
	case e.Code == codeNotFound && !strings.Contains(strings.ToLower(e.Message), "blocked"):
		return ErrNoSource
	default:
		// The source refuses the server for now ("Songs from the web are
		// blocked on this server", "Too many songs from the web right now"):
		// that says nothing about the song.
		return fmt.Errorf("%w: stream: HTTP %d, Subsonic error %d: %s", ErrUnavailable, resp.StatusCode, e.Code, e.Message)
	}
}

// SearchSongs returns at most count songs the catalog has for query.
func (c *Client) SearchSongs(ctx context.Context, query string, count int) ([]Song, error) {
	var out struct {
		Result *SearchResult `json:"searchResult3"`
	}
	params := url.Values{"query": {query}, "songCount": {strconv.Itoa(count)}, "albumCount": {"0"}, "artistCount": {"0"}}
	if err := c.call(ctx, "search3", params, &out); err != nil {
		return nil, err
	}
	if out.Result == nil {
		return nil, nil
	}
	return out.Result.Songs, nil
}
