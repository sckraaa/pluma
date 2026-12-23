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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The library of a person who signed in to another music service (task 166):
// the liked tracks and the playlists, by the service's own API and with the
// person's leave. The token is asked for here, lives as long as the reading
// and is given back after it: it is never kept, and never in a log.

const (
	// maxLibraryLists and maxLiked are what the library here takes.
	maxLibraryLists = 500
	maxPlaylists    = maxLibraryLists - 1 // the liked tracks are a list too
	maxLiked        = 50000
	// libraryPage is how many the services give at a time at most.
	libraryPage = 50
	maxAPIPage  = 8 << 20
	// apiPause is the longest wait a service asks for that is waited out.
	apiPause = 30 * time.Second
	apiTries = 3
	// librariesAtOnce are read at a time, the others wait with their tokens
	// for librariesWait at most; what was read in libraryTime is given.
	librariesAtOnce = 2
	librariesWait   = 20 * time.Minute
	libraryTime     = 15 * time.Minute
)

var (
	// errClosed is a service that does not let this account in, or let it
	// give nothing.
	errClosed = errors.New("the service refuses the account")
	// errQuota is a service that gives us no more for now.
	errQuota = errors.New("the service gives no more for now")
	// errPace is a service asked too fast, which gives more a little later.
	errPace = errors.New("the service is asked too fast")
)

// application is ours in another service.
type application struct{ id, secret string }

// libraries read them; the addresses are fields for the tests.
type libraries struct {
	http            *http.Client
	google, spotify application
	turns           chan struct{}
	time            time.Duration

	googleAccounts, googleAPI   string
	spotifyAccounts, spotifyAPI string
}

func newLibraries(google, spotify application) *libraries {
	return &libraries{
		http:   &http.Client{Timeout: 30 * time.Second},
		google: google, spotify: spotify,
		turns: make(chan struct{}, librariesAtOnce), time: libraryTime,
		googleAccounts: "https://oauth2.googleapis.com", googleAPI: "https://www.googleapis.com/youtube/v3",
		spotifyAccounts: "https://accounts.spotify.com", spotifyAPI: "https://api.spotify.com/v1",
	}
}

// Library is what was read. Error is why some of it is missing: "partial",
// lists the service would not give, or "limited".
type Library struct {
	Lists []*List `json:"lists"`
	Error string  `json:"error,omitempty"`
}

