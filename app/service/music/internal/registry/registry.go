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

// Package registry keeps the catalog of the Music section in MySQL (ADR
// 0077 §1.5, §4): tracks, albums and artists under Pluma's own ids, one row
// for each, whatever ids the engine gave them; the track list of an album,
// the albums and top tracks of an artist; and their covers, stored once as
// photos of Pluma, so that a client never gets an address of the engine or
// of anyone else.
//
// The engine fills the registry: what it answers is registered as it
// comes, and the registry answers from MySQL afterwards, the engine down or
// not.
package registry

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/sync/singleflight"
)

// The kinds of music_engine_refs.
const (
	kindTrack  = 1
	kindAlbum  = 2
	kindArtist = 3
)

const (
	// AlbumTTL and ArtistTTL are how long the track list of an album and
	// the albums and top tracks of an artist are served before the engine
	// is asked again; while it does not answer, the old ones are served.
	AlbumTTL  = 30 * 24 * time.Hour
	ArtistTTL = 7 * 24 * time.Hour
	// TopTracks is how many top tracks of an artist are kept.
	TopTracks = 10
	// MaxArtistAlbums bounds the albums of an artist that are answered.
	MaxArtistAlbums = 100
	// maxText bounds a name kept: a title longer than this is cut; that of
	// an artist, a genre (music_albums.genre) and a search key at the length
	// of their columns.
	maxText      = 500
	maxName      = 255
	maxGenre     = 64
	maxSearchKey = 512
	// loadTimeout bounds the reading of an album or an artist from the
	// engine that a request started; the request may stop waiting before.
	loadTimeout = 30 * time.Second
)

// ErrUnavailable is an item that the engine must be asked for and cannot
// be now.
var ErrUnavailable = errors.New("registry: the engine is needed and does not answer")

// Photos stores the pictures of covers as photos of Pluma.
type Photos interface {
	// UploadPhoto stores a JPEG and returns the photo, as
	// pkg/webfetch.RPCPhotos does.
	UploadPhoto(ctx context.Context, jpeg []byte) ([]byte, error)
}

// Registry is the catalog.
type Registry struct {
	db     *sql.DB
	engine *engine.Client
	photos Photos
	now    func() time.Time
	// lyricsAgain is how long after an undecided answer the engine is asked
	// for the words once more.
	lyricsAgain time.Duration

	// catalogs are the open catalogs, nil without them.
	catalogs Catalogs
	// credits are the tracks to be looked for in them.
	credits chan int64

	loads  singleflight.Group
	covers singleflight.Group
	// fetching holds the covers fetched now.
	fetching chan struct{}
}

// New returns the registry in db, filled from e, with covers stored by p.
func New(db *sql.DB, e *engine.Client, p Photos) *Registry {
	return &Registry{
		db: db, engine: e, photos: p, now: time.Now, lyricsAgain: lyricsAgain,
		credits: make(chan int64, creditsQueue), fetching: make(chan struct{}, coverFetches),
	}
}

// UseCatalogs gives the registry the open catalogs, before it is used.
func (r *Registry) UseCatalogs(c Catalogs) { r.catalogs = c }

// Track is a track of the registry.
type Track struct {
	ID    int64
	Title string
	// Performer names everybody the track is by, once they are known; the
	// main artist until then.
	Performer string
	Duration  int32
	AlbumID   int64
	ArtistID  int64
	Explicit  bool
	// Unavailable is a track the source has no recording of
	// (music_unavailable_tracks, kept by package renditions).
	Unavailable bool
	// HasLyrics is a track whose words are known (Lyrics); not known yet and
	// known to have none both leave it false.
	HasLyrics bool
	// HasClip is a track known to have a music video (music_clips, kept by
	// package renditions); one never looked for has none.
	HasClip bool
	// Album is the title of AlbumID, Cover its cover; both empty without
	// an album.
	Album string
	Cover *Cover

	creditsDue bool
}

// Album is an album of the registry.
type Album struct {
	ID          int64
	Title       string
	Performer   string
	ArtistID    int64
	Year        int32
	TracksCount int32
	Duration    int32
	Cover       *Cover

	engineID string
	loadedAt int64
}

// Artist is an artist of the registry.
type Artist struct {
	ID    int64
	Name  string
	Cover *Cover

	engineID string
	loadedAt int64
}

// Cover is the cover of an album or an artist: Photo is the protobuf of
// the mtproto.Photo in media, empty while there is none.
type Cover struct {
	Photo []byte

	kind      int
	id        int64
	engineID  string
	state     int
	checkedAt int64
}

func hash(key string) []byte {
	h := sha256.Sum256([]byte(key))
	return h[:]
}

func cut(s string) string { return cutTo(s, maxText) }

func cutTo(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// searchKey is the search_key of a record with these names.
func searchKey(names ...string) string {
	return cutTo(musicquery.SearchKey(strings.Join(names, " ")), maxSearchKey)
}

func (r *Registry) millis() int64 { return r.now().UnixMilli() }

// placeholders returns "?,?,…" for n arguments.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// isDuplicate reports a duplicate key of MySQL.
func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// isDeadlock reports a statement MySQL gave up on a deadlock (concurrent
// upserts of one new key may meet so).
func isDeadlock(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && (me.Number == 1213 || me.Number == 1205)
}
