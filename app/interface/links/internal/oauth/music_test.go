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

package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/teamgram/teamgram-server/pkg/musicsignin"
)

func musicProvider(t *testing.T) (*Provider, *musicsignin.SignIn) {
	t.Helper()
	p, _ := testProvider(t)
	p.Music = &MusicSignIn{Services: musicsignin.Services("google-id", ""), Store: musicsignin.NewStore(p.KV), Mirrors: []string{"", "oauth.mirror.example"}, Webs: []string{"web.pluma.chat", "", "web.mirror.example"}}
	in, err := p.Music.Store.Create(context.Background(), testUser, musicsignin.YouTube)
	if err != nil {
		t.Fatal(err)
	}
	return p, in
}

// reply is an answer of the provider, read.
type reply struct {
	StatusCode int
	Header     http.Header
	Body       string
	Cookies    []*http.Cookie
}

func musicGet(p *Provider, target, host string, cookies ...*http.Cookie) reply {
	r := httptest.NewRequest(http.MethodGet, "https://oauth.pluma.chat"+target, nil)
	if host != "" {
		r.Header.Set("X-Forwarded-Host", host)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	out := reply{StatusCode: w.Code, Header: w.Header(), Body: w.Body.String()}
	for _, line := range w.Header().Values("Set-Cookie") {
		if c, err := http.ParseSetCookie(line); err == nil {
			out.Cookies = append(out.Cookies, c)
		}
	}
	return out
}

var appLink = regexp.MustCompile(`id="music-back" href="([^"]*)"`)

func appLinkOf(t *testing.T, res reply) *url.URL {
	t.Helper()
	m := appLink.FindStringSubmatch(res.Body)
	if m == nil {
		t.Fatalf("no link to the app: %s", res.Body)
	}
	u, err := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestMusicSignIn(t *testing.T) {
	for host, redirect := range map[string]string{
		"":                     "https://oauth.pluma.chat/music/callback",
		"oauth.mirror.example": "https://oauth.mirror.example/music/callback",
		"evil.example":         "https://oauth.pluma.chat/music/callback",
	} {
		p, in := musicProvider(t)
		res := musicGet(p, "/music/start/"+in.ID, host)
		to, err := url.Parse(res.Header.Get("Location"))
		if err != nil || res.StatusCode != http.StatusFound || to.Host != "accounts.google.com" || to.Query().Get("redirect_uri") != redirect || to.Query().Get("state") != in.ID {
			t.Fatalf("by %q: HTTP %d to %s", host, res.StatusCode, to)
		}
		cookies := res.Cookies
		if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Path != "/" || cookies[0].Domain != "" {
			t.Fatalf("the cookie: %+v", cookies)
		}
		back := "/music/callback?" + url.Values{"state": {in.ID}, "code": {"4/abc"}}.Encode()
		// The answer opened in a browser that did not begin the sign-in.
		if res = musicGet(p, back, host); res.StatusCode != http.StatusBadRequest || appLinkOf(t, res).RawQuery != "" {
			t.Errorf("without the cookie: HTTP %d", res.StatusCode)
		}
		res = musicGet(p, back, host, cookies[0])
		if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" {
			t.Fatalf("the answer: HTTP %d %v", res.StatusCode, res.Header)
		}
		link := appLinkOf(t, res)
		if link.Scheme != "plm" || link.Host != "musicsignin" || link.Query().Get("id") != in.ID {
			t.Fatalf("the link to the app: %s", link)
		}
		g, err := p.Music.Store.Take(context.Background(), testUser, in.ID, link.Query().Get("ticket"))
		if err != nil || g.Code != "4/abc" || g.Redirect != redirect {
			t.Fatalf("the grant: %+v, %v", g, err)
		}
	}
}

// Two sign-ins in one browser do not end one another.
func TestMusicSignInTwo(t *testing.T) {
	p, first := musicProvider(t)
	second, err := p.Music.Store.Create(context.Background(), testUser, first.Service)
	if err != nil {
		t.Fatal(err)
	}
	cookie := musicGet(p, "/music/start/"+first.ID, "").Cookies[0]
	if again := musicGet(p, "/music/start/"+second.ID, "", cookie).Cookies[0]; again.Value != cookie.Value {
		t.Error("the browser got another secret")
	}
	if res := musicGet(p, "/music/callback?error=access_denied&state="+second.ID, "", cookie); len(res.Cookies) != 0 {
		t.Errorf("a refusal touched the cookie: %v", res.Cookies)
	}
	if res := musicGet(p, "/music/callback?code=c&state="+first.ID, "", cookie); res.StatusCode != http.StatusOK {
		t.Errorf("the first: HTTP %d", res.StatusCode)
	}
	forged := &http.Cookie{Name: cookie.Name, Value: "made-up"}
	if res := musicGet(p, "/music/start/"+second.ID, "", forged); res.Cookies[0].Value == forged.Value {
		t.Error("a made-up secret was kept")
	}
}

func TestMusicSignInRefused(t *testing.T) {
	p, in := musicProvider(t)
	cookie := musicGet(p, "/music/start/"+in.ID, "").Cookies[0]
	res := musicGet(p, "/music/callback?error=access_denied&state="+in.ID, "", cookie)
	if link := appLinkOf(t, res); res.StatusCode != http.StatusOK || link.Scheme != "plm" || link.RawQuery != "" {
		t.Errorf("a refusal: HTTP %d, %s", res.StatusCode, link)
	}
	for target, want := range map[string]int{
		"/music/start/": http.StatusBadRequest,
		"/music/start/" + strings.Repeat("A", 43): http.StatusBadRequest,
		"/music/start/" + in.ID + "/x":            http.StatusBadRequest,
		"/music/":                                 http.StatusNotFound,
		"/music/callback/x":                       http.StatusNotFound,
		"/_o/back.js":                             http.StatusOK,
	} {
		if res := musicGet(p, target, ""); res.StatusCode != want {
			t.Errorf("%s: HTTP %d", target, res.StatusCode)
		}
	}
	p.Music.Services = nil
	if res := musicGet(p, "/music/start/"+in.ID, ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("without an application: HTTP %d", res.StatusCode)
	}
}

// A sign-in begun in the web client goes back to it, on the name it was
// begun by, and to no address but ours.
func TestMusicSignInWeb(t *testing.T) {
	for web, home := range map[string]string{
		"1":                      "https://web.pluma.chat/",
		"web.pluma.chat":         "https://web.pluma.chat/",
		"web.mirror.example":     "https://web.mirror.example/",
		"evil.example":           "https://web.pluma.chat/",
		"web.pluma.chat@evil.ex": "https://web.pluma.chat/",
	} {
		p, in := musicProvider(t)
		cookies := musicGet(p, "/music/start/"+in.ID+"?web="+url.QueryEscape(web), "").Cookies
		if len(cookies) != 2 {
			t.Fatalf("by %q: the cookies: %v", web, cookies)
		}
		back := func(query string) (string, url.Values) {
			t.Helper()
			link := appLinkOf(t, musicGet(p, "/music/callback?"+query, "", cookies...))
			name, values, _ := strings.Cut(link.Fragment, "?")
			q, err := url.ParseQuery(values)
			if err != nil || name != "musicsignin" || link.RawQuery != "" {
				t.Fatalf("by %q: the link back: %s", web, link)
			}
			link.Fragment, link.RawFragment = "", ""
			return link.String(), q
		}
		if to, q := back("error=access_denied&state=" + in.ID); to != home || q.Get("id") != in.ID || q.Has("ticket") {
			t.Errorf("by %q: a refusal goes to %s with %v", web, to, q)
		}
		to, q := back("code=c&state=" + in.ID)
		if to != home || q.Get("id") != in.ID {
			t.Errorf("by %q: back to %s with %v", web, to, q)
		}
		if _, err := p.Music.Store.Take(context.Background(), testUser, in.ID, q.Get("ticket")); err != nil {
			t.Errorf("by %q: the ticket: %v", web, err)
		}
		// One begun in an app by the same browser goes back to the app.
		app, err := p.Music.Store.Create(context.Background(), testUser, musicsignin.YouTube)
		if err != nil {
			t.Fatal(err)
		}
		if more := musicGet(p, "/music/start/"+app.ID, "", cookies...).Cookies; len(more) != 1 {
			t.Errorf("the app's: %v", more)
		}
		if link := appLinkOf(t, musicGet(p, "/music/callback?code=c&state="+app.ID, "", cookies...)); link.Scheme != "plm" {
			t.Errorf("the app's goes to %s", link)
		}
	}
	p, _ := musicProvider(t)
	if res := musicGet(p, "/music/start/"+strings.Repeat("A", 43)+"?web=1", ""); appLinkOf(t, res).Host != "web.pluma.chat" || len(res.Cookies) != 0 {
		t.Error("an unknown sign-in of the web client does not go back to it")
	}
}
