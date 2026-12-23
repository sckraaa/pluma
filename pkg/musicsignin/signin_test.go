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

package musicsignin

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

func testStore(t *testing.T) (*miniredis.Miniredis, *Store) {
	t.Helper()
	mr := miniredis.RunT(t)
	return mr, NewStore(kv.NewStore(kv.KvConf{cache.NodeConf{
		RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType, DisableIdentity: true},
		Weight:    100,
	}}))
}

func secret(t *testing.T) string {
	t.Helper()
	s, err := Secret()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func invalid(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("%s: %v", what, err)
	}
}

func TestSignIn(t *testing.T) {
	ctx := context.Background()
	mr, s := testStore(t)
	const alice, mallory, redirect = 1, 2, "https://oauth.example/music/callback"
	in, err := s.Create(ctx, alice, YouTube)
	if err != nil {
		t.Fatal(err)
	}
	browser, other := secret(t), secret(t)
	if _, err = s.Return(ctx, in.ID, browser, "code"); err == nil {
		t.Error("an answer before the page was opened was taken")
	}
	if service, err := s.Open(ctx, in.ID, browser, redirect); err != nil || service != YouTube {
		t.Fatalf("open: %q, %v", service, err)
	}
	_, err = s.Return(ctx, in.ID, other, "code")
	invalid(t, "the answer in another browser", err)
	ticket, err := s.Return(ctx, in.ID, browser, "code")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Return(ctx, in.ID, browser, "another code")
	invalid(t, "a second answer", err)
	_, err = s.Open(ctx, in.ID, other, redirect)
	invalid(t, "the page opened after the answer", err)
	// Neither the ticket nor the cookie can be read out of the store.
	if dump := mr.Dump(); strings.Contains(dump, ticket) || strings.Contains(dump, browser) {
		t.Error("a secret is kept as it is")
	}

	// The one whose app the ticket came to is not the one who began it.
	_, err = s.Take(ctx, mallory, in.ID, ticket)
	invalid(t, "somebody else's ticket", err)
	_, err = s.Take(ctx, alice, in.ID, other)
	invalid(t, "a wrong ticket", err)
	g, err := s.Take(ctx, alice, in.ID, ticket)
	if err != nil || *g != (Grant{Service: YouTube, Code: "code", Redirect: redirect}) {
		t.Fatalf("the grant: %+v, %v", g, err)
	}
	_, err = s.Take(ctx, alice, in.ID, ticket)
	invalid(t, "a ticket shown twice", err)
	if strings.Contains(mr.Dump(), "code") {
		t.Error("the code stays in the store")
	}
	if got, err := s.Get(ctx, alice, in.ID); err != nil || !got.Reading || got.Done {
		t.Errorf("while it is read: %+v, %v", got, err)
	}
	_, err = s.Get(ctx, mallory, in.ID)
	invalid(t, "somebody else's sign-in", err)
	if err = s.End(ctx, in.ID, true, ErrorPartial); err != nil {
		t.Fatal(err)
	}
	if err = s.End(ctx, in.ID, false, ErrorFailed); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(ctx, alice, in.ID); err != nil || got.Reading || !got.Done || got.Error != ErrorPartial {
		t.Errorf("at the end: %+v, %v", got, err)
	}
	mr.FastForward(ReadTTL + time.Second)
	_, err = s.Get(ctx, alice, in.ID)
	invalid(t, "a sign-in long over", err)
}

func TestSignInExpires(t *testing.T) {
	ctx := context.Background()
	mr, s := testStore(t)
	in, err := s.Create(ctx, 1, Spotify)
	if err != nil {
		t.Fatal(err)
	}
	mr.FastForward(TTL + time.Second)
	_, err = s.Open(ctx, in.ID, secret(t), "https://oauth.example")
	invalid(t, "an expired sign-in", err)
	if err = s.End(ctx, in.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if len(mr.Keys()) != 0 {
		t.Errorf("a key without an end was made: %v", mr.Keys())
	}
	for _, id := range []string{"", "x", strings.Repeat("a", 44), in.ID + "\n"} {
		_, err = s.Open(ctx, id, secret(t), "https://oauth.example")
		invalid(t, "the id "+id, err)
	}
}

func TestServices(t *testing.T) {
	if len(Services("", "")) != 0 {
		t.Error("a service without an application")
	}
	both := Services("google", "spotify")
	if len(both) != 2 {
		t.Fatalf("%d services", len(both))
	}
	for name, want := range map[string][2]string{
		YouTube: {"accounts.google.com", "https://www.googleapis.com/auth/youtube.readonly"},
		Spotify: {"accounts.spotify.com", "user-library-read playlist-read-private playlist-read-collaborative"},
	} {
		s, ok := Find(both, name)
		if !ok {
			t.Fatalf("no %s", name)
		}
		u, err := url.Parse(s.AuthorizeURL("https://oauth.example/cb?x", "st&te"))
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		if u.Scheme != "https" || u.Host != want[0] || q.Get("scope") != want[1] || q.Get("state") != "st&te" || q.Get("redirect_uri") != "https://oauth.example/cb?x" || q.Get("client_id") != s.ClientID || q.Get("response_type") != "code" || q.Has("access_type") {
			t.Errorf("the page of %s: %s", name, u)
		}
	}
}
