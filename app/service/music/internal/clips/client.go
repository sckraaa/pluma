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

// Package clips finds and takes the music videos of the tracks (task 155, ADR
// 0077 §10) through the service music-clips (app/ops/musicclips), the only
// one that talks to YouTube about them.
package clips

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
)

const (
	// userAgent names us, as the client of the engine does.
	userAgent = "Pluma-Music/1.0"

	maxAnswer  = 4 << 20
	maxPicture = 4 << 20
	// shortCall bounds the calls that answer at once; a video comes when it
	// is put together, and its caller bounds it.
	shortCall = 25 * time.Second
	// listCall bounds the reading of a long list, page after page.
	listCall = 80 * time.Second
)

var (
	// ErrGone is a video that cannot be had.
	ErrGone = errors.New("clips: the video cannot be had")
	// ErrLimited is YouTube refusing the server for a while; it is an
	// ErrUnavailable.
	ErrLimited = fmt.Errorf("%w: the source refuses this address for now", ErrUnavailable)
	// ErrRefused is another music service that does not let a person's
	// account in.
	ErrRefused = errors.New("clips: the service refuses the account")
	// ErrUnavailable is a service that does not answer or could not take
	// the video now.
	ErrUnavailable = errors.New("clips: unavailable")
)

// Video is a video YouTube Music finds.
type Video struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Artists []string `json:"artists"`
	Seconds int32    `json:"seconds"`
	// Official is a video the artist or the label published.
	Official bool `json:"official"`
	// Explicit is marked so by the label.
	Explicit bool `json:"explicit"`
}

// Client calls the service.
type Client struct {
	base string
	http *http.Client
}

// NewClient returns a client of the service at base, http://music-clips:9381
// in Docker.
func NewClient(base string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("clips: URL %q is not an http(s) address", base)
	}
	return &Client{
		base: strings.TrimRight(base, "/"),
		// On the local network: never through a proxy of the environment.
		http: &http.Client{Transport: &http.Transport{Proxy: nil, IdleConnTimeout: 90 * time.Second}},
	}, nil
}

// Ping checks that the service answers.
func (c *Client) Ping(ctx context.Context) error {
	resp, cancel, err := c.short(ctx, "/healthz")
	if err != nil {
		return err
	}
	defer cancel()
	return resp.Body.Close()
}

// Videos returns the videos YouTube Music finds for query, in its order.
func (c *Client) Videos(ctx context.Context, query string) ([]Video, error) {
	var out struct {
		Videos []Video `json:"videos"`
	}
	err := c.read(ctx, "/videos", query, &out)
	return out.Videos, err
}

// List is a list of another music service.
type List struct {
	Title string `json:"title"`
	// Source tells the list among those of all services.
	Source string `json:"source"`
	// Total is how many tracks the list has there.
	Total int `json:"total"`
	// Favorites is the list of the liked tracks of a library.
	Favorites bool `json:"favorites"`
	Tracks    []struct {
		Title   string `json:"title"`
		Artist  string `json:"artist"`
		Seconds int32  `json:"seconds"`
		// Video is its video, of a list of YouTube alone.
		Video string `json:"video"`
	} `json:"tracks"`
}

// List reads the list link leads to; ErrGone is a link to none, or to a
// private one.
func (c *Client) List(ctx context.Context, link string) (*List, error) {
	var out List
	if err := c.readIn(ctx, listCall, "/lists", link, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Library is the library of a person in another music service. Error is why
// some of it is missing: "partial" or "limited", as music-clips says.
type Library struct {
	Lists []List `json:"lists"`
	Error string `json:"error"`
}

// maxLibrary bounds the answer with a library: 50 000 liked tracks and as
// many again in playlists take a fifth of it.
const maxLibrary = 64 << 20

// Library reads the library of the person who signed in to service, which
// gave code to redirect. It takes as long as ctx lets it.
func (c *Client) Library(ctx context.Context, service, code, redirect string) (*Library, error) {
	body, err := json.Marshal(map[string]string{"service": service, "code": code, "redirect": redirect})
	if err != nil {
		return nil, fmt.Errorf("clips: a call: %w", err)
	}
	resp, err := c.do(ctx, http.MethodPost, "/library", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out Library
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxLibrary)).Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: a library: %v", ErrUnavailable, err)
	}
	return &out, nil
}

// read reads the JSON of a call that answers at once into v.
func (c *Client) read(ctx context.Context, path, query string, v any) error {
	return c.readIn(ctx, shortCall, path, query, v)
}

// readIn reads the JSON of a call into v, within the time given.
func (c *Client) readIn(ctx context.Context, within time.Duration, path, query string, v any) error {
	if query != "" {
		path += "?" + url.Values{"q": {query}}.Encode()
	}
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	resp, err := c.get(ctx, path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(v); err != nil {
		return fmt.Errorf("%w: an answer: %v", ErrUnavailable, err)
	}
	return nil
}

// Clip returns the video of id. It answers once the video is put together,
// which takes seconds to minutes; ctx bounds it and the reading of the body.
func (c *Client) Clip(ctx context.Context, id string) (*engine.Stream, error) {
	return c.stream(ctx, id, "clip.mp4", "video/mp4")
}

// Sound returns the sound of the video of id, as Clip returns the video.
func (c *Client) Sound(ctx context.Context, id string) (*engine.Stream, error) {
	return c.stream(ctx, id, "sound.m4a", "audio/mp4")
}

func (c *Client) stream(ctx context.Context, id, name, format string) (*engine.Stream, error) {
	resp, err := c.get(ctx, "/videos/"+url.PathEscape(id)+"/"+name)
	if err != nil {
		return nil, err
	}
	if mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mt != format {
		resp.Body.Close()
		return nil, fmt.Errorf("%w: a video of type %q", ErrUnavailable, mt)
	}
	return &engine.Stream{Body: resp.Body, Size: resp.ContentLength}, nil
}

// Preview returns the picture of the video of id, a JPEG.
func (c *Client) Preview(ctx context.Context, id string) ([]byte, error) {
	return c.picture(ctx, "/videos/"+url.PathEscape(id)+"/preview.jpg")
}

func (c *Client) picture(ctx context.Context, path string) ([]byte, error) {
	resp, cancel, err := c.short(ctx, path)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer resp.Body.Close()
	img, err := io.ReadAll(io.LimitReader(resp.Body, maxPicture+1))
	if err != nil {
		return nil, fmt.Errorf("%w: the picture: %v", ErrUnavailable, err)
	}
	if len(img) > maxPicture {
		return nil, fmt.Errorf("%w: a picture over %d bytes", ErrUnavailable, maxPicture)
	}
	return img, nil
}

// short is get bounded by shortCall; cancel ends the reading of the body.
func (c *Client) short(ctx context.Context, path string) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, shortCall)
	resp, err := c.get(ctx, path)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return resp, cancel, nil
}

// get makes a call and returns its answer if it is one. The errors never
// hold the address: it names what was looked for.
func (c *Client) get(ctx context.Context, path string) (*http.Response, error) {
	return c.do(ctx, http.MethodGet, path, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, errors.New("clips: a bad call")
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}
	defer resp.Body.Close()
	var why struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&why); err != nil {
		return nil, fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound && why.Error == "gone":
		return nil, ErrGone
	case why.Error == "refused":
		return nil, ErrRefused
	case why.Error == "limited":
		return nil, ErrLimited
	}
	return nil, fmt.Errorf("%w: HTTP %d %s", ErrUnavailable, resp.StatusCode, why.Error)
}
