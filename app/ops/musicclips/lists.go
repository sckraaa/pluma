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
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What a person's list in another service holds (task 157), read from the
// page the service shows anybody with the link: Spotify, Apple Music and
// YouTube Music. The address is made here of the id alone, so a link leads
// to no other host.

const (
	// maxListTracks bounds the tracks of a list, as those of a playlist.
	maxListTracks = 10000
	maxListPage   = 16 << 20
	// browserAgent: the pages of lists are made for browsers, others get an
	// empty one.
	browserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
	listAgent    = "Pluma-Music/1.0"
)

// errNoList is a link that leads to no list.
var errNoList = fmt.Errorf("the link leads to no list: %w", errGone)

// List is a list of another service. Total is how many tracks it has there,
// more than Tracks when its page does not show them all.
type List struct {
	Title string `json:"title"`
	// Source tells the list among those of all services, whatever link leads
	// to it.
	Source string `json:"source"`
	// Favorites is the list of the liked tracks of a library.
	Favorites bool        `json:"favorites,omitempty"`
	Total     int         `json:"total"`
	Tracks    []ListTrack `json:"tracks"`
}

// ListTrack is a track of a list.
type ListTrack struct {
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Seconds int    `json:"seconds,omitempty"`
	// Video is the id of the track's video, of a list of YouTube alone.
	Video string `json:"video,omitempty"`
}

// lists are the pages of the lists; the addresses are fields for the tests.
type lists struct {
	http    *http.Client
	spotify string
	apple   string
	youtube *youtube
	// asking runs a request to YouTube in its turn (service.asking): the
	// other two have nothing to do with how YouTube takes this address.
	asking func(func() error) error
}

func newLists(y *youtube, asking func(func() error) error) *lists {
	return &lists{asking: asking, http: &http.Client{Timeout: 20 * time.Second}, spotify: "https://open.spotify.com", apple: "https://music.apple.com", youtube: y}
}

var (
	spotifyPath  = regexp.MustCompile(`^(?:/intl-[a-z-]+)?(?:/embed)?/(?:user/[^/]+/)?(playlist|album)/([0-9A-Za-z]{22})$`)
	spotifyURI   = regexp.MustCompile(`^spotify:(playlist|album):([0-9A-Za-z]{22})$`)
	applePath    = regexp.MustCompile(`^/([a-z]{2})/(playlist|album)/(?:[^/]+/)?(pl\.[0-9A-Za-z.-]{1,64}|[0-9]{1,20})$`)
	youtubeList  = regexp.MustCompile(`^[0-9A-Za-z_-]{10,64}$`)
	songCount    = regexp.MustCompile(`\b([0-9]+(?:[., \x{a0}][0-9]{3})*) (?:songs|tracks)\b`)
	spotifyCount = regexp.MustCompile(`name="music:song_count" content="([0-9]+)"`)
	nextData     = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)
	serverData   = regexp.MustCompile(`(?s)<script[^>]*id="serialized-server-data"[^>]*>(.*?)</script>`)
)

// read reads the list link leads to.
func (l *lists) read(ctx context.Context, link string) (*List, error) {
	link = strings.TrimSpace(link)
	if m := spotifyURI.FindStringSubmatch(link); m != nil {
		return l.ofSpotify(ctx, m[1], m[2])
	}
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errNoList
	}
	path := strings.TrimRight(u.Path, "/")
	switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
	case "open.spotify.com":
		if m := spotifyPath.FindStringSubmatch(path); m != nil {
			return l.ofSpotify(ctx, m[1], m[2])
		}
	case "music.apple.com":
		if m := applePath.FindStringSubmatch(path); m != nil {
			return l.ofApple(ctx, m[1], m[2], m[3])
		}
	case "music.youtube.com", "youtube.com", "m.youtube.com", "youtu.be":
		if id := u.Query().Get("list"); youtubeList.MatchString(id) {
			var out *List
			err := l.asking(func() (err error) {
				out, err = l.ofYouTube(ctx, id)
				return err
			})
			return out, err
		}
	}
	return nil, errNoList
}

