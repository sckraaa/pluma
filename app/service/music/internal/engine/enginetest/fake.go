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

// Package enginetest is an HTTP double of the music engine for tests: the
// Subsonic calls the music service makes and the creation of its account,
// with the answers of the real engine's form (the stand of 2026-12-21,
// docs/ops/music.md), and the faults a test asks for: a slow call, a
// failing one.
package enginetest

import (
	"bytes"
	"crypto/md5" //nolint:gosec // the Subsonic token is md5(password + salt) by the protocol
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
)

// Fault is what a method answers instead of its answer.
type Fault int

const (
	// FaultNone answers.
	FaultNone Fault = iota
	// FaultHTTP answers HTTP 500.
	FaultHTTP
	// FaultSubsonic answers a Subsonic error 0 ("a generic error").
	FaultSubsonic
	// FaultBlocked answers as the engine does while the source refuses the
	// server: HTTP 404 and a Subsonic error 70 that says so.
	FaultBlocked
	// FaultLimited answers HTTP 429 and a Subsonic error 0, as while the
	// source limits the rate of the server.
	FaultLimited
)

// Recording is what the stream of a song gives.
type Recording struct {
	Data []byte
	// Type is the content type, audio/mp4 when empty.
	Type string
	// CutAt ends the connection after so many bytes, CutTimes times (0:
	// never).
	CutAt, CutTimes int
	// Fails answers so many requests with "no source" first.
	Fails int
	// Hold, when not nil, is waited for before the first byte, as the
	// source is.
	Hold chan struct{}
}

// Engine is the double. Its fields may be set before the first call and,
// under Lock, later.
type Engine struct {
	sync.Mutex
	Server *httptest.Server

	// User and Password are the account, once created (Bootstrap) or
	// given.
	User, Password string
	// Albums, Artists by the engine's id; TopSongs by the artist's name;
	// Covers by the cover id. For any other the engine draws a picture:
	// Placeholder for an item of its catalog, PlainPlaceholder for the id
	// NoItem, which names nothing.
	Albums      map[string]*engine.Album
	Artists     map[string]*engine.Artist
	TopSongs    map[string][]engine.Song
	Covers      map[string][]byte
	Placeholder []byte
	// PlainPlaceholder is not the picture of a catalog item.
	PlainPlaceholder []byte
	// Recordings are the streams by the song's id; a song without one has
	// no source. Search is what search3 answers for a query.
	Recordings map[string]*Recording
	Search     map[string]engine.SearchResult
	// Charts are the charts of the countries, Similar the radios by the id
	// of the song or the artist, Lyrics the words by the song's id.
	Charts  map[string][]engine.Song
	Similar map[string][]engine.Song
	Lyrics  map[string]*engine.Lyrics
	// Ranged counts the streams asked for with a Range, of which the
	// engine keeps copies on its disk.
	Ranged int

	// Delay holds the answers of a method (getAlbum…) that long; Faults
	// make a method fail.
	Delay  map[string]time.Duration
	Faults map[string]Fault

	// Calls counts the calls of each method, Clients and Agents record
	// the client names and the User-Agents seen, MaxInflight the most
	// calls at once.
	Calls       map[string]int
	Clients     map[string]bool
	Agents      map[string]bool
	Bootstraps  int
	inflight    int
	MaxInflight int
}

// outsideSongs is the least songCount of a search3 that brings songs: asked
// for fewer, the engine looks through its own library alone, which is empty
// (seen on the stand of 2026-12-22: 12 bring none, 13 bring 13).
const outsideSongs = 13

// NoItem is an id the engine has nothing by.
const NoItem = "0000000000000000000000"

