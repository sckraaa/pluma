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

package registry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"slices"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"github.com/disintegration/imaging"
	"github.com/zeromicro/go-zero/core/logx"
)

// Catalogs are the open catalogs beside the engine (*clips.Client, task
// 158): what the engine does not know or gives wrong. Without them artists
// have no pictures and the words of the engine have no times.
type Catalogs interface {
	// Songs, SongWords and Written are for the words of a track (lyrics.go).
	Songs(ctx context.Context, query string) ([]clips.Video, error)
	SongWords(ctx context.Context, id string) ([]clips.Line, error)
	Written(ctx context.Context, query string) ([]clips.Words, error)
	// Artists and ArtistPicture are for the pictures of the artists.
	Artists(ctx context.Context, name string) ([]clips.Artist, error)
	ArtistPicture(ctx context.Context, id int64) ([]byte, error)
	// Tracks and Performers are for everybody a track is by.
	Tracks(ctx context.Context, query string) ([]clips.Track, error)
	Performers(ctx context.Context, id int64) ([]string, error)
	// TrackPicture is for an album the engine has no picture of.
	TrackPicture(ctx context.Context, id int64) ([]byte, error)
	// Preview is the picture of an upload.
	Preview(ctx context.Context, id string) ([]byte, error)
}

// UploadPrefix starts the engine id of a track that is an upload of YouTube
// (RegisterUpload): the rest is the id of its video. The engine does not
// know it.
const UploadPrefix = "yt:"

const (
	// artistTitles is by how many of an artist's tracks they are looked for.
	artistTitles = 3
	// albumTitles is by how many of an album's tracks its picture is looked
	// for.
	albumTitles = 3
	// dominates is how many times the listeners of the next one of the same
	// name an artist must have to be the one meant when no track tells.
	dominates = 20
	// creditsRecheck is when a track the catalog did not know is looked for
	// again.
	creditsRecheck = 30 * 24 * time.Hour
	// creditsQueue bounds the tracks that wait to be looked for.
	creditsQueue = 512
	// creditsEvery spaces the lookups: the catalog counts the requests of an
	// address.
	creditsEvery = 300 * time.Millisecond
)

// artistPicture is the picture of the artist of id: their own or none. The
// engine is not asked: for an artist it has no picture of it answers that of
// somebody like them. An artist is told from others of the name by a track
// both have; when none tells, by being the only one of the name, or by far
// the one people listen to.
func (r *Registry) artistPicture(ctx context.Context, id int64) ([]byte, error) {
	var name string
	if err := r.db.QueryRowContext(ctx, "SELECT name FROM music_artists WHERE id = ?", id).Scan(&name); err != nil {
		return nil, fmt.Errorf("registry: artist %d: %w", id, err)
	}
	if r.catalogs == nil {
		return nil, engine.ErrNoCover
	}
	found, err := r.findArtist(ctx, id, name)
	if err != nil {
		return nil, err
	}
	if found == 0 {
		return nil, engine.ErrNoCover
	}
	img, err := r.catalogs.ArtistPicture(ctx, found)
	if errors.Is(err, clips.ErrGone) {
		return nil, engine.ErrNoCover
	}
	return img, err
}

// albumPicture is the picture of an album the engine has none of: that of
// the same recording of one of its tracks in the open catalog.
func (r *Registry) albumPicture(ctx context.Context, id int64) (img []byte, err error) {
	if r.catalogs == nil {
		return nil, engine.ErrNoCover
	}
	songs, err := r.someTracks(ctx, "SELECT title, performer, duration FROM music_tracks WHERE album_id = ? ORDER BY id LIMIT ?", id, albumTitles)
	if err != nil {
		return nil, fmt.Errorf("registry: tracks of album %d: %w", id, err)
	}
	for _, s := range songs {
		found, err := r.sameTrack(ctx, s.title, s.performer, s.duration)
		if err != nil {
			return nil, err
		}
		if found == 0 {
			continue
		}
		img, err := r.catalogs.TrackPicture(ctx, found)
		if errors.Is(err, clips.ErrGone) {
			continue
		}
		return img, err
	}
	return nil, engine.ErrNoCover
}

