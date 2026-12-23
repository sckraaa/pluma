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
	"bytes"
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/pkg/musicsignin"

	"github.com/zeromicro/go-zero/core/logx"
)

// The browser's part of the sign-in to another music service (task 166,
// pkg/musicsignin): the app opens /music/start/<id> in the browser of the
// system, the service answers to /music/callback, and the page goes back to
// the app with a ticket. The library is read by the music service, when the
// app shows it the ticket.

const (
	musicStart    = "/music/start/"
	musicCallback = "/music/callback"
	// musicCookie binds the sign-in to the browser that began it: an answer
	// of the service opened in another one is not taken. __Host-: of this
	// host alone, over TLS alone.
	musicCookie = "__Host-pluma_music"
	// musicBack opens the app at the end; the clients read it.
	musicBack = "plm://musicsignin"
	// maxMusicCode bounds the code of a service: Google's are under 256
	// bytes, Spotify's a few hundred.
	maxMusicCode = 2048
)

// MusicSignIn is the sign-in to other music services.
type MusicSignIn struct {
	Services []musicsignin.Service
	Store    *musicsignin.Store
	// Mirrors are other names of this host, by which the browser may have
	// come; each has its own address registered with the services.
	Mirrors []string
}

type musicPage struct {
	Lang, Title, Site     string
	Wordmark              template.HTML
	Heading, Text, Button string
	// AppLink opens the app: of a scheme of our own, made here.
	AppLink template.URL
}

// music serves /music/ of the provider's host.
func (p *Provider) music(w http.ResponseWriter, r *http.Request) {
	if p.Music == nil || len(p.Music.Services) == 0 {
		http.NotFound(w, r)
		return
	}
	id, start := strings.CutPrefix(r.URL.Path, musicStart)
	if !start && r.URL.Path != musicCallback {
		http.NotFound(w, r)
		return
	}
	if !getOnly(w, r) {
		return
	}
	if !p.limits.allow(limitAuthorize, visitorIP(r), p.now()) {
		w.Header().Set("Retry-After", "60")
		p.musicPage(w, r, http.StatusTooManyRequests, "oauth_error_busy", "")
		return
	}
	if start {
		p.musicStart(w, r, id)
	} else {
		p.musicReturn(w, r)
	}
}

// musicRedirect is the address the service answers to, on the name of this
// host the browser came by, so that its cookie is there. Caddy sets
// X-Forwarded-Host to it; a name that is not ours is not taken.
func (p *Provider) musicRedirect(r *http.Request) string {
	host := strings.ToLower(r.Header.Get("X-Forwarded-Host"))
	for _, m := range p.Music.Mirrors {
		if m != "" && host == m {
			return "https://" + m + musicCallback
		}
	}
	return p.Issuer + musicCallback
}

func (p *Provider) musicStart(w http.ResponseWriter, r *http.Request, id string) {
	// A browser with a sign-in under way keeps its secret: the first of two
	// is not over when the second begins.
	browser := musicBrowser(r)
	if !musicsignin.Valid(browser) {
		var err error
		if browser, err = musicsignin.Secret(); err != nil {
			p.musicFailed(w, r, err)
			return
		}
	}
	redirect := p.musicRedirect(r)
	name, err := p.Music.Store.Open(r.Context(), id, browser, redirect)
	if err != nil {
		p.musicFailed(w, r, err)
		return
	}
	service, ok := musicsignin.Find(p.Music.Services, name)
	if !ok {
		p.musicFailed(w, r, musicsignin.ErrInvalid)
		return
	}
	http.SetCookie(w, musicCookieOf(browser))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, service.AuthorizeURL(redirect, id), http.StatusFound) //nolint:gosec // G710: to the constant page of the service, the values escaped
}

// musicCookieOf is Lax: the service sends the browser here by a navigation
// from its own site. It ends by itself: another sign-in may need it.
func musicCookieOf(value string) *http.Cookie {
	return &http.Cookie{Name: musicCookie, Value: value, Path: "/", MaxAge: int(musicsignin.TTL / time.Second), Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func musicBrowser(r *http.Request) string {
	c, err := r.Cookie(musicCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (p *Provider) musicReturn(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, code := q.Get("state"), q.Get("code")
	if code == "" || len(code) > maxMusicCode {
		// The person refused, or the service did.
		p.musicPage(w, r, http.StatusOK, "music_refused", musicBack)
		return
	}
	ticket, err := p.Music.Store.Return(r.Context(), id, musicBrowser(r), code)
	if err != nil {
		p.musicFailed(w, r, err)
		return
	}
	p.musicPage(w, r, http.StatusOK, "music_done", musicBack+"?"+url.Values{"id": {id}, "ticket": {ticket}}.Encode())
}

// musicFailed shows why the sign-in does not go on. The errors of the store
// hold neither ids nor codes.
func (p *Provider) musicFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, musicsignin.ErrInvalid) {
		p.musicPage(w, r, http.StatusBadRequest, "music_expired", musicBack)
		return
	}
	logx.WithContext(r.Context()).Errorf("oauth: the sign-in to a music service: %v", err)
	p.musicPage(w, r, http.StatusServiceUnavailable, "oauth_error_server", musicBack)
}

// musicPage shows the text of key and, with link, goes back to the app.
func (p *Provider) musicPage(w http.ResponseWriter, r *http.Request, status int, key, link string) {
	lang := p.Texts.Lang(r)
	p.renderMusic(r.Context(), w, status, &musicPage{
		Lang: lang, Site: p.Site, Wordmark: p.Wordmark,
		Title: p.Texts.Text(lang, "music_title"), Heading: p.Texts.Text(lang, "music_heading"), Text: p.Texts.Text(lang, key), Button: p.Texts.Text(lang, "music_back"),
		AppLink: template.URL(link), //nolint:gosec // our own scheme with escaped values
	})
}

func (p *Provider) renderMusic(ctx context.Context, w http.ResponseWriter, status int, pg *musicPage) {
	var b bytes.Buffer
	if err := p.musicTmpl.Execute(&b, pg); err != nil {
		logx.WithContext(ctx).Errorf("oauth: render the page of a music service: %v", err)
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", pageCSP)
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Vary", "Accept-Language")
	w.WriteHeader(status)
	_, _ = w.Write(b.Bytes())
}