// Drawn is the picture the engine draws for a missing cover, side pixels
// wide: black, with a mark in the middle for an item of its catalog.
func Drawn(side int, marked bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(img, img.Bounds(), image.Black, image.Point{}, draw.Src)
	if marked {
		mark := image.Rect(side*35/100, side*35/100, side*65/100, side*65/100)
		draw.Draw(img, mark, image.NewUniform(color.RGBA{R: 0x7a, G: 0x4d, B: 0xf5, A: 0xff}), image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		panic(err) // a picture of this size always encodes
	}
	return b.Bytes()
}

// New starts a double without an account.
func New() *Engine {
	e := &Engine{
		Albums:           map[string]*engine.Album{},
		Artists:          map[string]*engine.Artist{},
		TopSongs:         map[string][]engine.Song{},
		Covers:           map[string][]byte{},
		Placeholder:      Drawn(600, true),
		PlainPlaceholder: Drawn(600, false),
		Recordings:       map[string]*Recording{},
		Search:           map[string]engine.SearchResult{},
		Charts:           map[string][]engine.Song{},
		Similar:          map[string][]engine.Song{},
		Lyrics:           map[string]*engine.Lyrics{},
		Delay:            map[string]time.Duration{},
		Faults:           map[string]Fault{},
		Calls:            map[string]int{},
		Clients:          map[string]bool{},
		Agents:           map[string]bool{},
	}
	e.Server = httptest.NewServer(http.HandlerFunc(e.serve))
	return e
}

// Close stops the double.
func (e *Engine) Close() { e.Server.Close() }

// CallsOf returns how many calls method had.
func (e *Engine) CallsOf(method string) int {
	e.Lock()
	defer e.Unlock()
	return e.Calls[method]
}

func (e *Engine) serve(w http.ResponseWriter, r *http.Request) {
	e.Lock()
	e.Agents[r.UserAgent()] = true
	if r.URL.Path == "/api/admin/accounts/bootstrap" {
		e.bootstrap(w, r)
		e.Unlock()
		return
	}
	method, ok := strings.CutPrefix(r.URL.Path, "/rest/")
	method = strings.TrimSuffix(method, ".view")
	if !ok {
		e.Unlock()
		http.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	e.Calls[method]++
	e.Clients[q.Get("c")] = true
	e.inflight++
	e.MaxInflight = max(e.MaxInflight, e.inflight)
	delay, fault := e.Delay[method], e.Faults[method]
	e.Unlock()
	defer func() {
		e.Lock()
		e.inflight--
		e.Unlock()
	}()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	switch fault {
	case FaultHTTP:
		http.Error(w, "engine failure", http.StatusInternalServerError)
		return
	case FaultSubsonic:
		failed(w, 0, "A generic error.")
		return
	case FaultBlocked:
		failedHTTP(w, http.StatusNotFound, 70, "Songs from the web are blocked on this server right now.")
		return
	case FaultLimited:
		w.Header().Set("Retry-After", "60")
		failedHTTP(w, http.StatusTooManyRequests, 0, "Too many songs from the web right now. Try again in a few minutes.")
		return
	}
	if method == "stream" {
		e.stream(w, r)
		return
	}
	e.Lock()
	defer e.Unlock()
	if !e.authorized(q.Get("u"), q.Get("t"), q.Get("s")) || q.Get("f") != "json" || q.Get("v") == "" || q.Get("c") == "" {
		failed(w, 40, "Wrong username or password")
		return
	}
	switch method {
	case "ping":
		ok200(w, nil)
	case "getAlbum":
		if a, found := e.Albums[q.Get("id")]; found {
			ok200(w, map[string]any{"album": a})
		} else {
			failed(w, 70, "Album not found")
		}
	case "getArtist":
		if a, found := e.Artists[q.Get("id")]; found {
			ok200(w, map[string]any{"artist": a})
		} else {
			failed(w, 70, "Artist not found")
		}
	case "getTopSongs":
		ok200(w, map[string]any{"topSongs": map[string]any{"song": e.TopSongs[q.Get("artist")]}})
	case "search3":
		r := e.Search[q.Get("query")]
		if n, err := strconv.Atoi(q.Get("songCount")); err != nil || n < outsideSongs {
			r.Songs = nil
		}
		ok200(w, map[string]any{"searchResult3": engine.SearchResult{
			Songs:   first(r.Songs, q.Get("songCount")),
			Albums:  first(r.Albums, q.Get("albumCount")),
			Artists: first(r.Artists, q.Get("artistCount")),
		}})
	case "getTopChart":
		entries := []map[string]any{}
		for i, s := range e.Charts[q.Get("country")] {
			entries = append(entries, map[string]any{"rank": i + 1, "song": s})
		}
		ok200(w, map[string]any{"topSongs": map[string]any{"country": q.Get("country"), "entry": entries}})
	case "getSimilarSongs2":
		// An id it does not know answers no similarSongs2 at all.
		if songs, found := e.Similar[q.Get("id")]; found {
			ok200(w, map[string]any{"similarSongs2": map[string]any{"song": songs}})
		} else {
			ok200(w, nil)
		}
	case "getLyricsBySongId":
		ok200(w, map[string]any{"lyricsList": map[string]any{"structuredLyrics": structuredLyrics(e.Lyrics[q.Get("id")])}})
	case "getCoverArt":
		img, found := e.Covers[q.Get("id")]
		if !found {
			img = e.Placeholder
			if q.Get("id") == NoItem {
				img = e.PlainPlaceholder
			}
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(img)
	default:
		failed(w, 0, "Unknown method")
	}
}

// first returns at most count of rows.
func first[T any](rows []T, count string) []T {
	n, err := strconv.Atoi(count)
	if err != nil {
		return nil
	}
	return rows[:min(len(rows), n)]
}

// structuredLyrics are the words as OpenSubsonic writes them: a line of
// lyrics that are not synced has no start.
func structuredLyrics(l *engine.Lyrics) []map[string]any {
	if l == nil {
		return []map[string]any{}
	}
	lines := make([]map[string]any, 0, len(l.Lines))
	for _, line := range l.Lines {
		m := map[string]any{"value": line.Text}
		if l.Synced {
			m["start"] = line.StartMS
		}
		lines = append(lines, m)
	}
	return []map[string]any{{"lang": "xxx", "synced": l.Synced, "offset": 0, "line": lines}}
}

// stream gives the recording of a song, whole.
func (e *Engine) stream(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	e.Lock()
	if !e.authorized(q.Get("u"), q.Get("t"), q.Get("s")) {
		e.Unlock()
		failed(w, 40, "Wrong username or password")
		return
	}
	if r.Header.Get("Range") != "" {
		e.Ranged++
	}
	rec, ok := e.Recordings[q.Get("id")]
	if ok && rec.Fails > 0 {
		rec.Fails--
		ok = false
	}
	if !ok {
		e.Unlock()
		failedHTTP(w, http.StatusNotFound, 70, "No playable source found for this track")
		return
	}
	data, typ, hold, cut := rec.Data, rec.Type, rec.Hold, 0
	if rec.CutTimes > 0 {
		rec.CutTimes--
		cut = rec.CutAt
	}
	e.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-r.Context().Done():
			return
		}
	}
	if typ == "" {
		typ = "audio/mp4"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if cut > 0 {
		_, _ = w.Write(data[:cut])
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	}
	_, _ = w.Write(data)
}

// bootstrap creates the first account, as the engine does while it has
// none (its controllers/admin/accounts.rs).
func (e *Engine) bootstrap(w http.ResponseWriter, r *http.Request) {
	e.Bootstraps++
	if r.Method != http.MethodPost || r.Header.Get("X-Octo-Admin") == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if e.User != "" {
		http.Error(w, "an owner exists", http.StatusConflict)
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Username == "" || body.Password == "" {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	e.User, e.Password = body.Username, body.Password
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (e *Engine) authorized(u, t, s string) bool {
	if e.User == "" || u != e.User || s == "" {
		return false
	}
	sum := md5.Sum([]byte(e.Password + s)) //nolint:gosec // see the import
	return t == hex.EncodeToString(sum[:])
}

func ok200(w http.ResponseWriter, fields map[string]any) {
	resp := map[string]any{"status": "ok", "version": "1.16.1", "openSubsonic": true}
	for k, v := range fields {
		resp[k] = v
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": resp})
}

func failed(w http.ResponseWriter, code int, message string) {
	failedHTTP(w, http.StatusOK, code, message)
}

func failedHTTP(w http.ResponseWriter, status, code int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{
		"status": "failed", "version": "1.16.1",
		"error": map[string]any{"code": code, "message": message},
	}})
}
