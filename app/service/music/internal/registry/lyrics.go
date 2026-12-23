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
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
	"github.com/teamgram/teamgram-server/app/service/music/internal/words"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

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
		source    int
		body      []byte
		checkedAt int64
	)
	err := r.db.QueryRowContext(ctx, "SELECT state, words, source, checked_at FROM music_lyrics WHERE track_id = ?", id).Scan(&state, &body, &source, &checkedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("registry: lyrics of track %d: %w", id, err)
	}
	l := &Lyrics{Synced: state == lyricsSynced}
	if state != lyricsNone {
		if err := json.Unmarshal(body, &l.Lines); err != nil {
			return nil, false, fmt.Errorf("registry: lyrics of track %d: %w", id, err)
		}
	}
	age := r.now().Sub(time.UnixMilli(checkedAt))
	if r.catalogs != nil && source == lyricsOld {
		// Possibly of another recording: not answered again.
		return nil, false, nil
	}
	if source == lyricsPart && age >= lyricsPartTTL {
		return l, false, nil
	}
	return l, state == lyricsSynced || state == lyricsPlain && age < lyricsPlainTTL || state == lyricsNone && age < lyricsNoneTTL, nil
}

// The versions of music_lyrics.source: what the words of a row were made of.
const (
	// lyricsOld are of the engine by the names alone, possibly those of
	// another recording: they are read anew.
	lyricsOld = 0
	// lyricsPart are of the right recording, but one of the sources did not
	// answer: read again after lyricsPartTTL.
	lyricsPart = 1
	// lyricsWhole are of all the sources.
	lyricsWhole = 2
)

const (
	lyricsPartTTL = 6 * time.Hour
	// sameWritten is how much two versions of the words must agree for one
	// to complete the other (words.Same).
	sameWritten = 0.8
)

// wanted is what the words of a track are looked for by.
type wanted struct {
	title, performer, credits string
	// seconds is the length of the recording that is played, of the catalog
	// while there is none.
	seconds int32
}

func (s *wanted) names() []string {
	if s.credits != "" {
		return clips.Performers(s.credits)
	}
	return clips.Performers(s.performer)
}

// loadLyrics looks for the words of a track and keeps what it finds.
func (r *Registry) loadLyrics(ctx context.Context, id int64) error {
	var (
		s     wanted
		found []words.Line
		state = lyricsWhole
	)
	err := r.db.QueryRowContext(ctx, "SELECT t.title, t.performer, t.credits, COALESCE(NULLIF((SELECT MAX(f.duration) FROM music_renditions f WHERE f.track_id = t.id AND f.kind = 'yt'), 0), t.duration)"+
		" FROM music_tracks t WHERE t.id = ?", id).Scan(&s.title, &s.performer, &s.credits, &s.seconds)
	if err != nil {
		return fmt.Errorf("registry: track %d: %w", id, err)
	}
	if r.catalogs != nil {
		var whole bool
		if found, whole, err = r.recordingLyrics(ctx, &s); err != nil {
			return fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		if !whole {
			state = lyricsPart
		}
	}
	if len(found) == 0 {
		var pending bool
		if found, pending, err = r.engineLyrics(ctx, id); err != nil || pending {
			return err
		}
	}
	return r.keepLyrics(ctx, id, found, state)
}

// recordingLyrics returns the words of the very recording: the names, the
// take and the length must be the track's, since a song may have been
// released again with another verse. The lines and their times are those of
// YouTube Music, whose recording is the one played; what a label had cut out
// of them comes from the open collection (words.Restore). whole is false
// when one of the two did not answer.
func (r *Registry) recordingLyrics(ctx context.Context, s *wanted) (found []words.Line, whole bool, err error) {
	core, _ := identity.SplitTitle(s.title)
	by := s.credits
	if by == "" {
		by = s.performer
	}
	timed, terr := r.timedLyrics(ctx, s, by+" "+core)
	written, werr := r.catalogs.Written(ctx, s.performer+" "+core)
	if terr != nil && werr != nil {
		return nil, false, errors.Join(terr, werr)
	}
	whole = terr == nil && werr == nil
	var same, other [][]words.Line
	for _, w := range written {
		lines := make([]words.Line, len(w.Lines))
		for i, l := range w.Lines {
			lines[i] = words.Line{MS: l.MS, Text: l.Text}
		}
		if len(lines) == 0 || !s.titled(w.Title) || !s.by(w.Artist) {
			continue
		}
		if s.long(w.Seconds) {
			same = append(same, lines)
		} else {
			other = append(other, lines)
		}
	}
	// The fullest that is not starred first.
	for _, list := range [][][]words.Line{same, other} {
		slices.SortStableFunc(list, func(a, b []words.Line) int {
			if ca, cb := words.Censored(a), words.Censored(b); ca != cb {
				if ca {
					return 1
				}
				return -1
			}
			return words.Count(b) - words.Count(a)
		})
	}
	if len(timed) > 0 {
		for _, w := range append(same, other...) {
			if words.Same(timed, w) < sameWritten {
				continue
			}
			if out, ok := words.Restore(timed, w, s.seconds*1000); ok {
				return out, whole, nil
			}
		}
		return timed, whole, nil
	}
	if len(same) == 0 {
		return nil, whole, nil
	}
	// Times somebody wrote down for a recording of this length.
	for _, w := range same {
		if words.Synced(w) {
			if out, ok := words.Restore(w, same[0], s.seconds*1000); ok {
				return out, whole, nil
			}
			return w, whole, nil
		}
	}
	return same[0], whole, nil
}

// timedLyrics are the words YouTube Music has for the recording.
func (r *Registry) timedLyrics(ctx context.Context, s *wanted, query string) ([]words.Line, error) {
	list, err := r.catalogs.Songs(ctx, query)
	if err != nil {
		return nil, err
	}
	best, score := -1, 0
	for i, v := range list {
		if !s.titled(v.Title) || !s.long(v.Seconds) || v.Seconds == 0 {
			continue
		}
		// Of two of one length the one by the same people is it.
		have := s.shared(strings.Join(v.Artists, ", ") + ", " + featured(v.Title))
		if have > score {
			best, score = i, have
		}
	}
	if best < 0 {
		return nil, nil
	}
	lines, err := r.catalogs.SongWords(ctx, list[best].ID)
	if errors.Is(err, clips.ErrGone) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]words.Line, len(lines))
	for i, l := range lines {
		out[i] = words.Line{MS: l.MS, Text: strings.Trim(l.Text, "♪ ")}
	}
	if !words.Synced(out) {
		return nil, nil
	}
	return out, nil
}

