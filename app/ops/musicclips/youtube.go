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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	userAgent = "Pluma-Music/1.0"

	// workPrefix names the directories of the videos being put together.
	workPrefix = "video-"
	// maxSeconds bounds a video: a film of an album is no clip.
	maxSeconds = 20 * 60
	// downloadTimeout bounds one video.
	downloadTimeout = 10 * time.Minute

	maxAnswer  = 8 << 20
	maxPicture = 4 << 20

	// videosFilter is the filter "Videos" of the search of YouTube Music
	// (ytmusicapi 1.12.3, parsers/search_params.py).
	videosFilter = "EgWKAQIQAWoMEA4QChADEAQQCRAF"
	// official is the type of a video the artist or the label published
	// (ytmusicapi, "videoType": MUSIC_VIDEO_TYPE_OMV, Original Music
	// Video); what users uploaded is MUSIC_VIDEO_TYPE_UGC.
	official = "MUSIC_VIDEO_TYPE_OMV"

	// format is H.264 with AAC in MP4, which every client plays without
	// transcoding: at most 720 lines, the picture and the sound apart as
	// YouTube has them, else both in one.
	format = "bv*[height<=720][vcodec^=avc1][ext=mp4]+ba[acodec^=mp4a][ext=m4a]/" +
		"b[height<=720][vcodec^=avc1][acodec^=mp4a][ext=mp4]"
)

// Video is a video YouTube Music finds.
type Video struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Artists []string `json:"artists"`
	Seconds int      `json:"seconds"`
	// Official is a video the artist or the label published.
	Official bool `json:"official"`
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

func validID(id string) bool { return idRe.MatchString(id) }

// youtube asks YouTube. Its addresses and the program are fields for the
// tests.
type youtube struct {
	http     *http.Client
	music    string // the address of YouTube Music
	pictures string // the address of the pictures of the videos
	ytdlp    string
	cache    string
	maxBytes int64
	timeout  time.Duration
}

func newYouTube(c config) *youtube {
	return &youtube{
		http:     &http.Client{Timeout: 20 * time.Second},
		music:    "https://music.youtube.com",
		pictures: "https://i.ytimg.com",
		ytdlp:    "yt-dlp",
		cache:    filepath.Join(c.work, "cache"),
		maxBytes: c.maxBytes,
		timeout:  downloadTimeout,
	}
}

