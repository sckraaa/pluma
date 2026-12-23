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

// Package musicsignin is the sign-in of a person to another music service,
// by which their whole library moves here (task 166).
//
// A sign-in goes through three hands and lives in Redis meanwhile:
//
//	the music service  Create  for the user who asked in the app
//	links, in the browser  Open  sends the browser to the service, bound to
//	                       it by a cookie; Return  takes what the service
//	                       answered and gives the browser a ticket
//	the music service  Take  for the user who shows the ticket in the app
//
// Only the user who began a sign-in ends it, with the ticket that the browser
// brought back to the app of the very device. So a link to somebody else's
// sign-in moves nobody's library to that somebody: the ticket comes to the
// app of the person who signed in, where it is of no use.
//
// The code of the service is worth nothing without the secret of our
// application there, which only the reader has (app/ops/musicclips).
package musicsignin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/zeromicro/go-zero/core/stores/kv"
)

const (
	// TTL is how long a sign-in may take in the browser.
	TTL = 15 * time.Minute
	// ReadTTL bounds the reading of the library after it: a reading not
	// ended by then was cut short, by a restart. It has room for the wait
	// for a turn and for the time a reading may take (app/ops/musicclips).
	ReadTTL = 40 * time.Minute

	secretBytes = 32
)

// The names of the services, as the clients know them.
const (
	YouTube = "youtube"
	Spotify = "spotify"
)

// Why a library was not read, as the clients read it.
const (
	// ErrorEmpty is a library without a list that could be read.
	ErrorEmpty = "EMPTY"
	// ErrorRefused is a service that does not let this account in, or let it
	// give too little.
	ErrorRefused = "REFUSED"
	// ErrorLimited is a service that lets nobody read any more for now.
	ErrorLimited = "LIMITED"
	// ErrorPartial is a library handed over without some of its lists, which
	// the service would not give.
	ErrorPartial = "PARTIAL"
	// ErrorTooMuch is more lists than a person may have on their way.
	ErrorTooMuch = "TOO_MUCH"
	// ErrorFailed is all else.
	ErrorFailed = "FAILED"
)

// ErrInvalid is a sign-in that is not there, is over, is somebody else's or
// is not where the step wants it.
var ErrInvalid = errors.New("musicsignin: no such sign-in")

// Service is a music service people sign in to.
type Service struct {
	Name string
	// ClientID is that of our application there.
	ClientID  string
	authorize string
	params    map[string]string
}

// Services are those whose application is set up, in the order of the
// clients' screens. The scopes are of reading alone.
func Services(googleID, spotifyID string) []Service {
	var out []Service
	if googleID != "" {
		out = append(out, Service{Name: YouTube, ClientID: googleID, authorize: "https://accounts.google.com/o/oauth2/v2/auth", params: map[string]string{
			"scope": "https://www.googleapis.com/auth/youtube.readonly",
			// Whose library moves is chosen each time.
			"prompt": "select_account",
		}})
	}
	if spotifyID != "" {
		out = append(out, Service{Name: Spotify, ClientID: spotifyID, authorize: "https://accounts.spotify.com/authorize", params: map[string]string{
			"scope":       "user-library-read playlist-read-private playlist-read-collaborative",
			"show_dialog": "true",
		}})
	}
	return out
}

// Find is the service of name.
func Find(list []Service, name string) (Service, bool) {
	for _, s := range list {
		if s.Name == name {
			return s, true
		}
	}
	return Service{}, false
}

// AuthorizeURL is the page of the service that asks the person, which then
// sends the browser to redirect with state.
func (s Service) AuthorizeURL(redirect, state string) string {
	q := url.Values{"client_id": {s.ClientID}, "redirect_uri": {redirect}, "response_type": {"code"}, "state": {state}}
	for k, v := range s.params {
		q.Set(k, v)
	}
	return s.authorize + "?" + q.Encode()
}

// SignIn is where a sign-in is.
type SignIn struct {
	ID      string
	Service string
	// Reading and Done tell the library being read and handed over; Error is
	// why it was not, or not all of it.
	Reading, Done bool
	Error         string
}

// Grant is what the reader needs of the service's answer.
type Grant struct {
	Service string
	// Code is exchanged once, with Redirect, the address it came to.
	Code     string
	Redirect string
}

// Store keeps the sign-ins.
type Store struct {
	kv kv.Store
}

// NewStore keeps them in store, which the music service and links share.
func NewStore(store kv.Store) *Store { return &Store{kv: store} }

func key(id string) string { return "music_signin:" + id }

