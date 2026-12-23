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

package search

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/clips"
	"github.com/teamgram/teamgram-server/app/service/music/internal/identity"
	"github.com/teamgram/teamgram-server/app/service/music/internal/words"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"github.com/zeromicro/go-zero/core/logx"
)

// What the engine cannot find (task 158): a song by a line of its words, and
// the remixes people make themselves and upload to YouTube.

// Outside is YouTube and the collection of words (*clips.Client).
type Outside interface {
	Uploads(ctx context.Context, query string) ([]clips.Video, error)
	Videos(ctx context.Context, query string) ([]clips.Video, error)
	Written(ctx context.Context, query string) ([]clips.Words, error)
}

const (
	// lineWords is how many words a query has at least to be taken for a
	// line of a song.
	lineWords = 4
	// lineSongs is how many songs a line is looked for in.
	lineSongs = 3
	// lineCovered is the share of the line that must be in the words of a
	// song, next to each other.
	lineCovered = 0.7
	// lineAgree is how many of the uploads found must be of one song for it
	// to be the one when nobody wrote its words down.
	lineAgree = 3

	// maxRemixes bounds the uploads of an answer.
	maxRemixes = 6
	// A remix lasts as a song does: shorter is an excerpt, longer a mix of
	// many.
	minRemix = 60
	maxRemix = 12 * 60
	// titledWait is how long an answer that is a song called just like the
	// query waits for another that has the query for a line.
	titledWait = 4 * time.Second
	// outsideTimeout bounds all that is asked outside for one query.
	outsideTimeout = 12 * time.Second
)

// remixWords are what the makers of such uploads call them; one ending in *
// is the beginning of a word.
var remixWords = []string{
	"slowed", "slow", "reverb", "remix*", "rmx", "speed", "sped", "nightcore", "daycore", "bass", "bassboost*", "boosted",
	"mashup", "phonk", "edit", "8d", "lofi", "lo-fi", "flip", "bootleg", "ремикс*", "замедлен*", "ускорен*", "мэшап", "басс",
}

// notMusic are the words of videos about songs.
var notMusic = []string{
	"реакция", "reaction", "обзор", "разбор", "караоке", "karaoke", "tutorial", "урок", "минус", "интервью", "interview",
	"teaser", "тизер", "cover", "кавер", "куплет*", "сборник", "playlist", "плейлист", "mix", "микс", "hour", "hours", "час", "часов",
}

func hasAny(title string, list []string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return strings.ContainsRune(" |()[]{}+,.!/&~_-–—\"'«»", r) }) {
		if slices.ContainsFunc(list, func(m string) bool {
			stem, ok := strings.CutSuffix(m, "*")
			return w == m || ok && strings.HasPrefix(w, stem)
		}) {
			return true
		}
	}
	return false
}

// wantsRemix reports whether a query asks for one.
func wantsRemix(query string) bool { return hasAny(query, remixWords) }

// remixes returns the uploads of people found for query, never an ordinary
// video: YouTube Music finds music alone, and of that those are taken that
// their makers call a remix and that have every word of the query in the
// title.
func (s *Searcher) remixes(ctx context.Context, query string, refused *atomic.Bool) []clips.Video {
	text := query
	if !wantsRemix(query) {
		text += " slowed reverb remix"
	}
	list, err := s.outside.Videos(ctx, text)
	if errors.Is(err, clips.ErrLimited) {
		// The search of all uploads has another way when YouTube refuses
		// this address.
		list, err = s.outside.Uploads(ctx, text)
	}
	if err != nil {
		refused.Store(true)
		logx.WithContext(ctx).Infof("search: uploads: %v", err)
		return nil
	}
	var asked []string
	for _, w := range strings.Fields(query) {
		if !hasAny(w, remixWords) {
			asked = append(asked, w)
		}
	}
	want := musicquery.KeyWords(strings.Join(asked, " "))
	var out []clips.Video
	seen := map[string]bool{}
	for _, v := range list {
		title := musicquery.SearchKey(v.Title)
		if v.Official || v.Seconds < minRemix || v.Seconds > maxRemix || !hasAny(v.Title, remixWords) || hasAny(v.Title, notMusic) ||
			len(want) == 0 || !musicquery.Named(title+" "+musicquery.SearchKey(strings.Join(v.Artists, " ")), want) || seen[title] {
			continue
		}
		seen[title] = true
		if out = append(out, v); len(out) == maxRemixes {
			break
		}
	}
	return out
}

// guess is a song that uploads found by a line may be of.
type guess struct {
	text  string // "performer title"
	votes int
}

// guesses reads the songs out of the titles of uploads, those most of them
// are of first.
func guesses(list []clips.Video) []guess {
	var out []guess
	byTitle := map[string]int{}
	for _, v := range list {
		core, _ := identity.SplitTitle(v.Title)
		performer, title := strings.TrimSuffix(strings.Join(v.Artists, " "), " - Topic"), core
		for _, dash := range []string{" - ", " – ", " — ", " | "} {
			if a, b, ok := strings.Cut(core, dash); ok {
				performer, title = a, b
				break
			}
		}
		title = strings.Trim(title, " \"«»,.")
		key := musicquery.SearchKey(title)
		if key == "" || v.Seconds > maxRemix {
			continue
		}
		if i, ok := byTitle[key]; ok {
			out[i].votes++
			continue
		}
		byTitle[key] = len(out)
		out = append(out, guess{text: strings.TrimSpace(performer) + " " + title, votes: 1})
	}
	slices.SortStableFunc(out, func(a, b guess) int { return b.votes - a.votes })
	return out[:min(len(out), lineSongs)]
}