// page returns the page at address.
func (l *lists) page(ctx context.Context, address, agent string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, address, nil) //nolint:gosec // G704: the hosts are constants, the ids checked
	if err != nil {
		return nil, errNoList
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Accept-Language", "en")
	b, status, err := remote(ctx, l.http, req, maxListPage)
	switch {
	case err != nil:
		return nil, fmt.Errorf("the page of the list: %w", err)
	case status == http.StatusNotFound || status == http.StatusGone || status == http.StatusBadRequest:
		return nil, errGone
	case status != http.StatusOK:
		return nil, fmt.Errorf("the page of the list answered HTTP %d", status)
	}
	return b, nil
}

// ofSpotify reads the player Spotify gives to other sites, which has the
// first hundred tracks of a list, and the page of the list for how many it
// has.
func (l *lists) ofSpotify(ctx context.Context, kind, id string) (*List, error) {
	b, err := l.page(ctx, l.spotify+"/embed/"+kind+"/"+id, browserAgent)
	if err != nil {
		return nil, err
	}
	m := nextData.FindSubmatch(b)
	if m == nil {
		return nil, errors.New("the player of Spotify has no data")
	}
	var data struct {
		Props struct {
			Page struct {
				Status int `json:"status"`
				State  struct {
					Data struct {
						Entity *struct {
							Name   string `json:"name"`
							Tracks []struct {
								Title    string `json:"title"`
								Subtitle string `json:"subtitle"`
								Duration int    `json:"duration"`
								Type     string `json:"entityType"`
							} `json:"trackList"`
						} `json:"entity"`
					} `json:"data"`
				} `json:"state"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(m[1], &data); err != nil {
		return nil, fmt.Errorf("the player of Spotify: %w", err)
	}
	entity := data.Props.Page.State.Data.Entity
	if entity == nil {
		return nil, errGone // a private one, or none
	}
	out := &List{Title: entity.Name, Source: "spotify:" + kind + ":" + id}
	for _, t := range entity.Tracks {
		if t.Type == "" || t.Type == "track" {
			out.add(t.Title, t.Subtitle, t.Duration/1000)
		}
	}
	out.Total = len(out.Tracks)
	if len(entity.Tracks) >= 100 {
		// Only then may there be more. The page names the number to those
		// who are no browser; without it the list is told of as it was read.
		if b, err := l.page(ctx, l.spotify+"/"+kind+"/"+id, listAgent); err == nil {
			if m := spotifyCount.FindSubmatch(b); m != nil {
				out.Total = max(out.Total, countIn(string(m[1])+" songs"))
			}
		}
	}
	return out, nil
}

// countIn reads "500 songs" or "1,234 tracks" of a page, 0 without it.
func countIn(page string) int {
	m := songCount.FindStringSubmatch(page)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, m[1]))
	if err != nil {
		return 0
	}
	return n
}

// ofApple reads the page of a playlist or an album of Apple Music, which has
// its first hundred tracks or more.
func (l *lists) ofApple(ctx context.Context, country, kind, id string) (*List, error) {
	b, err := l.page(ctx, l.apple+"/"+country+"/"+kind+"/"+id, browserAgent)
	if err != nil {
		return nil, err
	}
	m := serverData.FindSubmatch(b)
	if m == nil {
		return nil, errGone // the page of an address that is no list's
	}
	var page struct {
		Data []struct {
			Data struct {
				Sections []struct {
					Kind  string `json:"itemKind"`
					Items []struct {
						Title    string `json:"title"`
						Artist   string `json:"artistName"`
						Duration int    `json:"duration"`
						Count    int    `json:"trackCount"`
						Text     string `json:"description"`
					} `json:"items"`
				} `json:"sections"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(m[1], &page); err != nil || len(page.Data) == 0 {
		return nil, fmt.Errorf("the page of Apple Music: %w", errors.Join(err, errors.New("no list")))
	}
	out := &List{Source: "apple:" + kind + ":" + id}
	for _, s := range page.Data[0].Data.Sections {
		switch s.Kind {
		case "containerDetailHeaderLockup":
			if len(s.Items) > 0 {
				out.Title, out.Total = s.Items[0].Title, s.Items[0].Count
			}
		case "trackLockup":
			for _, t := range s.Items {
				out.add(t.Title, t.Artist, t.Duration/1000)
			}
		case "containerDetailTracklistFooterLockup":
			if len(s.Items) > 0 && out.Total == 0 {
				out.Total = countIn(s.Items[0].Text)
			}
		}
	}
	if len(out.Tracks) == 0 {
		return nil, errGone
	}
	out.Total = max(out.Total, len(out.Tracks))
	return out, nil
}

// ofYouTube reads a list of YouTube Music, public or by link, all of it.
func (l *lists) ofYouTube(ctx context.Context, id string) (*List, error) {
	y := l.youtube
	b, err := post(ctx, y.http, y.music, "browse", "WEB_REMIX", webVersion("1."), map[string]any{"browseId": "VL" + id})
	if err != nil {
		return nil, err
	}
	heads, err := collect(b, "musicResponsiveHeaderRenderer")
	if err != nil {
		return nil, fmt.Errorf("the list: %w", err)
	}
	out := &List{Source: "youtube:" + id}
	var head struct {
		Title  text `json:"title"`
		Second text `json:"secondSubtitle"`
	}
	if len(heads) > 0 && json.Unmarshal(heads[0], &head) == nil {
		out.Title, out.Total = head.Title.String(), countIn(head.Second.String())
	}
	shelves, err := collect(b, "musicPlaylistShelfRenderer")
	if err != nil || len(shelves) == 0 {
		return nil, errGone // a private list, or none
	}
	next, err := out.take(shelves[0])
	for err == nil && next != "" && len(out.Tracks) < maxListTracks {
		before := len(out.Tracks)
		if b, err = post(ctx, y.http, y.music, "browse", "WEB_REMIX", webVersion("1."), map[string]any{"continuation": next}); err != nil {
			break
		}
		if next, err = out.take(b); len(out.Tracks) == before {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	out.Total = max(out.Total, len(out.Tracks))
	return out, nil
}

// text is a text of YouTube in its parts.
type text struct {
	Runs []struct {
		Text string `json:"text"`
	} `json:"runs"`
}

func (t text) String() string {
	var b strings.Builder
	for _, r := range t.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// take adds the rows of raw and returns what asks for those after them,
// empty after the last.
func (o *List) take(raw json.RawMessage) (string, error) {
	rows, err := collect(raw, "musicResponsiveListItemRenderer")
	if err != nil {
		return "", fmt.Errorf("the list: %w", err)
	}
	for _, r := range rows {
		var row struct {
			Flex []struct {
				Renderer struct {
					Text text `json:"text"`
				} `json:"musicResponsiveListItemFlexColumnRenderer"`
			} `json:"flexColumns"`
			Fixed []struct {
				Renderer struct {
					Text text `json:"text"`
				} `json:"musicResponsiveListItemFixedColumnRenderer"`
			} `json:"fixedColumns"`
		}
		if err := json.Unmarshal(r, &row); err != nil {
			return "", fmt.Errorf("a row of the list: %w", err)
		}
		if len(row.Flex) < 2 {
			continue
		}
		length := 0
		if len(row.Fixed) > 0 {
			length = seconds(row.Fixed[0].Renderer.Text.String())
		}
		o.add(row.Flex[0].Renderer.Text.String(), row.Flex[1].Renderer.Text.String(), length)
	}
	more, err := collect(raw, "continuationCommand")
	if err != nil || len(more) == 0 {
		return "", err
	}
	var c struct {
		Token string `json:"token"`
	}
	err = json.Unmarshal(more[len(more)-1], &c)
	return c.Token, err
}

// most is how many tracks the list may have.
func (o *List) most() int {
	if o.Favorites {
		return maxLiked
	}
	return maxListTracks
}

func (o *List) add(title, artist string, length int) {
	title, artist = strings.TrimSpace(title), strings.TrimSpace(strings.ReplaceAll(artist, "\u00a0", " "))
	if title != "" && len(o.Tracks) < o.most() {
		o.Tracks = append(o.Tracks, ListTrack{Title: title, Artist: artist, Seconds: length})
	}
}