// Every step is a script on the one key: a sign-in moves on once.
const (
	createScript = `
redis.call('HSET', KEYS[1], 'user', ARGV[1], 'service', ARGV[2], 'state', 'new')
redis.call('EXPIRE', KEYS[1], ARGV[3])
return 1`

	// ARGV browser, redirect. The page may be opened again until the
	// service answered; the last browser counts.
	openScript = `
local v = redis.call('HMGET', KEYS[1], 'state', 'service')
if v[1] ~= 'new' and v[1] ~= 'open' then return '' end
redis.call('HSET', KEYS[1], 'state', 'open', 'browser', ARGV[1], 'redirect', ARGV[2])
return v[2]`

	// ARGV browser, code, ticket.
	returnScript = `
local v = redis.call('HMGET', KEYS[1], 'state', 'browser')
if v[1] ~= 'open' or v[2] ~= ARGV[1] then return 0 end
redis.call('HSET', KEYS[1], 'state', 'back', 'code', ARGV[2], 'ticket', ARGV[3])
return 1`

	// ARGV user, ticket, ttl. The code leaves the store with the step.
	takeScript = `
local v = redis.call('HMGET', KEYS[1], 'state', 'user', 'ticket', 'service', 'code', 'redirect')
if v[1] ~= 'back' or v[2] ~= ARGV[1] or v[3] ~= ARGV[2] then return {} end
redis.call('HSET', KEYS[1], 'state', 'reading')
redis.call('HDEL', KEYS[1], 'code', 'ticket', 'browser', 'redirect')
redis.call('EXPIRE', KEYS[1], ARGV[3])
return {v[4], v[5], v[6]}`

	// ARGV state, error.
	endScript = `
if redis.call('HGET', KEYS[1], 'state') ~= 'reading' then return 0 end
redis.call('HSET', KEYS[1], 'state', ARGV[1], 'error', ARGV[2])
return 1`
)

// Valid tells a text of Secret's from one somebody made up.
func Valid(s string) bool { return valid(s) }

// Secret is a random text nobody guesses, for an id, a ticket or a cookie.
func Secret() (string, error) {
	b := make([]byte, secretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("musicsignin: read random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// valid tells what Secret makes from what somebody made up.
func valid(s string) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && len(b) == secretBytes
}

// digest is what is kept of a secret.
func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// Create begins a sign-in of user to service.
func (s *Store) Create(ctx context.Context, user int64, service string) (*SignIn, error) {
	id, err := Secret()
	if err != nil {
		return nil, err
	}
	if _, err = s.kv.EvalCtx(ctx, createScript, key(id), user, service, int(TTL/time.Second)); err != nil {
		return nil, fmt.Errorf("musicsignin: create: %w", err)
	}
	return &SignIn{ID: id, Service: service}, nil
}

// Open is the browser that holds the secret browser at the start of the
// sign-in; the service answers to redirect. It returns the service's name.
func (s *Store) Open(ctx context.Context, id, browser, redirect string) (string, error) {
	if !valid(id) || !valid(browser) {
		return "", ErrInvalid
	}
	res, err := s.kv.EvalCtx(ctx, openScript, key(id), digest(browser), redirect)
	if err != nil {
		return "", fmt.Errorf("musicsignin: open: %w", err)
	}
	service, _ := res.(string)
	if service == "" {
		return "", ErrInvalid
	}
	return service, nil
}

// Return is that browser back with the code of the service. The ticket is
// for the app.
func (s *Store) Return(ctx context.Context, id, browser, code string) (ticket string, err error) {
	if !valid(id) || !valid(browser) || code == "" {
		return "", ErrInvalid
	}
	if ticket, err = Secret(); err != nil {
		return "", err
	}
	res, err := s.kv.EvalCtx(ctx, returnScript, key(id), digest(browser), code, digest(ticket))
	if err != nil {
		return "", fmt.Errorf("musicsignin: return: %w", err)
	}
	if n, _ := res.(int64); n != 1 {
		return "", ErrInvalid
	}
	return ticket, nil
}

// Take gives the grant to the user who began the sign-in, once; the library
// is being read from then on, until End.
func (s *Store) Take(ctx context.Context, user int64, id, ticket string) (*Grant, error) {
	if !valid(id) || !valid(ticket) {
		return nil, ErrInvalid
	}
	res, err := s.kv.EvalCtx(ctx, takeScript, key(id), user, digest(ticket), int(ReadTTL/time.Second))
	if err != nil {
		return nil, fmt.Errorf("musicsignin: take: %w", err)
	}
	list, _ := res.([]any)
	if len(list) != 3 {
		return nil, ErrInvalid
	}
	g := &Grant{}
	g.Service, _ = list[0].(string)
	g.Code, _ = list[1].(string)
	g.Redirect, _ = list[2].(string)
	return g, nil
}

// End tells that the library was handed over, or why it was not: why is one
// of the Error constants. With done and why some of it is missing.
func (s *Store) End(ctx context.Context, id string, done bool, why string) error {
	state := "failed"
	if done {
		state = "done"
	}
	if _, err := s.kv.EvalCtx(ctx, endScript, key(id), state, why); err != nil {
		return fmt.Errorf("musicsignin: end: %w", err)
	}
	return nil
}

// Get is where the sign-in of user is.
func (s *Store) Get(ctx context.Context, user int64, id string) (*SignIn, error) {
	if !valid(id) {
		return nil, ErrInvalid
	}
	v, err := s.kv.HgetallCtx(ctx, key(id))
	if err != nil {
		return nil, fmt.Errorf("musicsignin: get: %w", err)
	}
	if v["user"] != strconv.FormatInt(user, 10) {
		return nil, ErrInvalid
	}
	return &SignIn{ID: id, Service: v["service"], Reading: v["state"] == "reading", Done: v["state"] == "done", Error: v["error"]}, nil
}
