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
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/pkg/webfetch"

	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/sync/singleflight"
)

// The states of a cover (music_artists.cover_state, music_albums.cover_state).
const (
	coverUntried = 0
	coverStored  = 1
	coverNone    = 2
	coverFailed  = 3
)

const (
	// CoverSize is the size the engine is asked for: the stored photo is
	// at most webfetch.MaxSide anyway.
	CoverSize = 1000
	// coverRetry is when a failed cover is tried again, coverRecheck when
	// an item the engine had no cover for is asked again.
	coverRetry   = time.Minute
	coverRecheck = 7 * 24 * time.Hour
	// coverTimeout bounds the fetch and the storing of one cover.
	coverTimeout = 30 * time.Second
	// coverFetches is how many covers are fetched at once; those of an
	// answer beyond them wait for their turn, the first ones first.
	coverFetches = 8
	// coverBusy is how long a cover waits when the engine had no slot or a
	// source did not answer; it is asked for at most coverTries times in
	// the first case and coverFaults in the second.
	coverBusy   = 2 * time.Second
	coverTries  = 5
	coverFaults = 2
)

// due reports whether the cover is to be fetched now.
func (c *Cover) due(now time.Time) bool {
	checked := time.UnixMilli(c.checkedAt)
	switch c.state {
	case coverUntried:
		return true
	case coverFailed:
		return now.Sub(checked) >= coverRetry
	case coverNone:
		return now.Sub(checked) >= coverRecheck
	}
	return false
}

// EnsureCovers gives the covers that have no photo yet one, waiting for
// them at most wait. A cover that takes longer is stored all the same, in
// the background, for the next answer: a request is never held up long by
// a cover, and every cover is fetched once however many requests show it.
// All of them are fetched, coverFetches at once.
func (r *Registry) EnsureCovers(ctx context.Context, covers []*Cover, wait time.Duration) {
	now := r.now()
	type pending struct {
		ch     <-chan singleflight.Result
		covers []*Cover
	}
	byKey := map[string]*pending{}
	var order []string
	for _, c := range covers {
		if c == nil || len(c.Photo) != 0 || !c.due(now) {
			continue
		}
		key := strconv.Itoa(c.kind) + ":" + strconv.FormatInt(c.id, 10)
		if p, ok := byKey[key]; ok {
			p.covers = append(p.covers, c)
			continue
		}
		ch := r.covers.DoChan(key, func() (any, error) { return r.fetchTurn(context.WithoutCancel(ctx), c) })
		byKey[key] = &pending{ch: ch, covers: []*Cover{c}}
		order = append(order, key)
	}
	if len(order) == 0 {
		return
	}
	wctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for _, key := range order {
		p := byKey[key]
		select {
		case res := <-p.ch:
			if photo, ok := res.Val.([]byte); ok && res.Err == nil {
				for _, c := range p.covers {
					c.Photo = photo
				}
			}
		case <-wctx.Done():
			return
		}
	}
}

// fetchTurn fetches a cover in its turn, again while the engine is busy and
// once more when a source did not answer: who looks at the list now would
// not see the cover otherwise, however short the failure was.
func (r *Registry) fetchTurn(ctx context.Context, c *Cover) (photo []byte, err error) {
	faults := 0
	for range coverTries {
		r.fetching <- struct{}{}
		fctx, cancel := context.WithTimeout(ctx, coverTimeout)
		photo, err = r.fetchCover(fctx, c)
		cancel()
		<-r.fetching
		switch {
		case errors.Is(err, engine.ErrNoSlot):
		case errors.Is(err, engine.ErrUnavailable), errors.Is(err, clips.ErrUnavailable):
			if faults++; faults == coverFaults {
				return photo, err
			}
		default:
			return photo, err
		}
		time.Sleep(coverBusy)
	}
	return photo, err
}

// picture is the picture of c as its source gives it.
func (r *Registry) picture(ctx context.Context, c *Cover) ([]byte, error) {
	if c.kind == kindArtist {
		return r.artistPicture(ctx, c.id)
	}
	if id, ok := strings.CutPrefix(c.engineID, UploadPrefix); ok {
		if r.catalogs == nil {
			return nil, engine.ErrNoCover
		}
		img, err := r.catalogs.Preview(ctx, id)
		if errors.Is(err, clips.ErrGone) {
			return nil, engine.ErrNoCover
		}
		if err != nil {
			return nil, err
		}
		return square(img)
	}
	if c.engineID != "" {
		img, err := r.engine.CoverArt(ctx, c.engineID, CoverSize)
		if !errors.Is(err, engine.ErrNoCover) {
			return img, err
		}
	}
	return r.albumPicture(ctx, c.id)
}

// fetchCover fetches the cover of c from its source, stores it as a photo
// and records the outcome; it returns the photo.
func (r *Registry) fetchCover(ctx context.Context, c *Cover) ([]byte, error) {
	table, own := "music_albums", ""
	if c.kind == kindArtist {
		table, own = "music_artists", ", cover_own = 1"
	}
	record := func(state int, photo []byte) error {
		_, err := r.db.ExecContext(ctx, "UPDATE "+table+" SET cover_state = ?, cover_photo = ?, cover_checked_at = ?, cover_recognized = 1"+own+" WHERE id = ?", // table and own are constants of this function
			state, photo, r.millis(), c.id)
		if err != nil {
			return fmt.Errorf("registry: cover of %s %d: %w", table, c.id, err)
		}
		return nil
	}
	img, err := r.picture(ctx, c)
	if errors.Is(err, engine.ErrNoCover) {
		return nil, errors.Join(errNoCover, record(coverNone, nil))
	}
	if errors.Is(err, engine.ErrNoSlot) {
		// The engine was busy with other calls and was not asked: the
		// cover keeps its state and is fetched for a later answer.
		return nil, err
	}
	if err != nil {
		logx.WithContext(ctx).Infof("registry: cover of %s %d not fetched: %v", table, c.id, err)
		return nil, errors.Join(err, record(coverFailed, nil))
	}
	jpeg, _, _, err := webfetch.PictureJPEG(img)
	if err != nil {
		// Not a picture the server stores (an icon, a broken file): as
		// good as none.
		logx.WithContext(ctx).Infof("registry: cover of %s %d is not a picture: %v", table, c.id, err)
		return nil, errors.Join(errNoCover, record(coverNone, nil))
	}
	photo, err := r.photos.UploadPhoto(ctx, jpeg)
	if err != nil {
		logx.WithContext(ctx).Errorf("registry: cover of %s %d not stored: %v", table, c.id, err)
		return nil, errors.Join(err, record(coverFailed, nil))
	}
	if err := record(coverStored, photo); err != nil {
		return nil, err
	}
	return photo, nil
}

var errNoCover = errors.New("registry: no cover")
