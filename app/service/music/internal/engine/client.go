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

// Package engine is the client of the music engine (ADR 0077 §3): an
// OpenSubsonic server that the music service alone calls, under the one
// account of the service. Every call of the service goes through one gate,
// a bound on the calls at once with a queue behind it, so that the engine,
// which answered nothing to most of a burst of searches on the stand
// (music-prototype eval/README.md), is never asked more than it serves.
//
// The client names itself by its own client name and User-Agent, never by
// the engine's (the engine's TRADEMARK.md forbids presenting another app as
// one of its own).
package engine

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // the Subsonic token is md5(password + salt) by the protocol; the call never leaves music_net
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	// apiVersion is the Subsonic version the client speaks.
	apiVersion = "1.16.1"
	// ClientName is the Subsonic client name (the c parameter) and
	// UserAgent the User-Agent of every call: the service's own.
	ClientName = "pluma-music"
	UserAgent  = "Pluma-Music/1.0"

	// adminHeader is the header the engine wants on every write of its
	// admin API (its middleware/admin_guard.rs), the creation of the first
	// account included. It is the engine's name for it, not ours.
	adminHeader = "X-Octo-Admin"

	// maxAnswer bounds a JSON answer: an artist with all its albums is some
	// tens of KB.
	maxAnswer = 8 << 20
	// MaxCover bounds a cover: the engine's covers are JPEGs of 100 to 300
	// KB at 1000 px.
	MaxCover = 8 << 20
	// maxDrain is how much of a refused answer is read so that the
	// connection can be used again.
	maxDrain = 64 << 10

	// Subsonic error codes (subsonic.org/pages/api.jsp, "Error handling").
	codeWrongCredentials = 40
	codeNotFound         = 70

	// bootstrapEvery bounds the attempts to create the service's account
	// while the engine refuses its credentials.
	bootstrapEvery = time.Minute
	// placeholderID names no cover: the engine answers it with the picture
	// it draws for any missing cover (its media.rs serve_placeholder),
	// which a cover of the catalog is compared against.
	placeholderID  = "0000000000000000000000"
	placeholderTTL = time.Hour

	// DefaultStreams is Config.Streams when it is not set.
	DefaultStreams = 5

	// coverQueue is how many covers may wait for a slot of the covers.
	coverQueue = 32
)

var (
	// ErrUnavailable is an engine that cannot answer now: down, overloaded,
	// slow past the timeout, refusing the service's credentials, or
	// answering what the client does not understand.
	ErrUnavailable = errors.New("engine: unavailable")
	// ErrNotFound is an id the engine does not know (Subsonic error 70).
	ErrNotFound = errors.New("engine: not found")
	// ErrNoCover is an item the engine has no cover for.
	ErrNoCover = errors.New("engine: no cover")

	errCredentials = errors.New("engine: the credentials are refused")
)