type trackNames struct {
	title, performer string
	duration         int32
}

// someTracks are the first limit tracks of an album or an artist.
func (r *Registry) someTracks(ctx context.Context, query string, id int64, limit int) ([]trackNames, error) {
	rows, err := r.db.QueryContext(ctx, query, id, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var list []trackNames
	for rows.Next() {
		var t trackNames
		if err := rows.Scan(&t.title, &t.performer, &t.duration); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// sameTrack is the id of the very recording in the catalog, 0 when it is not
// there.
func (r *Registry) sameTrack(ctx context.Context, title, performer string, duration int32) (int64, error) {
	core, version := identity.SplitTitle(title)
	list, err := r.catalogs.Tracks(ctx, performer+" "+core)
	if err != nil {
		return 0, err
	}
	for _, t := range list {
		theirs, v := identity.SplitTitle(t.Title)
		if v == version && sameName(t.Artist, performer) && musicquery.SearchKey(theirs) == musicquery.SearchKey(core) && identity.SameTrack(t.Seconds, duration) {
			return t.ID, nil
		}
	}
	return 0, nil
}

func (r *Registry) findArtist(ctx context.Context, id int64, name string) (int64, error) {
	key := identity.ArtistKey(name)
	songs, err := r.someTracks(ctx, "SELECT title, performer, duration FROM music_tracks WHERE artist_id = ? ORDER BY id LIMIT ?", id, artistTitles)
	if err != nil {
		return 0, fmt.Errorf("registry: tracks of artist %d: %w", id, err)
	}
	for _, s := range songs {
		core, _ := identity.SplitTitle(s.title)
		list, err := r.catalogs.Tracks(ctx, name+" "+core)
		if err != nil {
			return 0, err
		}
		for _, t := range list {
			theirs, _ := identity.SplitTitle(t.Title)
			if sameName(t.Artist, name) && musicquery.SearchKey(theirs) == musicquery.SearchKey(core) {
				return t.ArtistID, nil
			}
		}
	}
	list, err := r.catalogs.Artists(ctx, name)
	if err != nil {
		return 0, err
	}
	list = slices.DeleteFunc(slices.Clone(list), func(a clips.Artist) bool { return identity.ArtistKey(a.Name) != key })
	slices.SortStableFunc(list, func(a, b clips.Artist) int { return int(min(max(b.Fans-a.Fans, -1), 1)) })
	switch {
	case len(list) == 0:
		return 0, nil
	case len(list) == 1 || list[0].Fans >= dominates*max(list[1].Fans, 1):
		return list[0].ID, nil
	}
	return 0, nil
}

func sameName(a, b string) bool {
	return identity.ArtistKey(a) == identity.ArtistKey(b) || musicquery.SearchKey(a) == musicquery.SearchKey(b)
}

// RegisterUpload registers an upload of YouTube, a remix somebody made, as a
// track with an album of its own name, which has its picture. It is no work
// of an artist of the registry: whoever uploaded it is its performer.
func (r *Registry) RegisterUpload(ctx context.Context, v clips.Video) (int64, error) {
	by := strings.Join(v.Artists, ", ")
	engineID := UploadPrefix + v.ID
	return retrying(func() (int64, error) {
		albumID, err := r.upsertAlbum(ctx, r.db, albumRecord{title: v.Title, performer: by, engineID: engineID, tracksCount: 1, duration: v.Seconds})
		if err != nil {
			return 0, err
		}
		id, err := r.registerTrack(ctx, &trackRecord{title: cut(v.Title), performer: cut(by), duration: v.Seconds, albumID: albumID, engineID: engineID})
		if err != nil || albumID == 0 {
			return id, err
		}
		if _, err := r.db.ExecContext(ctx, "INSERT IGNORE INTO music_album_tracks (album_id, position, track_id) VALUES (?, 0, ?)", albumID, id); err != nil {
			return 0, fmt.Errorf("registry: upload: %w", err)
		}
		return id, nil
	})
}

// RegisterListed registers a track of the open catalog. It has no id of the
// engine until it is played (TrackEngineIDs), so that moving a list of a
// thousand tracks asks the engine, and YouTube behind it, nothing.
func (r *Registry) RegisterListed(ctx context.Context, t clips.Track) (int64, error) {
	if cut(t.Title) == "" || cut(t.Artist) == "" {
		return 0, nil
	}
	return retrying(func() (int64, error) {
		artistID, err := r.upsertArtist(ctx, r.db, t.Artist, "")
		if err != nil {
			return 0, err
		}
		albumID := int64(0)
		if cut(t.Album) != "" {
			if albumID, err = r.upsertAlbum(ctx, r.db, albumRecord{title: t.Album, performer: t.Artist, artistID: artistID}); err != nil {
				return 0, err
			}
		}
		return r.registerTrack(ctx, &trackRecord{title: cut(t.Title), performer: cut(t.Artist), duration: max(t.Seconds, 0), albumID: albumID, artistID: artistID, explicit: t.Explicit})
	})
}

// square cuts the middle out of the picture of a video, which is 16:9 and in
// older ones has black bars above and below to make it 4:3.
func square(img []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(img))
	if err != nil {
		return nil, fmt.Errorf("the picture of a video: %w", err)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w*3 == h*4 {
		h = w * 9 / 16
	}
	side := min(w, h)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, imaging.CropCenter(src, side, side), &jpeg.Options{Quality: 92}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// credit has the tracks that are not known to have all their performers
// looked for, soon and beside the request.
func (r *Registry) credit(tracks []*Track) {
	if r.catalogs == nil {
		return
	}
	for _, t := range tracks {
		if t.creditsDue {
			select {
			case r.credits <- t.ID:
			default: // the next answer with it asks again
				return
			}
		}
	}
}

// Run looks for everybody the tracks shown are by, until ctx is done: the
// engine names the main artist alone.
func (r *Registry) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-r.credits:
			asked, err := r.learnCredits(ctx, id)
			if err != nil && ctx.Err() == nil {
				logx.WithContext(ctx).Infof("registry: the performers of track %d: %v", id, err)
			}
			if !asked && err == nil {
				continue
			}
			select {
			case <-time.After(creditsEvery):
			case <-ctx.Done():
				return
			}
		}
	}
}

func (r *Registry) learnCredits(ctx context.Context, id int64) (asked bool, err error) {
	var (
		title, performer string
		duration         int32
		checked          int64
	)
	err = r.db.QueryRowContext(ctx, "SELECT title, performer, duration, credits_checked_at FROM music_tracks WHERE id = ?", id).
		Scan(&title, &performer, &duration, &checked)
	if err != nil {
		return false, fmt.Errorf("registry: track %d: %w", id, err)
	}
	if checked != 0 && r.now().Sub(time.UnixMilli(checked)) < creditsRecheck {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, coverTimeout)
	defer cancel()
	found, err := r.sameTrack(ctx, title, performer, duration)
	if err != nil {
		return true, err
	}
	var credits string
	if found != 0 {
		names, err := r.catalogs.Performers(ctx, found)
		if err != nil {
			return true, err
		}
		if len(names) > 1 {
			// The main one as the registry spells them.
			// The catalog names some of them twice.
			named := []string{performer}
			for _, n := range names {
				if !slices.ContainsFunc(named, func(have string) bool { return sameName(n, have) }) {
					named = append(named, n)
				}
			}
			credits = strings.Join(named, ", ")
		}
	}
	credits = cut(credits)
	by := credits
	if by == "" {
		by = performer
	}
	if _, err := r.db.ExecContext(ctx, "UPDATE music_tracks SET credits = ?, credits_checked_at = ?, search_key = ? WHERE id = ?",
		credits, r.millis(), searchKey(by, title), id); err != nil {
		return true, fmt.Errorf("registry: the performers of track %d: %w", id, err)
	}
	return true, nil
}