// titled reports whether a title is that of the song and of the same take.
func (s *wanted) titled(title string) bool {
	core, take := identity.SplitTitle(title)
	mine, version := identity.SplitTitle(s.title)
	return take == version && musicquery.SearchKey(core) == musicquery.SearchKey(mine)
}

// long reports whether a recording of so many seconds may be this one.
func (s *wanted) long(seconds int32) bool { return identity.SameTrack(s.seconds, seconds) }

// shared is how many of the names of a credit are those of the song.
func (s *wanted) shared(credit string) int {
	n, mine := 0, s.names()
	for _, k := range clips.Performers(credit) {
		if slices.Contains(mine, k) {
			n++
		}
	}
	return n
}

func (s *wanted) by(credit string) bool { return s.shared(credit) > 0 }

// featured are the guests a title names: "Song (feat. X)".
func featured(title string) string {
	lower := strings.ToLower(title)
	for _, w := range []string{"feat. ", "ft. "} {
		if i := strings.Index(lower, w); i >= 0 && len(lower) == len(title) {
			return strings.Trim(title[i+len(w):], ")] ")
		}
	}
	return ""
}

// engineLyrics are the words the engine finds by the names of the track.
// It does not tell of which recording they are, so beside the open catalogs
// they come without times. One the engine had no time to give is asked for
// once more; pending is one still undecided.
func (r *Registry) engineLyrics(ctx context.Context, id int64) (found []words.Line, pending bool, err error) {
	ids, err := r.TrackEngineIDs(ctx, id)
	if err != nil {
		return nil, false, err
	}
	ids = slices.DeleteFunc(ids, func(eid string) bool { return strings.HasPrefix(eid, UploadPrefix) })
	if len(ids) == 0 {
		return nil, false, nil
	}
	var l *engine.Lyrics
	for _, eid := range ids[:min(len(ids), maxLyricsIDs)] {
		if l, pending, err = r.engine.Lyrics(ctx, eid); err != nil {
			return nil, false, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		if pending {
			select {
			case <-time.After(r.lyricsAgain):
			case <-ctx.Done():
				return nil, false, fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
			}
			if l, pending, err = r.engine.Lyrics(ctx, eid); err != nil {
				return nil, false, fmt.Errorf("%w: %w", ErrUnavailable, err)
			}
		}
		if l != nil || pending {
			break
		}
	}
	if l == nil {
		return nil, pending, nil
	}
	for _, line := range l.Lines {
		ms := int32(-1)
		if l.Synced && r.catalogs == nil {
			ms = int32(min(line.StartMS, math.MaxInt32))
		}
		found = append(found, words.Line{MS: ms, Text: line.Text})
	}
	return found, false, nil
}

func (r *Registry) keepLyrics(ctx context.Context, id int64, found []words.Line, source int) error {
	state, body := lyricsNone, []byte(nil)
	if lines := lyricsLines(found); len(lines) > 0 {
		state = lyricsPlain
		if words.Synced(found) {
			state = lyricsSynced
		}
		var err error
		if body, err = json.Marshal(lines); err != nil {
			return fmt.Errorf("registry: lyrics of track %d: %w", id, err)
		}
	}
	// Words of the right recording are not given up for a worse answer of
	// today; those read by the names alone are.
	if _, err := r.db.ExecContext(ctx,
		"INSERT INTO music_lyrics (track_id, state, words, source, checked_at) VALUES (?, ?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE words = IF(source = 0 OR VALUES(state) >= state, VALUES(words), words),"+
			" state = IF(source = 0, VALUES(state), GREATEST(state, VALUES(state))),"+
			" source = VALUES(source), checked_at = VALUES(checked_at)",
		id, state, body, source, r.millis()); err != nil {
		return fmt.Errorf("registry: lyrics of track %d: %w", id, err)
	}
	return nil
}

// lyricsLines are the lines to keep: without the empty ones before the first
// and after the last word; those between are the pauses.
func lyricsLines(found []words.Line) []LyricsLine {
	var out []LyricsLine
	last := 0
	for _, line := range found {
		text := cut(line.Text)
		if text == "" && len(out) == 0 {
			continue
		}
		out = append(out, LyricsLine{TimeMS: max(line.MS, 0), Text: text})
		if text != "" {
			last = len(out)
		}
		if len(out) == maxLyricsLines {
			break
		}
	}
	return out[:last]
}