// sung is a track found by a line. proved is a line that is in the words
// written down for it, not only in the uploads.
type sung struct {
	row    Row
	proved bool
}

// byLine returns the tracks query is a line of. YouTube knows songs by their
// words; which song an upload is of is proved by the words written down for
// it, or by several uploads being of one song.
func (s *Searcher) byLine(ctx context.Context, query string, refused *atomic.Bool) []sung {
	list, err := s.outside.Uploads(ctx, query+" текст песни")
	if err != nil {
		refused.Store(true)
		logx.WithContext(ctx).Infof("search: by a line: %v", err)
		return nil
	}
	songs := guesses(list)
	found := make([]sung, len(songs))
	var wg sync.WaitGroup
	for i, g := range songs {
		wg.Go(func() {
			proved := s.sings(ctx, g.text, query)
			if g.votes < lineAgree && !proved {
				return
			}
			src := newSource(s, 0, known)
			ranked, err := musicquery.Search(ctx, src, g.text)
			if err != nil || len(ranked.Songs) == 0 || !ranked.Named.Songs[0] {
				return
			}
			ranked.Songs, ranked.Named.Songs = ranked.Songs[:1], ranked.Named.Songs[:1]
			ranked.Albums, ranked.Named.Albums = nil, nil
			ranked.Artists, ranked.Named.Artists = nil, nil
			a, err := src.answer(ctx, ranked)
			if err != nil {
				logx.WithContext(ctx).Errorf("search: by a line: %v", err)
				return
			}
			if len(a.Tracks) > 0 {
				found[i] = sung{row: a.Tracks[0], proved: proved}
			}
		})
	}
	wg.Wait()
	return slices.DeleteFunc(found, func(f sung) bool { return f.row.ID == 0 })
}

// sings reports whether the words written down for the song have the line.
func (s *Searcher) sings(ctx context.Context, song, line string) bool {
	list, err := s.outside.Written(ctx, song)
	if err != nil {
		return false
	}
	for _, w := range list {
		lines := make([]words.Line, len(w.Lines))
		for i, l := range w.Lines {
			lines[i] = words.Line{Text: l.Text}
		}
		if words.Coverage(line, lines) >= lineCovered {
			return true
		}
	}
	return false
}

// extra is what is found outside for one query.
type extra struct {
	line    []Row
	remixes []Row
}

// titled reports whether the best answer is a song whose title alone has
// every word of the query: somebody may have called an upload by the best
// known line of another song.
func titled(query string, ranked musicquery.Answer) bool {
	return ranked.Top == musicquery.KindSong && len(ranked.Songs) > 0 &&
		musicquery.Named(musicquery.SearchKey(ranked.Songs[0].Title), musicquery.KeyWords(query))
}

// tracks returns the rows of songs; with proved only those whose words have
// the line.
func tracks(songs []sung, proved bool) []Row {
	var out []Row
	for _, s := range songs {
		if s.proved || !proved {
			out = append(out, s.row)
		}
	}
	return out
}

func none[T any]() <-chan []T {
	ch := make(chan []T)
	close(ch)
	return ch
}

// remixWait is how long an answer waits for the remixes when all the rest of
// it is ready.
func remixWait(query string) time.Duration {
	if wantsRemix(query) {
		return outsideTimeout
	}
	return 2 * time.Second
}

// beside runs fn beside the search that asked for it.
func beside[T any](ctx context.Context, fn func(context.Context) []T) <-chan []T {
	ch := make(chan []T, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), outsideTimeout)
		defer cancel()
		ch <- fn(ctx)
	}()
	return ch
}

// lookOutside starts to look for query outside the catalog; the answer waits
// for what it needs of it. refused is set, before the channels answer, when
// what is outside could not be asked: nothing found is not the answer then.
func (s *Searcher) lookOutside(ctx context.Context, query string, refused *atomic.Bool) (line <-chan []sung, remixes <-chan []Row) {
	if s.outside == nil {
		return none[sung](), none[Row]()
	}
	line = none[sung]()
	if len(musicquery.Tokens(query)) >= lineWords {
		line = beside(ctx, func(ctx context.Context) []sung { return s.byLine(ctx, query, refused) })
	}
	remixes = beside(ctx, func(ctx context.Context) []Row {
		var out []Row
		for _, v := range s.remixes(ctx, query, refused) {
			id, err := s.catalog.RegisterUpload(ctx, v)
			if err != nil {
				logx.WithContext(ctx).Errorf("search: an upload: %v", err)
				return out
			}
			out = append(out, Row{ID: id})
		}
		return out
	})
	return line, remixes
}

// join puts what was found outside into an answer: the songs of a line
// before all, remixes first when they were asked for and last when not. An
// upload the catalog's own rows have already stays where it is.
func (a *Answer) join(query string, e extra) {
	remixes := e.remixes
	if !wantsRemix(query) {
		remixes = slices.DeleteFunc(slices.Clone(remixes), func(r Row) bool {
			return slices.ContainsFunc(a.Tracks, func(t Row) bool { return t.ID == r.ID })
		})
	}
	var out []Row
	add := func(rows []Row) {
		for _, r := range rows {
			if r.ID != 0 && !slices.ContainsFunc(out, func(t Row) bool { return t.ID == r.ID }) {
				out = append(out, r)
			}
		}
	}
	add(e.line)
	if wantsRemix(query) {
		add(remixes)
	}
	add(a.Tracks)
	add(remixes)
	a.Tracks = out
}
