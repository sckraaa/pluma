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

package clips

import (
	"context"
	"net/url"
	"strconv"
)

// The open catalogs the same service reads (app/ops/musicclips/catalog.go,
// task 158).

// Line is a line of the words of a song; MS is when it is sung, -1 when that
// is not known.
type Line struct {
	MS   int32  `json:"ms"`
	Text string `json:"text"`
}

// Words are the words of a song as somebody wrote them down.
type Words struct {
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Seconds int32  `json:"seconds"`
	Lines   []Line `json:"lines"`
}

// Artist is an artist of the catalog. Picture tells whether there is one of
// theirs.
type Artist struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Fans    int64  `json:"fans"`
	Picture bool   `json:"picture"`
}

// Track is a track of the catalog by its main artist.
type Track struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	ArtistID int64  `json:"artist_id"`
	Seconds  int32  `json:"seconds"`
	Album    string `json:"album"`
	Explicit bool   `json:"explicit"`
}

// Songs returns the songs YouTube Music finds for query, in its order.
func (c *Client) Songs(ctx context.Context, query string) ([]Video, error) {
	var out struct {
		Videos []Video `json:"videos"`
	}
	err := c.read(ctx, "/songs", query, &out)
	return out.Videos, err
}

// SongWords returns the words of the song of id with their times, ErrGone
// when there are none.
func (c *Client) SongWords(ctx context.Context, id string) ([]Line, error) {
	var out struct {
		Lines []Line `json:"lines"`
	}
	err := c.read(ctx, "/songs/"+url.PathEscape(id)+"/words", "", &out)
	return out.Lines, err
}

// Written returns the words people wrote down for the songs query finds.
func (c *Client) Written(ctx context.Context, query string) ([]Words, error) {
	var out struct {
		Words []Words `json:"words"`
	}
	err := c.read(ctx, "/words", query, &out)
	return out.Words, err
}

// Uploads returns what the search of YouTube finds for query, a line of the
// words of a song too.
func (c *Client) Uploads(ctx context.Context, query string) ([]Video, error) {
	var out struct {
		Videos []Video `json:"videos"`
	}
	err := c.read(ctx, "/uploads", query, &out)
	return out.Videos, err
}

// Artists returns the artists of the catalog found by name.
func (c *Client) Artists(ctx context.Context, name string) ([]Artist, error) {
	var out struct {
		Artists []Artist `json:"artists"`
	}
	err := c.read(ctx, "/artists", name, &out)
	return out.Artists, err
}

// Tracks returns the tracks of the catalog found by query.
func (c *Client) Tracks(ctx context.Context, query string) ([]Track, error) {
	var out struct {
		Tracks []Track `json:"tracks"`
	}
	err := c.read(ctx, "/tracks", query, &out)
	return out.Tracks, err
}

// Performers returns everybody the track of id is by, the main artist first.
func (c *Client) Performers(ctx context.Context, id int64) ([]string, error) {
	var out struct {
		Names []string `json:"names"`
	}
	err := c.read(ctx, "/tracks/"+strconv.FormatInt(id, 10)+"/artists", "", &out)
	return out.Names, err
}

// TrackPicture returns the picture of the album the track is on, a JPEG;
// ErrGone when it has none.
func (c *Client) TrackPicture(ctx context.Context, id int64) ([]byte, error) {
	return c.picture(ctx, "/tracks/"+strconv.FormatInt(id, 10)+"/picture.jpg")
}

// ArtistPicture returns the artist's own picture, a JPEG; ErrGone when they
// have none.
func (c *Client) ArtistPicture(ctx context.Context, id int64) ([]byte, error) {
	return c.picture(ctx, "/artists/"+strconv.FormatInt(id, 10)+"/picture.jpg")
}