// search returns the videos YouTube Music finds for q, in its order.
func (y *youtube) search(ctx context.Context, q string) ([]Video, error) {
	body, err := json.Marshal(map[string]any{
		"context": map[string]any{"client": map[string]any{
			"clientName":    "WEB_REMIX",
			"clientVersion": "1." + time.Now().UTC().Format("20060102") + ".01.00",
			"hl":            "en",
		}},
		"query":  q,
		"params": videosFilter,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, y.music+"/youtubei/v1/search?prettyPrint=false", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://music.youtube.com")
	b, status, err := remote(ctx, y.http, req, maxAnswer)
	switch {
	case err != nil:
		return nil, fmt.Errorf("the search: %w", err)
	case status == http.StatusTooManyRequests:
		return nil, errLimited
	case status != http.StatusOK:
		return nil, fmt.Errorf("the search answered HTTP %d", status)
	}
	return parseSearch(b)
}

// row is a musicResponsiveListItemRenderer, what is read of it.
type row struct {
	Overlay struct {
		Renderer struct {
			Content struct {
				Play struct {
					Endpoint struct {
						Watch struct {
							VideoID string `json:"videoId"`
							Configs struct {
								Config struct {
									Type string `json:"musicVideoType"`
								} `json:"watchEndpointMusicConfig"`
							} `json:"watchEndpointMusicSupportedConfigs"`
						} `json:"watchEndpoint"`
					} `json:"playNavigationEndpoint"`
				} `json:"musicPlayButtonRenderer"`
			} `json:"content"`
		} `json:"musicItemThumbnailOverlayRenderer"`
	} `json:"overlay"`
	Columns []struct {
		Renderer struct {
			Text struct {
				Runs []struct {
					Text     string `json:"text"`
					Endpoint struct {
						Browse *struct{} `json:"browseEndpoint"`
					} `json:"navigationEndpoint"`
				} `json:"runs"`
			} `json:"text"`
		} `json:"musicResponsiveListItemFlexColumnRenderer"`
	} `json:"flexColumns"`
}

// parseSearch reads the rows of a search: the first column is the title, the
// second "Artist & Artist • 25M views • 2:58". An answer without the list of
// results at all is an error, not an empty one: the page changed.
func parseSearch(b []byte) ([]Video, error) {
	var root struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, fmt.Errorf("the search answered no JSON: %w", err)
	}
	if len(root.Contents) == 0 {
		return nil, errors.New("the search answered without results")
	}
	rows, err := collect(root.Contents, "musicResponsiveListItemRenderer")
	if err != nil {
		return nil, err
	}
	out := []Video{}
	for _, raw := range rows {
		var r row
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, fmt.Errorf("a row of the search: %w", err)
		}
		watch := r.Overlay.Renderer.Content.Play.Endpoint.Watch
		if !validID(watch.VideoID) || len(r.Columns) < 2 {
			continue // no video: an artist, a playlist
		}
		v := Video{ID: watch.VideoID, Official: watch.Configs.Config.Type == official}
		for _, run := range r.Columns[0].Renderer.Text.Runs {
			v.Title += run.Text
		}
		names := true
		for _, run := range r.Columns[1].Renderer.Text.Runs {
			text := strings.TrimSpace(run.Text)
			switch {
			case text == "•":
				names = false
			case names && text != "&" && text != "," && text != "":
				v.Artists = append(v.Artists, text)
			case !names:
				if s := seconds(text); s > 0 {
					v.Seconds = s
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// collect returns the values of key anywhere in raw, in their order.
func collect(raw json.RawMessage, key string) ([]json.RawMessage, error) {
	switch raw = bytes.TrimSpace(raw); {
	case len(raw) == 0:
		return nil, nil
	case raw[0] == '[':
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		var out []json.RawMessage
		for _, v := range list {
			found, err := collect(v, key)
			if err != nil {
				return nil, err
			}
			out = append(out, found...)
		}
		return out, nil
	case raw[0] != '{':
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var out []json.RawMessage
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if name == key {
			out = append(out, v)
			continue
		}
		found, err := collect(v, key)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}

// seconds reads "2:58" or "1:02:03", 0 for anything else.
func seconds(s string) int {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	total := 0
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	return total
}

// preview returns the picture of the video, the largest there is. A picture
// that is not there answers 404 with a grey one.
func (y *youtube) preview(ctx context.Context, id string) ([]byte, error) {
	for _, name := range []string{"maxresdefault", "sddefault", "hqdefault"} {
		req, err := http.NewRequest(http.MethodGet, y.pictures+"/vi/"+id+"/"+name+".jpg", nil) //nolint:gosec // G704: the host is a constant, id passed validID
		if err != nil {
			return nil, err
		}
		img, status, err := remote(ctx, y.http, req, maxPicture)
		switch {
		case err != nil:
			return nil, fmt.Errorf("the picture: %w", err)
		case status == http.StatusOK:
			return img, nil
		case status != http.StatusNotFound:
			return nil, fmt.Errorf("the picture answered HTTP %d", status)
		}
	}
	return nil, errGone
}

// download puts the video of id together in dir and returns its path. The
// addresses YouTube gives for the parts of a video are refused now and then
// though they were made a second ago (HTTP 403, one cold start in six on the
// stand of 2026-12-21): new ones are asked for once.
func (y *youtube) download(ctx context.Context, id, dir string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, y.timeout)
	defer cancel()
	path, err := y.run(ctx, id, dir)
	if errors.Is(err, errRefused) {
		path, err = y.run(ctx, id, dir)
	}
	return path, err
}

// errRefused is an address of a part of the video that was refused.
var errRefused = errors.New("the address of the video was refused")

// run runs yt-dlp once. The file starts with its index (moov before mdat,
// yt-dlp's ffmpeg runs with +faststart), so a client plays it while it still
// comes.
func (y *youtube) run(ctx context.Context, id, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, y.ytdlp, //nolint:gosec // G204: the program of the configuration; id is validated
		"--ignore-config", "--no-update", "--no-playlist", "--no-progress", "--quiet", "--no-mtime",
		"--cache-dir", y.cache,
		"--socket-timeout", "20", "--retries", "3", "--fragment-retries", "3",
		"--match-filters", fmt.Sprintf("!is_live & duration<=%d", maxSeconds),
		"--max-filesize", strconv.FormatInt(y.maxBytes, 10),
		"--format", format, "--merge-output-format", "mp4",
		"--output", filepath.Join(dir, "clip.%(ext)s"),
		"--", "https://www.youtube.com/watch?v="+id)
	cmd.Dir = dir
	// Its helpers (ffmpeg, the JavaScript engine) end with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	var stderr tail
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("yt-dlp: %w", ctx.Err())
		}
		return "", refusal(stderr.String(), err)
	}
	path := filepath.Join(dir, "clip.mp4")
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// It ends well and writes nothing when a filter leaves the video
		// out: live, too long, too large.
		return "", fmt.Errorf("%w: over the limits", errGone)
	case err != nil:
		return "", err
	case fi.Size() > y.maxBytes:
		return "", fmt.Errorf("%w: %d bytes", errGone, fi.Size())
	}
	return path, nil
}

// What yt-dlp says when YouTube limits the rate of the address, and when it
// does not give this one video. The first are looked for first: YouTube's
// own words for a limit begin with "Video unavailable".
var (
	limitSigns = []string{"http error 429", "try again later", "rate-limit", "rate limit", "captcha", "not a bot"}
	goneSigns  = []string{
		"video unavailable", "video is unavailable", "has been removed", "is no longer available", "private video", "video is private",
		"video is not available", "account associated with this video", "confirm your age", "age-restricted",
		"available in your country", "from your location", "members-only", "members only", "join this channel",
		"requested format is not available", "premieres in", "live event",
	}
)

// refusal reads why yt-dlp failed.
func refusal(stderr string, err error) error {
	text := strings.ToLower(strings.ReplaceAll(stderr, "’", "'"))
	has := func(signs []string) bool {
		for _, s := range signs {
			if strings.Contains(text, s) {
				return true
			}
		}
		return false
	}
	last := lastLine(stderr)
	switch {
	case has(limitSigns):
		return fmt.Errorf("%w: %s", errLimited, last)
	case has(goneSigns):
		return fmt.Errorf("%w: %s", errGone, last)
	case strings.Contains(text, "http error 403"):
		return fmt.Errorf("%w: %s", errRefused, last)
	}
	return fmt.Errorf("yt-dlp: %w: %s", err, last)
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// tail keeps the last bytes written to it.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	const keep = 16 << 10
	t.b = append(t.b, p...)
	if len(t.b) > keep {
		t.b = append([]byte(nil), t.b[len(t.b)-keep:]...)
	}
	return len(p), nil
}

func (t *tail) String() string { return string(t.b) }

// clearWork removes what a process that was killed left in the work
// directory.
func clearWork(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("the work directory: %w", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), workPrefix) {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return fmt.Errorf("the work directory: %w", err)
			}
		}
	}
	return nil
}