// Config is Engine of music.yaml.
type Config struct {
	// URL is the root of the engine, http://music-engine:8080 in Docker.
	URL string
	// User and Password are the service's account in the engine. The
	// service creates it on the engine's first start (bootstrap below).
	User     string `json:",default=pluma"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	Password string
	// Slots is how many calls the whole service makes to the engine at
	// once, Queue how many more may wait for a slot; a call past both is
	// refused (MUSIC_UNAVAILABLE).
	Slots int `json:",default=4"`  //nolint:staticcheck // a go-zero conf option, not encoding/json's
	Queue int `json:",default=64"` //nolint:staticcheck // as above
	// Timeout bounds one call, its wait in the queue included.
	Timeout time.Duration `json:",default=15s"` //nolint:staticcheck // a go-zero conf option, not encoding/json's
	// Streams is how many recordings the whole service takes from the
	// source at once (stream.go), StreamQueue how many more may wait. They
	// are apart from Slots: a stream lasts seconds and must not keep a user
	// from the catalog. The YouTube helper runs 5 yt-dlp at once.
	Streams     int `json:",default=5"`  //nolint:staticcheck // a go-zero conf option, not encoding/json's
	StreamQueue int `json:",default=64"` //nolint:staticcheck // as above
	// LyricsBudget is how long the engine looks for the words of a song
	// before it answers "none" and goes on looking (its 4 s, a little less
	// here: Client.Lyrics).
	LyricsBudget time.Duration `json:",default=3500ms"` //nolint:staticcheck // as above
}

// Client calls the engine.
type Client struct {
	base     string
	user     string
	password string
	timeout  time.Duration
	http     *http.Client
	gate     *gate
	// covers bounds the covers fetched at once to part of the slots of
	// gate (coverSlots), so that the covers of a long list never take the
	// engine from the calls a user waits for.
	covers *gate
	// streams bounds the recordings taken from the source (StreamSlot).
	streams *gate
	now     func() time.Time
	// lyricsBudget is Config.LyricsBudget.
	lyricsBudget time.Duration

	bootMu   sync.Mutex
	bootTry  time.Time // the last attempt to create the account
	bootDone time.Time // when it was last created

	coverMu       sync.Mutex
	placeholder   [sha256.Size]byte
	placeholderAt time.Time
}

// New returns a client of the engine of c.
func New(c Config) (*Client, error) {
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("engine: URL %q is not an http(s) address", c.URL)
	}
	if c.User == "" || len(c.Password) < 16 {
		return nil, errors.New("engine: the account needs a user and a password of at least 16 characters (MUSIC_ENGINE_PASSWORD)")
	}
	if c.Slots <= 0 || c.Queue < 0 || c.Timeout <= 0 {
		return nil, fmt.Errorf("engine: slots %d, queue %d, timeout %v", c.Slots, c.Queue, c.Timeout)
	}
	if c.Streams == 0 {
		c.Streams = DefaultStreams
	}
	if c.Streams < 0 || c.StreamQueue < 0 {
		return nil, fmt.Errorf("engine: streams %d, queue of streams %d", c.Streams, c.StreamQueue)
	}
	if c.LyricsBudget <= 0 {
		c.LyricsBudget = DefaultLyricsBudget
	}
	return &Client{
		base:     strings.TrimRight(c.URL, "/"),
		user:     c.User,
		password: c.Password,
		timeout:  c.Timeout,
		http: &http.Client{Transport: &http.Transport{
			// The engine is on the local network: never through a proxy
			// of the environment.
			Proxy:               nil,
			MaxIdleConnsPerHost: c.Slots,
			IdleConnTimeout:     90 * time.Second,
		}},
		gate:    newGate(c.Slots, c.Queue, callGauges),
		covers:  newGate(coverSlots(c.Slots), coverQueue, nil),
		streams: newGate(c.Streams, c.StreamQueue, streamGauges),
		now:     time.Now,

		lyricsBudget: c.LyricsBudget,
	}, nil
}

// Ping checks that the engine answers and takes the service's account.
func (c *Client) Ping(ctx context.Context) error {
	return c.call(ctx, "ping", nil, nil)
}

// Album returns the album of the engine's id with its songs.
func (c *Client) Album(ctx context.Context, id string) (*Album, error) {
	var out struct {
		Album *Album `json:"album"`
	}
	if err := c.call(ctx, "getAlbum", url.Values{"id": {id}}, &out); err != nil {
		return nil, err
	}
	if out.Album == nil {
		return nil, fmt.Errorf("%w: getAlbum answered no album", ErrUnavailable)
	}
	return out.Album, nil
}

// Artist returns the artist of the engine's id with its albums.
func (c *Client) Artist(ctx context.Context, id string) (*Artist, error) {
	var out struct {
		Artist *Artist `json:"artist"`
	}
	if err := c.call(ctx, "getArtist", url.Values{"id": {id}}, &out); err != nil {
		return nil, err
	}
	if out.Artist == nil {
		return nil, fmt.Errorf("%w: getArtist answered no artist", ErrUnavailable)
	}
	return out.Artist, nil
}

// TopSongs returns at most count of the most popular songs of the artist
// named name (the Subsonic call takes the name, not an id).
func (c *Client) TopSongs(ctx context.Context, name string, count int) ([]Song, error) {
	var out struct {
		TopSongs *struct {
			Songs []Song `json:"song"`
		} `json:"topSongs"`
	}
	if err := c.call(ctx, "getTopSongs", url.Values{"artist": {name}, "count": {strconv.Itoa(count)}}, &out); err != nil {
		return nil, err
	}
	if out.TopSongs == nil {
		return nil, nil
	}
	return out.TopSongs.Songs, nil
}

// Counts are how many rows of each kind a search asks for.
type Counts struct{ Songs, Albums, Artists int }

// Search returns what the catalog has for query, each kind in the engine's
// order; nothing found is an empty result.
func (c *Client) Search(ctx context.Context, query string, n Counts) (*SearchResult, error) {
	var out struct {
		Result SearchResult `json:"searchResult3"`
	}
	if err := c.call(ctx, "search3", url.Values{
		"query":       {query},
		"songCount":   {strconv.Itoa(n.Songs)},
		"albumCount":  {strconv.Itoa(n.Albums)},
		"artistCount": {strconv.Itoa(n.Artists)},
	}, &out); err != nil {
		return nil, err
	}
	return &out.Result, nil
}

// coverSlots is how many of the slots covers may take at once: at most
// half, at least one.
func coverSlots(slots int) int {
	return max(1, slots/2)
}

// acquireCover takes a slot for a cover: one of the covers' own, waited for
// in their own queue, and then a free slot of the gate, never a place in
// its queue. A cover is fetched for a later answer, so it yields to the
// calls of users: with no free slot it is refused at once (ErrBusy).
func (c *Client) acquireCover(ctx context.Context) (func(), error) {
	releaseCover, err := c.covers.acquire(ctx)
	if err != nil {
		return nil, err
	}
	release, ok := c.gate.tryAcquire()
	if !ok {
		releaseCover()
		return nil, ErrBusy
	}
	return func() {
		release()
		releaseCover()
	}, nil
}

// CoverArt returns the cover of the engine's cover id at about size
// pixels, ErrNoCover when the engine has none: it answers a missing cover
// with its own placeholder picture, which is recognized by its bytes. A
// cover yields to the other calls (acquireCover): with the engine busy it
// fails with ErrNoSlot.
func (c *Client) CoverArt(ctx context.Context, id string, size int) ([]byte, error) {
	var img []byte
	err := c.run(ctx, "getCoverArt", c.acquireCover, func(ctx context.Context) error {
		return c.withAccount(ctx, func(ctx context.Context) error {
			var err error
			img, err = c.cover(ctx, id, size)
			if err != nil {
				return err
			}
			sum, err := c.placeholderSum(ctx)
			if err != nil {
				return err
			}
			if sha256.Sum256(img) == sum {
				return ErrNoCover
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return img, nil
}

// placeholderSum is the hash of the engine's picture of a missing cover,
// asked again every placeholderTTL (a new engine may draw another).
func (c *Client) placeholderSum(ctx context.Context) ([sha256.Size]byte, error) {
	c.coverMu.Lock()
	defer c.coverMu.Unlock()
	if !c.placeholderAt.IsZero() && c.now().Sub(c.placeholderAt) < placeholderTTL {
		return c.placeholder, nil
	}
	img, err := c.cover(ctx, placeholderID, 0)
	if err != nil {
		if errors.Is(err, ErrNoCover) {
			// An engine that answers a missing cover with an error rather
			// than a picture: no picture is the placeholder.
			c.placeholder, c.placeholderAt = [sha256.Size]byte{}, c.now()
			return c.placeholder, nil
		}
		return [sha256.Size]byte{}, err
	}
	c.placeholder, c.placeholderAt = sha256.Sum256(img), c.now()
	return c.placeholder, nil
}

// cover fetches a cover in the slot of its caller.
func (c *Client) cover(ctx context.Context, id string, size int) ([]byte, error) {
	params := url.Values{"id": {id}}
	if size > 0 {
		params.Set("size", strconv.Itoa(size))
	}
	resp, err := c.get(ctx, "getCoverArt", params)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mt == "application/json" || mt == "text/xml" || mt == "application/xml" {
		var out struct{}
		err := c.decode(resp, &out)
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNoCover
		}
		if err == nil {
			err = fmt.Errorf("%w: getCoverArt answered %s without a picture", ErrUnavailable, mt)
		}
		return nil, err
	}
	if !strings.HasPrefix(mt, "image/") {
		return nil, fmt.Errorf("%w: getCoverArt answered %q", ErrUnavailable, mt)
	}
	img, err := io.ReadAll(io.LimitReader(resp.Body, MaxCover+1))
	if err != nil {
		return nil, fmt.Errorf("%w: getCoverArt: %v", ErrUnavailable, err)
	}
	if len(img) > MaxCover {
		return nil, fmt.Errorf("%w: a cover over %d bytes", ErrUnavailable, MaxCover)
	}
	if len(img) == 0 {
		return nil, ErrNoCover
	}
	return img, nil
}

// call makes a Subsonic call in a slot of the gate and decodes its answer
// into out (nil: only its status).
func (c *Client) call(ctx context.Context, method string, params url.Values, out any) error {
	return c.slot(ctx, method, func(ctx context.Context) error {
		return c.withAccount(ctx, func(ctx context.Context) error {
			return c.callOnce(ctx, method, params, out)
		})
	})
}

// withAccount runs fn, and once more when the engine refused the
// credentials and the service's account was created since (ensureAccount).
func (c *Client) withAccount(ctx context.Context, fn func(context.Context) error) error {
	started := c.now()
	err := fn(ctx)
	if errors.Is(err, errCredentials) && c.ensureAccount(ctx, started) {
		err = fn(ctx)
	}
	if errors.Is(err, errCredentials) {
		err = fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return err
}

// slot runs fn with a slot of the gate, within the timeout of a call, and
// counts the result.
func (c *Client) slot(ctx context.Context, method string, fn func(context.Context) error) error {
	return c.run(ctx, method, c.gate.acquire, fn)
}

// run runs fn with a slot taken by acquire, within the timeout of a call,
// and counts the result.
func (c *Client) run(ctx context.Context, method string, acquire func(context.Context) (func(), error), fn func(context.Context) error) error {
	start := c.now()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	release, err := acquire(ctx)
	if err != nil {
		result := "unavailable"
		if errors.Is(err, ErrBusy) {
			result = "busy"
		}
		metricCalls.Inc(method, result)
		return fmt.Errorf("%w: %s: %w: %w", ErrUnavailable, method, ErrNoSlot, err)
	}
	err = fn(ctx)
	release()
	metricSeconds.ObserveFloat(c.now().Sub(start).Seconds(), method)
	switch {
	case err == nil:
		metricCalls.Inc(method, "ok")
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrNoCover):
		metricCalls.Inc(method, "not_found")
	default:
		metricCalls.Inc(method, "unavailable")
	}
	return err
}

func (c *Client) callOnce(ctx context.Context, method string, params url.Values, out any) error {
	resp, err := c.get(ctx, method, params)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return c.decode(resp, out)
}

// get sends a Subsonic GET (send) and refuses every answer but HTTP 200.
func (c *Client) get(ctx context.Context, method string, params url.Values) (*http.Response, error) {
	resp, err := c.send(ctx, method, params)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrain))
		resp.Body.Close()
		return nil, fmt.Errorf("%w: %s answered HTTP %d", ErrUnavailable, method, resp.StatusCode)
	}
	return resp, nil
}

// send sends a Subsonic GET with the service's credentials: a new salt and
// its token for every call (u, t, s). The address carries them, so no
// error of this client ever includes it.
func (c *Client) send(ctx context.Context, method string, params url.Values) (*http.Response, error) {
	q := url.Values{}
	for k, v := range params {
		q[k] = v
	}
	salt, err := newSalt()
	if err != nil {
		return nil, err
	}
	sum := md5.Sum([]byte(c.password + salt)) //nolint:gosec // see the import
	q.Set("u", c.user)
	q.Set("t", hex.EncodeToString(sum[:]))
	q.Set("s", salt)
	q.Set("v", apiVersion)
	q.Set("c", ClientName)
	q.Set("f", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/rest/"+method+".view?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("engine: %s: %w", method, scrub(err))
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrUnavailable, method, scrub(err))
	}
	return resp, nil
}

// decode reads a Subsonic JSON answer: its status, its error and the rest
// into out.
func (c *Client) decode(resp *http.Response, out any) error {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return fmt.Errorf("%w: reading an answer: %v", ErrUnavailable, err)
	}
	if len(body) > maxAnswer {
		return fmt.Errorf("%w: an answer over %d bytes", ErrUnavailable, maxAnswer)
	}
	var env struct {
		Response json.RawMessage `json:"subsonic-response"`
	}
	if err := json.Unmarshal(body, &env); err != nil || len(env.Response) == 0 {
		return fmt.Errorf("%w: not a Subsonic answer", ErrUnavailable)
	}
	var head struct {
		Status string `json:"status"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(env.Response, &head); err != nil {
		return fmt.Errorf("%w: a Subsonic answer of another form: %v", ErrUnavailable, err)
	}
	if head.Status != "ok" {
		subsonicError, message := 0, ""
		if head.Error != nil {
			subsonicError, message = head.Error.Code, head.Error.Message
		}
		switch subsonicError {
		case codeWrongCredentials:
			return errCredentials
		case codeNotFound:
			return ErrNotFound
		}
		return fmt.Errorf("%w: Subsonic error %d: %s", ErrUnavailable, subsonicError, message)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(env.Response, out); err != nil {
		return fmt.Errorf("%w: a Subsonic answer of another form: %v", ErrUnavailable, err)
	}
	return nil
}

// ensureAccount is called after the engine refused the credentials of a
// call started at started. It tells whether to call again: the account
// was created since (here or by a call alongside). It creates the account
// at most once every bootstrapEvery: the engine accepts that only while it
// has no account at all (its controllers/admin/accounts.rs bootstrap),
// which is a new engine or one whose data was lost.
func (c *Client) ensureAccount(ctx context.Context, started time.Time) bool {
	c.bootMu.Lock()
	defer c.bootMu.Unlock()
	if c.bootDone.After(started) {
		return true
	}
	if !c.bootTry.IsZero() && c.now().Sub(c.bootTry) < bootstrapEvery {
		return false
	}
	c.bootTry = c.now()
	if err := c.bootstrap(ctx); err != nil {
		logx.WithContext(ctx).Errorf("engine: the account of the music service: %v", err)
		return false
	}
	c.bootDone = c.now()
	logx.WithContext(ctx).Infof("engine: created the account of the music service in a new engine")
	return true
}

func (c *Client) bootstrap(ctx context.Context) error {
	body, err := json.Marshal(map[string]string{
		"username":    c.user,
		"password":    c.password,
		"displayName": "Pluma",
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/admin/accounts/bootstrap", bytes.NewReader(body))
	if err != nil {
		return scrub(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set(adminHeader, "1")
	resp, err := c.http.Do(req)
	if err != nil {
		return scrub(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrain))
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		return nil
	case http.StatusConflict:
		return errors.New("the engine has an account already and refuses the credentials of MUSIC_ENGINE_PASSWORD (docs/ops/music.md)")
	default:
		return fmt.Errorf("creating the account: HTTP %d", resp.StatusCode)
	}
}

// scrub drops the address from an error of net/http: it carries the
// credentials of the call.
func scrub(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func newSalt() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("engine: salt: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
