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
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

// What the engine of the section does not tell (task 158): the words of a
// song with the times of YouTube's own recording, the words people wrote
// down, all the performers of a song, the picture an artist has, and which
// song some words are of. The service only reads the open catalogs; what is
// the same song or the same artist is decided by the music service.

const (
	// songsFilter is the filter "Songs" of the search of YouTube Music
	// (ytmusicapi 1.12.3, parsers/search_params.py).
	songsFilter = "EgWKAQIIAWoMEA4QChADEAQQCRAF"
	// maxRows bounds the rows of an answer.
	maxRows = 20
	// maxWords bounds the versions of the words of a song.
	maxWords = 10
	// The catalog of tracks takes 50 calls in 5 seconds from an address and
	// answers those over them with an error (quotaCode): songsBurst and
	// songsRate keep under that, quotaTries is how many times a refused
	// call is made in all, quotaPause how long it waits before.
	songsBurst = 10
	songsRate  = 8
	quotaCode  = 4
	quotaTries = 3
)

const quotaPause = 2 * time.Second

// Line is a line of the words of a song; MS is when it is sung, -1 when that
// is not known.
type Line struct {
	MS   int    `json:"ms"`
	Text string `json:"text"`
}

// Words are the words of a song as one source has them.
type Words struct {
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Seconds int    `json:"seconds"`
	Lines   []Line `json:"lines"`
}

// Artist is an artist of the catalog.
type Artist struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Fans int64  `json:"fans"`
	// Picture tells whether the artist has one of their own.
	Picture bool `json:"picture"`
}

// Track is a track of the catalog, by its main artist.
type Track struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	ArtistID int64  `json:"artist_id"`
	Seconds  int    `json:"seconds"`
	Album    string `json:"album,omitempty"`
	Explicit bool   `json:"explicit,omitempty"`
}

// catalogs are the open catalogs; their addresses are fields for the tests.
type catalogs struct {
	http  *http.Client
	songs string // the catalog of tracks and artists
	words string // the words people wrote down
	web   string // the search of YouTube
	// account answers the search of YouTube signed in, empty without one.
	account string
	// pace is that of the calls to songs, pause that before one is made
	// again.
	pace  *rate.Limiter
	pause time.Duration
}

func newCatalogs(account string) *catalogs {
	return &catalogs{
		account: account,
		http:    &http.Client{Timeout: 15 * time.Second},
		songs:   "https://api.deezer.com",
		words:   "https://lrclib.net",
		web:     "https://www.youtube.com",
		pace:    rate.NewLimiter(songsRate, songsBurst),
		pause:   quotaPause,
	}
}

func (s *service) catalogRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /songs", s.list("a search of songs", func(ctx context.Context, q string) (any, error) {
		var list []Video
		err := s.asking(func() (err error) {
			list, err = s.youtube.ask(ctx, q, songsFilter)
			return err
		})
		return map[string]any{"videos": list}, err
	}))
	mux.HandleFunc("GET /songs/{id}/words", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validID(id) {
			answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
			return
		}
		var lines []Line
		err := s.asking(func() (err error) {
			lines, err = s.youtube.words(r.Context(), id)
			return err
		})
		if err != nil {
			s.fail(w, r, "the words of "+id, err)
			return
		}
		answer(w, http.StatusOK, map[string]any{"lines": lines})
	})
	mux.HandleFunc("GET /lists", s.list("a list of another service", func(ctx context.Context, q string) (any, error) {
		return s.lists.read(ctx, q)
	}))
	mux.HandleFunc("GET /uploads", s.list("a search of uploads", func(ctx context.Context, q string) (any, error) {
		var list []Video
		err := s.asking(func() (err error) {
			list, err = s.catalogs.uploads(ctx, q)
			return err
		})
		if errors.Is(err, errLimited) && s.catalogs.account != "" {
			// Somebody waits for this answer. Everything else that asks
			// YouTube keeps to the pause: the account is not for bulk.
			found, aerr := s.catalogs.signedIn(ctx, q)
			if aerr == nil {
				return map[string]any{"videos": found}, nil
			}
			log.Printf("musicclips: a search by the account: %v", aerr)
		}
		return map[string]any{"videos": list}, err
	}))
	mux.HandleFunc("GET /words", s.list("a search of words", func(ctx context.Context, q string) (any, error) {
		list, err := s.catalogs.written(ctx, q)
		return map[string]any{"words": list}, err
	}))
	mux.HandleFunc("GET /artists", s.list("a search of artists", func(ctx context.Context, q string) (any, error) {
		list, err := s.catalogs.artists(ctx, q)
		return map[string]any{"artists": list}, err
	}))
	mux.HandleFunc("GET /tracks", s.list("a search of tracks", func(ctx context.Context, q string) (any, error) {
		list, err := s.catalogs.tracks(ctx, q)
		return map[string]any{"tracks": list}, err
	}))
	mux.HandleFunc("GET /tracks/{id}/artists", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
			return
		}
		names, err := s.catalogs.performers(r.Context(), id)
		if err != nil {
			s.fail(w, r, "the performers of a track", err)
			return
		}
		answer(w, http.StatusOK, map[string]any{"names": names})
	})
	mux.HandleFunc("GET /artists/{id}/picture.jpg", s.pictured("the picture of an artist", s.catalogs.picture))
	mux.HandleFunc("GET /tracks/{id}/picture.jpg", s.pictured("the picture of a track", s.catalogs.cover))
}