// library serves POST /library: the service, the code it gave and the
// address it gave it to.
func (s *service) library(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Service  string `json:"service"`
		Code     string `json:"code"`
		Redirect string `json:"redirect"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in); err != nil || in.Code == "" || in.Redirect == "" {
		answer(w, http.StatusBadRequest, map[string]any{"error": "bad_request"})
		return
	}
	var (
		out *Library
		err error
	)
	start := time.Now()
	switch {
	case in.Service == "youtube" && s.libraries.google.secret != "":
		out, err = s.libraries.ofYouTube(r.Context(), in.Code, in.Redirect)
	case in.Service == "spotify" && s.libraries.spotify.secret != "":
		out, err = s.libraries.ofSpotify(r.Context(), in.Code, in.Redirect)
	default:
		err = errors.New("no application of this service is set up")
	}
	if err != nil {
		s.fail(w, r, "a library", err)
		return
	}
	tracks := 0
	for _, l := range out.Lists {
		tracks += len(l.Tracks)
	}
	log.Printf("musicclips: a library: %d lists, %d tracks in %.1f s, missing: %q", len(out.Lists), tracks, time.Since(start).Seconds(), out.Error)
	answer(w, http.StatusOK, out)
}

// turn waits for the turn of a library; done lets the next one in. The code
// was exchanged before: it lives for minutes, the token for an hour.
func (l *libraries) turn(ctx context.Context) error {
	timer := time.NewTimer(librariesWait)
	defer timer.Stop()
	select {
	case l.turns <- struct{}{}:
		return nil
	case <-timer.C:
		return errors.New("other libraries are read for too long")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *libraries) done() { <-l.turns }

// take puts a list that was read into the library. A list the service would
// not give is left out; the end of what it gives at all ends the reading,
// with what there is (stop).
func (l *Library) take(list *List, err error) (stop bool, fatal error) {
	if list != nil && len(list.Tracks) > 0 {
		l.Lists = append(l.Lists, list)
	}
	switch {
	case err == nil:
		return false, nil
	case errors.Is(err, errQuota):
		l.Error = "limited"
		return true, nil
	case errors.Is(err, context.DeadlineExceeded): // libraryTime is over
		l.Error = "partial"
		return true, nil
	case errors.Is(err, context.Canceled):
		return true, err
	default:
		l.Error = "partial"
		return false, nil
	}
}

// token exchanges the code for a token of the person.
func (l *libraries) token(ctx context.Context, address string, app application, code, redirect string) (string, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "client_id": {app.id}, "client_secret": {app.secret}}
	req, err := http.NewRequest(http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("the exchange of the code: a bad address")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	b, status, err := remote(ctx, l.http, req, 1<<20)
	if err != nil {
		return "", fmt.Errorf("the exchange of the code: %w", bare(err))
	}
	var out struct {
		Token string `json:"access_token"`
		Error string `json:"error"`
	}
	err = json.Unmarshal(b, &out)
	switch {
	case status == http.StatusOK && err == nil && out.Token != "":
		return out.Token, nil
	case out.Error == "invalid_client", out.Error == "unauthorized_client", out.Error == "redirect_uri_mismatch":
		return "", fmt.Errorf("the exchange of the code: our application is not set up right: %s", out.Error)
	}
	return "", fmt.Errorf("the exchange of the code answered HTTP %d", status)
}

// bare is err without the address of the request, which names a list.
func bare(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// api reads address with the token into v. It waits out a short refusal and
// a failure of the service.
func (l *libraries) api(ctx context.Context, address, token string, v any) error {
	for try := 1; ; try++ {
		b, status, after, err := l.apiOnce(ctx, address, token)
		pause := time.Duration(try) * time.Second
		switch {
		case err != nil && ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			// Its own timeout is not the end of the reading.
			err = errors.New("the API: " + bare(err).Error())
		case status == http.StatusOK:
			if err := json.Unmarshal(b, v); err != nil {
				return fmt.Errorf("the API: an answer: %w", err)
			}
			return nil
		case status == http.StatusTooManyRequests:
			if err, pause = errQuota, max(pause, after); pause > apiPause {
				return err
			}
		case status >= 500:
			err = fmt.Errorf("the API answered HTTP %d", status)
		default:
			if err = apiError(status, b); !errors.Is(err, errPace) {
				return err
			}
			err = errQuota // unless it goes better after the pause
		}
		if try == apiTries {
			return err
		}
		select {
		case <-time.After(pause):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (l *libraries) apiOnce(ctx context.Context, address, token string) ([]byte, int, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, 0, 0, errors.New("a bad address")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", userAgent)
	resp, err := l.http.Do(req)
	if err != nil {
		return nil, 0, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIPage+1))
	if err != nil {
		return nil, 0, 0, err
	}
	if len(b) > maxAPIPage {
		return nil, 0, 0, fmt.Errorf("an answer over %d bytes", maxAPIPage)
	}
	seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
	return b, resp.StatusCode, time.Duration(seconds) * time.Second, nil
}

// apiError tells the refusals apart: Google names the reason, Spotify
// answers 403 for an account that is not on our list.
func apiError(status int, body []byte) error {
	var why struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &why)
	reason := ""
	if len(why.Error.Errors) > 0 {
		reason = why.Error.Errors[0].Reason
	}
	switch {
	case reason == "quotaExceeded" || reason == "dailyLimitExceeded":
		return errQuota
	case reason == "rateLimitExceeded" || reason == "userRateLimitExceeded":
		return errPace
	// The last two are an account without a channel, which can have likes.
	case status == http.StatusNotFound || reason == "youtubeSignupRequired" || reason == "authenticatedUserNotChannel":
		return errGone
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("HTTP %d: %w", status, errClosed)
	}
	return fmt.Errorf("the API answered HTTP %d", status)
}

// ofYouTube reads the likes of YouTube Music and the playlists of the
// person's own; those saved of others the API does not give.
func (l *libraries) ofYouTube(ctx context.Context, code, redirect string) (*Library, error) {
	token, err := l.token(ctx, l.googleAccounts+"/token", l.google, code, redirect)
	if err != nil {
		return nil, err
	}
	defer l.giveBack(ctx, token)
	if err := l.turn(ctx); err != nil {
		return nil, err
	}
	defer l.done()
	ctx, cancel := context.WithTimeout(ctx, l.time)
	defer cancel()
	out := &Library{}
	// LM is the list of the likes in YouTube Music, which Google does not
	// describe: a list it does not support is empty or refused. LL, all likes
	// of YouTube, is there then: of those only what is music.
	liked, err := l.youtubeList(ctx, token, "LM", false)
	if len(liked.Tracks) == 0 && ctx.Err() == nil && !errors.Is(err, errQuota) {
		liked, err = l.youtubeList(ctx, token, "LL", true)
	}
	if errors.Is(err, errClosed) && len(liked.Tracks) == 0 {
		return nil, err
	}
	if errors.Is(err, errGone) {
		err = nil // no likes at all
	}
	if stop, err := out.take(liked, err); stop {
		return l.orQuota(out, err)
	}
	playlists, more, err := l.youtubePlaylists(ctx, token)
	if err != nil && !errors.Is(err, errGone) { // gone: an account without a channel, which has none
		if stop, err := out.take(nil, err); stop {
			return l.orQuota(out, err)
		}
	}
	if more {
		out.Error = "partial"
	}
	for _, p := range playlists {
		list, err := l.youtubeList(ctx, token, p.id, false)
		if list != nil {
			list.Title = p.title
		}
		if stop, err := out.take(list, err); stop {
			return l.orQuota(out, err)
		}
	}
	return out, nil
}

// orQuota is a library cut short, or the reason alone when there is nothing
// of it.
func (l *libraries) orQuota(out *Library, err error) (*Library, error) {
	if err == nil && len(out.Lists) == 0 {
		if err = errQuota; out.Error != "limited" {
			err = errors.New("nothing was read in time")
		}
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// giveBack ends the token, whatever ended the reading.
func (l *libraries) giveBack(ctx context.Context, token string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	req, err := http.NewRequest(http.MethodPost, l.googleAccounts+"/revoke", strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, status, err := remote(ctx, l.http, req, 1<<20); err != nil || status != http.StatusOK {
		// It ends by itself within the hour.
		log.Printf("musicclips: a token was not given back: HTTP %d, %v", status, bare(err))
	}
}

type youtubePlaylist struct{ id, title string }

// youtubePlaylists are at most maxPlaylists; more tells of others.
func (l *libraries) youtubePlaylists(ctx context.Context, token string) (out []youtubePlaylist, more bool, err error) {
	seen := map[string]bool{}
	for next := ""; ; {
		var page struct {
			Next  string `json:"nextPageToken"`
			Items []struct {
				ID      string `json:"id"`
				Snippet struct {
					Title string `json:"title"`
				} `json:"snippet"`
			} `json:"items"`
		}
		q := url.Values{"part": {"snippet"}, "mine": {"true"}, "maxResults": {strconv.Itoa(libraryPage)}}
		if next != "" {
			q.Set("pageToken", next)
		}
		if err := l.api(ctx, l.googleAPI+"/playlists?"+q.Encode(), token, &page); err != nil {
			return out[:min(len(out), maxPlaylists)], false, err
		}
		before := len(out)
		for _, p := range page.Items {
			if p.ID != "" && !seen[p.ID] {
				seen[p.ID] = true
				out = append(out, youtubePlaylist{id: p.ID, title: p.Snippet.Title})
			}
		}
		if next = page.Next; next == "" || len(out) == before || len(out) > maxPlaylists {
			return out[:min(len(out), maxPlaylists)], len(out) > maxPlaylists, nil
		}
	}
}

// youtubeList reads a list, of its videos those of music alone if musicOnly.
func (l *libraries) youtubeList(ctx context.Context, token, id string, musicOnly bool) (*List, error) {
	out := &List{Source: "youtube:" + id, Favorites: id == "LM" || id == "LL"}
	seen := map[string]bool{}
	skipped := 0
	for next := ""; ; {
		var page struct {
			Next string `json:"nextPageToken"`
			Info struct {
				Total int `json:"totalResults"`
			} `json:"pageInfo"`
			Items []struct {
				ID      string `json:"id"`
				Snippet struct {
					Title       string `json:"title"`
					Description string `json:"description"`
					Channel     string `json:"videoOwnerChannelTitle"`
				} `json:"snippet"`
				Content struct {
					Video string `json:"videoId"`
				} `json:"contentDetails"`
			} `json:"items"`
		}
		q := url.Values{"part": {"snippet,contentDetails"}, "playlistId": {id}, "maxResults": {strconv.Itoa(libraryPage)}}
		if next != "" {
			q.Set("pageToken", next)
		}
		if err := l.api(ctx, l.googleAPI+"/playlistItems?"+q.Encode(), token, &page); err != nil {
			out.Total = max(out.Total, len(out.Tracks))
			return out, err
		}
		var videos []string
		rows := page.Items[:0]
		for _, i := range page.Items {
			if seen[i.ID] {
				continue
			}
			seen[i.ID] = true
			rows = append(rows, i)
			if i.Snippet.Channel != "" {
				videos = append(videos, i.Content.Video)
			}
		}
		about, err := l.youtubeVideos(ctx, token, videos)
		if err != nil {
			out.Total = max(out.Total, len(out.Tracks))
			return out, err
		}
		for _, i := range rows {
			v, there := about[i.Content.Video]
			if i.Snippet.Channel == "" || musicOnly && (!there || v.category != musicCategory) {
				skipped++ // deleted or private, or no music
				continue
			}
			title, artist := youtubeNames(i.Snippet.Title, i.Snippet.Channel, i.Snippet.Description)
			n := len(out.Tracks)
			if out.add(title, artist, v.seconds); len(out.Tracks) > n {
				out.Tracks[n].Video = i.Content.Video
			}
		}
		out.Total = max(len(out.Tracks), page.Info.Total-skipped)
		// A list YouTube makes up can go round for ever.
		if next = page.Next; next == "" || len(rows) == 0 || len(out.Tracks) >= out.most() {
			return out, nil
		}
	}
}

// musicCategory is that of music among the categories of videos.
const musicCategory = "10"

type youtubeVideo struct {
	seconds  int
	category string
}

// youtubeVideos is what the list does not tell of its videos.
func (l *libraries) youtubeVideos(ctx context.Context, token string, ids []string) (map[string]youtubeVideo, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var page struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Category string `json:"categoryId"`
			} `json:"snippet"`
			Content struct {
				Duration string `json:"duration"`
			} `json:"contentDetails"`
		} `json:"items"`
	}
	q := url.Values{"part": {"snippet,contentDetails"}, "id": {strings.Join(ids, ",")}, "maxResults": {strconv.Itoa(libraryPage)}}
	if err := l.api(ctx, l.googleAPI+"/videos?"+q.Encode(), token, &page); err != nil {
		return nil, err
	}
	out := make(map[string]youtubeVideo, len(page.Items))
	for _, v := range page.Items {
		out[v.ID] = youtubeVideo{seconds: isoSeconds(v.Content.Duration), category: v.Snippet.Category}
	}
	return out, nil
}

// isoSeconds reads PT1H2M3S, 0 for what is no such duration.
func isoSeconds(s string) int {
	s, ok := strings.CutPrefix(s, "PT")
	if !ok {
		return 0
	}
	total := 0
	for _, unit := range []struct {
		name    string
		seconds int
	}{{"H", 3600}, {"M", 60}, {"S", 1}} {
		if n, rest, ok := strings.Cut(s, unit.name); ok {
			v, err := strconv.Atoi(n)
			if err != nil || v < 0 {
				return 0
			}
			total, s = total+v*unit.seconds, rest
		}
	}
	return total
}

// youtubeNames are the title and the artists of a video. A recording a label
// sent has both in its description, "Provided to YouTube by … / Title ·
// Artist · Artist / Album"; its channel is "Artist - Topic". Of any other
// video it is the title and the channel, which the search takes apart.
func youtubeNames(title, channel, description string) (string, string) {
	artist, topic := strings.CutSuffix(channel, " - Topic")
	if strings.HasPrefix(description, "Provided to YouTube by ") {
		lines := strings.FieldsFunc(description, func(r rune) bool { return r == '\n' || r == '\r' })
		if len(lines) > 1 {
			names := strings.Split(lines[1], " · ")
			if len(names) > 1 && strings.TrimSpace(names[0]) == strings.TrimSpace(title) {
				return title, strings.Join(names[1:], ", ")
			}
		}
	}
	if topic {
		return title, artist
	}
	return title, channel
}

// spotifyPage is a page of a list of Spotify.
type spotifyPage[T any] struct {
	Next  string `json:"next"`
	Total int    `json:"total"`
	Items []T    `json:"items"`
}

type spotifyTrack struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Duration int    `json:"duration_ms"`
	Artists  []struct {
		Name string `json:"name"`
	} `json:"artists"`
}

// spotifyRow is a row of a list; "track" is what "item" was called before
// 2026, and still is in the liked ones.
type spotifyRow struct {
	Item  *spotifyTrack `json:"item"`
	Track *spotifyTrack `json:"track"`
}

// ofSpotify reads the liked tracks and the playlists of the person's
// library, their own and those they follow. Those Spotify makes itself it
// does not give.
func (l *libraries) ofSpotify(ctx context.Context, code, redirect string) (*Library, error) {
	token, err := l.token(ctx, l.spotifyAccounts+"/api/token", l.spotify, code, redirect)
	if err != nil {
		return nil, err
	}
	if err := l.turn(ctx); err != nil {
		return nil, err
	}
	defer l.done()
	ctx, cancel := context.WithTimeout(ctx, l.time)
	defer cancel()
	out := &Library{}
	liked, err := l.spotifyList(ctx, token, &List{Source: "spotify:liked", Favorites: true}, "/me/tracks")
	if errors.Is(err, errClosed) {
		return nil, err
	}
	if stop, err := out.take(liked, err); stop {
		return l.orQuota(out, err)
	}
	type playlist struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	var playlists []playlist
	seen := map[string]bool{}
	for offset := 0; len(playlists) <= maxPlaylists; offset += libraryPage {
		var page spotifyPage[*playlist]
		if err := l.api(ctx, fmt.Sprintf("%s/me/playlists?limit=%d&offset=%d", l.spotifyAPI, libraryPage, offset), token, &page); err != nil {
			if stop, err := out.take(nil, err); stop {
				return l.orQuota(out, err)
			}
			break
		}
		for _, p := range page.Items {
			if p != nil && p.ID != "" && !seen[p.ID] {
				seen[p.ID] = true
				playlists = append(playlists, *p)
			}
		}
		if page.Next == "" || len(page.Items) == 0 {
			break
		}
	}
	if len(playlists) > maxPlaylists {
		playlists, out.Error = playlists[:maxPlaylists], "partial"
	}
	for _, p := range playlists {
		list, err := l.spotifyList(ctx, token, &List{Title: p.Name, Source: "spotify:playlist:" + p.ID}, "/playlists/"+url.PathEscape(p.ID)+"/items")
		if stop, err := out.take(list, err); stop {
			return l.orQuota(out, err)
		}
	}
	return out, nil
}

// spotifyList reads the tracks at path into out, which it returns.
func (l *libraries) spotifyList(ctx context.Context, token string, out *List, path string) (*List, error) {
	skipped := 0
	for offset := 0; ; offset += libraryPage {
		var page spotifyPage[spotifyRow]
		if err := l.api(ctx, fmt.Sprintf("%s%s?limit=%d&offset=%d", l.spotifyAPI, path, libraryPage, offset), token, &page); err != nil {
			out.Total = max(out.Total, len(out.Tracks))
			return out, err
		}
		for _, row := range page.Items {
			t := row.Item
			if t == nil {
				t = row.Track
			}
			if t == nil || t.Name == "" || t.Type != "" && t.Type != "track" {
				skipped++ // gone, or a talk
				continue
			}
			names := make([]string, 0, len(t.Artists))
			for _, a := range t.Artists {
				names = append(names, a.Name)
			}
			out.add(t.Name, strings.Join(names, ", "), t.Duration/1000)
		}
		out.Total = max(len(out.Tracks), page.Total-skipped)
		if page.Next == "" || len(page.Items) == 0 || len(out.Tracks) >= out.most() {
			return out, nil
		}
	}
}
