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
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"

	"github.com/zeromicro/go-zero/core/logx"
)

// The states of music_lyrics.
const (
	lyricsNone   = 0
	lyricsPlain  = 1
	lyricsSynced = 2
)

const (
	// lyricsNoneTTL and lyricsPlainTTL are how long "no words" and words
	// without times are answered before the engine is asked again: the
	// sources of lyrics are written to by people. Synced ones stay.
	lyricsNoneTTL  = 24 * time.Hour
	lyricsPlainTTL = 30 * 24 * time.Hour
	// lyricsAgain is Registry.lyricsAgain: the engine goes on looking for
	// some seconds after a "none" it had no time for.
	lyricsAgain = 3 * time.Second
	// maxLyricsLines bounds the lines kept: a song has some tens.
	maxLyricsLines = 2000
	// maxLyricsIDs bounds the ids of the engine one ask tries.
	maxLyricsIDs = 3
)

// Lyrics are the words of a track.
type Lyrics struct {
	Synced bool
	Lines  []LyricsLine
}

// LyricsLine is a line of the words; TimeMS is when it is sung, in synced
// lyrics alone.
type LyricsLine struct {
	TimeMS int32  `json:"t,omitempty"`
	Text   string `json:"s"`
}

// Lyrics returns the words of the track of id: synced when the sources have
// them so, else plain; no lines when they have none. found is false for a
// track the registry does not have. The engine is asked the first time and
// again after the TTLs above; while it does not answer, the words known
// before are answered, and without them it is ErrUnavailable.
func (r *Registry) Lyrics(ctx context.Context, id int64) (l *Lyrics, found bool, err error) {
	var one int
	err = r.db.QueryRowContext(ctx, "SELECT 1 FROM music_tracks WHERE id = ?", id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("registry: track %d: %w", id, err)
	}
	l, fresh, err := r.storedLyrics(ctx, id)
	if err != nil || fresh {
		return l, true, err
	}
	loadErr := r.load(ctx, "lyrics:"+strconv.FormatInt(id, 10), func(ctx context.Context) error {
		return r.loadLyrics(ctx, id)
	})
	if loadErr != nil {
		if l == nil {
			return nil, true, loadErr
		}
		logx.WithContext(ctx).Infof("registry: the lyrics of track %d answered as read before: %v", id, loadErr)
		return l, true, nil
	}
	if l, _, err = r.storedLyrics(ctx, id); err != nil {
		return nil, true, err
	}
	if l == nil {
		l = &Lyrics{} // not decided yet: none now, asked again next time
	}
	return l, true, nil
}

// storedLyrics reads the words kept, nil if the track was never asked for,
// and whether they are still answered without the engine.
func (r *Registry) storedLyrics(ctx context.Context, id int64) (*Lyrics, bool, error) {
	var (
		state     int
		words     []byte
		checkedAt int64
	)
	err := r.db.QueryRowContext(ctx, "SELECT state, words, checked_at FROM music_lyrics WHERE track_id = ?", id).Scan(&state, &words, &checkedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("registry: lyrics of track %d: %w", id, err)
	}
	l := &Lyrics{Synced: state == lyricsSynced}
	if state != lyricsNone {
		if err := json.Unmarshal(words, &l.Lines); err != nil {
			return nil, false, fmt.Errorf("registry: lyrics of track %d: %w", id, err)
		}
	}
	age := r.now().Sub(time.UnixMilli(checkedAt))
	return l, state == lyricsSynced || state == lyricsPlain && age < lyricsPlainTTL || state == lyricsNone && age < lyricsNoneTTL, nil
}

// loadLyrics asks the engine for the words of a track and keeps the answer.
// One the engine had no time to give is asked for once more, and if it is
// still undecided nothing is kept.
func (r *Registry) loadLyrics(ctx context.Context, id int64) error {
	ids, err := r.TrackEngineIDs(ctx, id)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return fmt.Errorf("%w: no id of the engine", ErrUnavailable)
	}
	var (
		words   *engine.Lyrics
		pending bool
	)
	for _, eid := range ids[:min(len(ids), maxLyricsIDs)] {
		if words, pending, err = r.engine.Lyrics(ctx, eid); err != nil {
			return fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		if pending {
			select {
			case <-time.After(r.lyricsAgain):
			case <-ctx.Done():
				return fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
			}
			if words, pending, err = r.engine.Lyrics(ctx, eid); err != nil {
				return fmt.Errorf("%w: %w", ErrUnavailable, err)
			}
		}
		if words != nil || pending {
			break
		}
	}
	if pending {
		return nil
	}
	state, body := lyricsNone, []byte(nil)
	if lines := lyricsLines(words); len(lines) > 0 {
		state = lyricsPlain
		if words.Synced {
			state = lyricsSynced
		}
		if body, err = json.Marshal(lines); err != nil {
			return fmt.Errorf("registry: lyrics of track %d: %w", id, err)
		}
	}
	// Words known already are not given up for a "none" of today.
	if _, err := r.db.ExecContext(ctx,
		"INSERT INTO music_lyrics (track_id, state, words, checked_at) VALUES (?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE words = IF(VALUES(state) >= state, VALUES(words), words), state = GREATEST(state, VALUES(state)), checked_at = VALUES(checked_at)",
		id, state, body, r.millis()); err != nil {
		return fmt.Errorf("registry: lyrics of track %d: %w", id, err)
	}
	return nil
}

// lyricsLines are the lines to keep of the engine's: without the empty ones
// before the first and after the last word; those between are the pauses.
func lyricsLines(l *engine.Lyrics) []LyricsLine {
	if l == nil {
		return nil
	}
	var out []LyricsLine
	last := 0
	for _, line := range l.Lines {
		text := cut(line.Text)
		if text == "" && len(out) == 0 {
			continue
		}
		out = append(out, LyricsLine{TimeMS: int32(min(line.StartMS, math.MaxInt32)), Text: text})
		if text != "" {
			last = len(out)
		}
		if len(out) == maxLyricsLines {
			break
		}
	}
	return out[:last]
}