func (s *service) pictured(what string, fn func(ctx context.Context, id int64) ([]byte, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
			return
		}
		img, err := fn(r.Context(), id)
		if err != nil {
			s.fail(w, r, what, err)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Length", strconv.Itoa(len(img)))
		_, _ = w.Write(img)
	}
}

// list serves a search by the parameter q.
func (s *service) list(what string, fn func(ctx context.Context, q string) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if q == "" || len(q) > 1000 {
			answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
			return
		}
		v, err := fn(r.Context(), q)
		if err != nil {
			s.fail(w, r, what, err)
			return
		}
		answer(w, http.StatusOK, v)
	}
}

// read reads the JSON of a catalog into v.
func (c *catalogs) read(ctx context.Context, req *http.Request, v any) error {
	b, status, err := remote(ctx, c.http, req, maxAnswer)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return errGone
	case status != http.StatusOK:
		return fmt.Errorf("HTTP %d", status)
	}
	return json.Unmarshal(b, v)
}

func (c *catalogs) get(ctx context.Context, address string, v any) error {
	req, err := http.NewRequest(http.MethodGet, address, nil) //nolint:gosec // G704: the hosts are constants, the queries escaped
	if err != nil {
		return errors.New("a bad address")
	}
	return c.read(ctx, req, v)
}

// song asks the catalog of tracks into v, in its turn, and again when the
// catalog says that it was asked too often.
func (c *catalogs) song(ctx context.Context, path string, v interface{ failure() *failure }) error {
	for try := 1; ; try++ {
		if err := c.pace.Wait(ctx); err != nil {
			return err
		}
		if err := c.get(ctx, c.songs+path, v); err != nil {
			return err
		}
		f := v.failure()
		if f == nil {
			return nil
		}
		if f.Code != quotaCode || try == quotaTries {
			return f.err()
		}
		*f = failure{}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.pause):
		}
	}
}

// catalogError is how the catalog of tracks tells of a failure, under HTTP
// 200.
type catalogError struct {
	Error failure `json:"error"`
}

type failure struct {
	Code int    `json:"code"`
	Type string `json:"type"`
}

// failure is what went wrong, nil when nothing did.
func (e *catalogError) failure() *failure {
	if e.Error.Code == 0 && e.Error.Type == "" {
		return nil
	}
	return &e.Error
}

func (f *failure) err() error {
	if f.Code == 800 { // DataException, "no data"
		return errGone
	}
	return fmt.Errorf("the catalog: error %d %s", f.Code, f.Type)
}

type catalogArtist struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Fans    int64  `json:"nb_fan"`
	Picture string `json:"picture_xl"`
}

// own is the address of the artist's own picture, empty without one: the
// address of the grey one everybody else has names no picture.
func (a catalogArtist) own() string {
	if strings.Contains(a.Picture, "/artist//") {
		return ""
	}
	return a.Picture
}

func (c *catalogs) artists(ctx context.Context, q string) ([]Artist, error) {
	var out struct {
		catalogError
		Data []catalogArtist `json:"data"`
	}
	if err := c.song(ctx, "/search/artist?"+url.Values{"q": {q}, "limit": {strconv.Itoa(maxRows)}}.Encode(), &out); err != nil {
		return nil, err
	}
	list := []Artist{}
	for _, a := range out.Data {
		list = append(list, Artist{ID: a.ID, Name: a.Name, Fans: a.Fans, Picture: a.own() != ""})
	}
	return list, nil
}

func (c *catalogs) tracks(ctx context.Context, q string) ([]Track, error) {
	var out struct {
		catalogError
		Data []struct {
			ID       int64         `json:"id"`
			Title    string        `json:"title"`
			Duration int           `json:"duration"`
			Artist   catalogArtist `json:"artist"`
			Explicit bool          `json:"explicit_lyrics"`
			Album    struct {
				Title string `json:"title"`
			} `json:"album"`
		} `json:"data"`
	}
	if err := c.song(ctx, "/search?"+url.Values{"q": {q}, "limit": {strconv.Itoa(maxRows)}}.Encode(), &out); err != nil {
		return nil, err
	}
	list := []Track{}
	for _, t := range out.Data {
		list = append(list, Track{ID: t.ID, Title: t.Title, Artist: t.Artist.Name, ArtistID: t.Artist.ID, Seconds: t.Duration, Album: t.Album.Title, Explicit: t.Explicit})
	}
	return list, nil
}

// performers returns everybody a track is by, the main artist first.
func (c *catalogs) performers(ctx context.Context, id int64) ([]string, error) {
	var out struct {
		catalogError
		Contributors []struct {
			Name string `json:"name"`
		} `json:"contributors"`
	}
	if err := c.song(ctx, "/track/"+strconv.FormatInt(id, 10), &out); err != nil {
		return nil, err
	}
	names := []string{}
	for _, a := range out.Contributors {
		names = append(names, a.Name)
	}
	return names, nil
}

// picture returns the artist's own picture, errGone without one.
func (c *catalogs) picture(ctx context.Context, id int64) ([]byte, error) {
	var a struct {
		catalogError
		catalogArtist
	}
	if err := c.song(ctx, "/artist/"+strconv.FormatInt(id, 10), &a); err != nil {
		return nil, err
	}
	return c.fetch(ctx, a.own())
}

// cover returns the picture of the album a track is on, errGone without one.
func (c *catalogs) cover(ctx context.Context, id int64) ([]byte, error) {
	var t struct {
		catalogError
		Album struct {
			Cover string `json:"cover_xl"`
		} `json:"album"`
	}
	if err := c.song(ctx, "/track/"+strconv.FormatInt(id, 10), &t); err != nil {
		return nil, err
	}
	if strings.Contains(t.Album.Cover, "/cover//") { // the grey one, as of artists
		return nil, errGone
	}
	return c.fetch(ctx, t.Album.Cover)
}

func (c *catalogs) fetch(ctx context.Context, address string) ([]byte, error) {
	if address == "" {
		return nil, errGone
	}
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("a bad address")
	}
	img, status, err := remote(ctx, c.http, req, maxPicture)
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusNotFound:
		return nil, errGone
	case status != http.StatusOK:
		return nil, fmt.Errorf("the picture answered HTTP %d", status)
	}
	return img, nil
}

// written returns the words people wrote down for the songs q finds.
func (c *catalogs) written(ctx context.Context, q string) ([]Words, error) {
	var out []struct {
		Artist       string  `json:"artistName"`
		Track        string  `json:"trackName"`
		Duration     float64 `json:"duration"`
		Instrumental bool    `json:"instrumental"`
		Plain        string  `json:"plainLyrics"`
		Synced       string  `json:"syncedLyrics"`
	}
	if err := c.get(ctx, c.words+"/api/search?"+url.Values{"q": {q}}.Encode(), &out); err != nil {
		return nil, err
	}
	list := []Words{}
	for _, l := range out {
		w := Words{Title: l.Track, Artist: l.Artist, Seconds: int(l.Duration + 0.5)}
		if w.Lines = timedLines(l.Synced); len(w.Lines) == 0 {
			w.Lines = plainLines(l.Plain)
		}
		if l.Instrumental || len(w.Lines) == 0 {
			continue
		}
		if list = append(list, w); len(list) == maxWords {
			break
		}
	}
	return list, nil
}

// timedLines reads "[01:02.34] text"; a line may have several times.
func timedLines(s string) []Line {
	var out []Line
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		var at []int
		for strings.HasPrefix(l, "[") {
			stamp, rest, ok := strings.Cut(l[1:], "]")
			minutes, seconds, colon := strings.Cut(stamp, ":")
			m, errM := strconv.Atoi(minutes)
			sec, errS := strconv.ParseFloat(seconds, 64)
			if !ok || !colon || errM != nil || errS != nil || m < 0 || sec < 0 {
				break
			}
			at = append(at, m*60000+int(sec*1000+0.5))
			l = strings.TrimSpace(rest)
		}
		for _, ms := range at {
			out = append(out, Line{MS: ms, Text: l})
		}
	}
	return out
}

func plainLines(s string) []Line {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []Line
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		out = append(out, Line{MS: -1, Text: strings.TrimSpace(l)})
	}
	return out
}

// post asks the inner API of YouTube at base.
func post(ctx context.Context, client *http.Client, base, method, name, version string, body map[string]any) ([]byte, error) {
	body["context"] = map[string]any{"client": map[string]any{"clientName": name, "clientVersion": version, "hl": "en"}}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, base+"/youtubei/v1/"+method+"?prettyPrint=false", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	out, status, err := remote(ctx, client, req, maxAnswer)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: %w", method, err)
	case status == http.StatusTooManyRequests, status == http.StatusForbidden:
		// 403 is the page "Sorry..." an address gets that asked too much.
		return nil, errLimited
	case status == http.StatusNotFound:
		return nil, errGone
	case status != http.StatusOK:
		return nil, fmt.Errorf("%s answered HTTP %d", method, status)
	}
	return out, nil
}

// webVersion is the version a web client of YouTube names: its day.
func webVersion(major string) string {
	return major + time.Now().UTC().Format("20060102") + ".01.00"
}

// words returns the words of the song of id with their times, errGone when
// YouTube Music has none with times: ytmusicapi 1.12.3, get_lyrics with
// timestamps, which asks as the Android app of YouTube Music.
func (y *youtube) words(ctx context.Context, id string) ([]Line, error) {
	b, err := post(ctx, y.http, y.music, "next", "WEB_REMIX", webVersion("1."), map[string]any{"videoId": id})
	if err != nil {
		return nil, err
	}
	pages, err := collect(b, "browseEndpoint")
	if err != nil {
		return nil, err
	}
	page := ""
	for _, raw := range pages {
		var p struct {
			ID string `json:"browseId"`
		}
		if json.Unmarshal(raw, &p) == nil && strings.HasPrefix(p.ID, "MPLYt") {
			page = p.ID
			break
		}
	}
	if page == "" {
		return nil, errGone
	}
	if b, err = post(ctx, y.http, y.music, "browse", "ANDROID_MUSIC", "7.21.50", map[string]any{"browseId": page}); err != nil {
		return nil, err
	}
	return parseWords(b)
}

func parseWords(b []byte) ([]Line, error) {
	models, err := collect(b, "timedLyricsData")
	if err != nil {
		return nil, err
	}
	for _, raw := range models {
		var rows []struct {
			Text string `json:"lyricLine"`
			Cue  *struct {
				Start string `json:"startTimeMilliseconds"`
			} `json:"cueRange"`
		}
		if json.Unmarshal(raw, &rows) != nil {
			continue
		}
		var out []Line
		for _, r := range rows {
			if r.Cue == nil {
				continue // the credit under the words
			}
			ms, err := strconv.Atoi(r.Cue.Start)
			if err != nil || ms < 0 {
				return nil, fmt.Errorf("a time of the words: %q", r.Cue.Start)
			}
			text := strings.TrimSpace(r.Text)
			if text == "♪" {
				text = "" // a pause
			}
			out = append(out, Line{MS: ms, Text: text})
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return nil, errGone
}

// signedIn is uploads asked through the helper of the engine (its
// GET /candidates), whose requests are of an account of YouTube.
func (c *catalogs) signedIn(ctx context.Context, q string) ([]Video, error) {
	var in struct {
		Candidates []struct {
			ID       string  `json:"video_id"`
			Title    string  `json:"title"`
			Channel  string  `json:"channel"`
			Duration float64 `json:"duration"`
		} `json:"candidates"`
	}
	err := c.get(ctx, c.account+"/candidates?"+url.Values{"q": {q}, "limit": {strconv.Itoa(min(maxRows, 20))}}.Encode(), &in)
	if errors.Is(err, errGone) {
		return []Video{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Video{}
	for _, v := range in.Candidates {
		if !validID(v.ID) {
			continue
		}
		out = append(out, Video{ID: v.ID, Title: v.Title, Artists: []string{v.Channel}, Seconds: int(v.Duration)})
	}
	return out, nil
}

// uploads returns what the search of YouTube itself finds for q: it knows a
// song by a line of its words, which the search of YouTube Music does not.
func (c *catalogs) uploads(ctx context.Context, q string) ([]Video, error) {
	b, err := post(ctx, c.http, c.web, "search", "WEB", webVersion("2."), map[string]any{"query": q})
	if err != nil {
		return nil, err
	}
	var root struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, fmt.Errorf("the search answered no JSON: %w", err)
	}
	if len(root.Contents) == 0 {
		return nil, errors.New("the search answered without results")
	}
	rows, err := collect(root.Contents, "videoRenderer")
	if err != nil {
		return nil, err
	}
	type runs struct {
		Runs []struct {
			Text string `json:"text"`
		} `json:"runs"`
	}
	out := []Video{}
	for _, raw := range rows {
		var r struct {
			ID     string `json:"videoId"`
			Title  runs   `json:"title"`
			Owner  runs   `json:"ownerText"`
			Length struct {
				Text string `json:"simpleText"`
			} `json:"lengthText"`
		}
		if json.Unmarshal(raw, &r) != nil || !validID(r.ID) {
			continue
		}
		v := Video{ID: r.ID, Seconds: seconds(r.Length.Text)}
		for _, t := range r.Title.Runs {
			v.Title += t.Text
		}
		for _, t := range r.Owner.Runs {
			v.Artists = append(v.Artists, t.Text)
		}
		if out = append(out, v); len(out) == maxRows {
			break
		}
	}
	return out, nil
}
