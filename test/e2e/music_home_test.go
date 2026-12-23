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

//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

func musicItems(t *testing.T, o mtproto.TLObject) *mtproto.PlumaMusic_Items {
	t.Helper()
	i, ok := o.(interface {
		To_PlumaMusic_Items() *mtproto.PlumaMusic_Items
	})
	if !ok {
		t.Fatalf("not plumaMusic.Items: %T", o)
	}
	return i.To_PlumaMusic_Items()
}

// TestMusicHome: the charts, the home screen, the radio and the lyrics reach
// the music service through the session and bff; the first two are read from
// MySQL, with no engine on the stand, and nothing in them is an address
// (task 138).
func TestMusicHome(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := musicListener(ctx, t, phones[0], "Alice")
	c := alice.c

	// The chart of Pluma as the daily job would leave it: the job of the
	// stand made its own, an empty one, when the service started.
	tag := randomID() & 0xffffff
	var tracks []int64
	for i := range 3 {
		tracks = append(tracks, seedTrack(t, fmt.Sprintf("E2E Act %d", i), fmt.Sprintf("Home %d %d", tag, i), 200))
	}
	stackSQL(t, "INSERT INTO music_lists (kind, owner_id, name, updated_at) VALUES (2, 0, 'pluma', 1) ON DUPLICATE KEY UPDATE id = LAST_INSERT_ID(id);"+
		" SET @list = LAST_INSERT_ID(); DELETE FROM music_list_items WHERE list_id = @list;"+
		fmt.Sprintf(" INSERT INTO music_list_items VALUES (@list, 0, %d), (@list, 1, %d), (@list, 2, %d)", tracks[2], tracks[0], tracks[1]))
	stackSQL(t, fmt.Sprintf("INSERT INTO music_lyrics (track_id, state, words, checked_at, source) VALUES (%d, 2, '[{\"s\": \"one\"}, {\"t\": 1500, \"s\": \"two\"}]', %d, 2)", tracks[0], time.Now().UnixMilli()))

	chart := func(offset string, limit int32, hash int64) (*mtproto.PlumaMusic_Items, error) {
		o, err := c.Invoke(ctx, &mtproto.TLPlumaMusicGetChart{
			Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getChart),
			Chart:       mtproto.MakeTLPlumaMusicChartPluma(nil).To_PlumaMusicChart(),
			Offset:      offset, Limit: limit, Hash: hash,
		})
		if err != nil {
			return nil, err
		}
		return musicItems(t, o), nil
	}
	first, err := chart("", 2, 0)
	if err != nil {
		t.Fatalf("plumaMusic.getChart: %v", err)
	}
	if first.GetCount() != 3 || len(first.GetTracks()) != 2 || first.GetTracks()[0].GetId() != tracks[2] || first.GetNextOffset().GetValue() != "2" {
		t.Errorf("the first page of the chart: %v", first)
	}
	last, err := chart(first.GetNextOffset().GetValue(), 2, 0)
	if err != nil || len(last.GetTracks()) != 1 || last.GetTracks()[0].GetId() != tracks[1] || last.GetNextOffset() != nil {
		t.Errorf("the last page of the chart: %v %v", last, err)
	}
	if same, err := chart("", 2, first.GetHash()); err != nil || same.GetPredicateName() != mtproto.Predicate_plumaMusic_itemsNotModified {
		t.Errorf("the page again: %v %v", same, err)
	}
	if _, err := chart("x", 2, 0); !mtclient.IsRPCError(err, "OFFSET_INVALID") {
		t.Errorf("a bad offset: %v", err)
	}

	home := func(hash int64) *mtproto.PlumaMusic_Home {
		t.Helper()
		o, err := c.Invoke(ctx, &mtproto.TLPlumaMusicGetHome{Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getHome), Hash: hash})
		if err != nil {
			t.Fatalf("plumaMusic.getHome: %v", err)
		}
		h, ok := o.(interface {
			To_PlumaMusic_Home() *mtproto.PlumaMusic_Home
		})
		if !ok {
			t.Fatalf("plumaMusic.getHome returned %T", o)
		}
		return h.To_PlumaMusic_Home()
	}
	h := home(0)
	found := false
	for _, s := range h.GetSections() {
		if len(s.GetTracks())+len(s.GetAlbums())+len(s.GetArtists())+len(s.GetPlaylists()) == 0 {
			t.Errorf("the section %s is empty", s.GetKind())
		}
		if s.GetKind() == "chart_pluma" {
			found = len(s.GetTracks()) == 3 && s.GetTracks()[1].GetId() == tracks[0] && s.GetTracks()[1].GetHasLyrics()
		}
	}
	if !found {
		t.Errorf("the home has no chart of Pluma: %v", h)
	}
	for _, text := range []string{h.String(), first.String(), last.String()} {
		if strings.Contains(text, "http") {
			t.Errorf("an address in an answer: %s", text)
		}
	}
	// Covers may come between the two answers; then the hash is another.
	if again := home(h.GetHash()); again.GetPredicateName() != mtproto.Predicate_plumaMusic_homeNotModified && again.GetHash() == h.GetHash() {
		t.Errorf("the same home again: %s", again.GetPredicateName())
	}

	lyrics := func(id int64) (*mtproto.PlumaMusic_Lyrics, error) {
		o, err := c.Invoke(ctx, &mtproto.TLPlumaMusicGetLyrics{Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getLyrics), TrackId: id})
		if err != nil {
			return nil, err
		}
		l, ok := o.(interface {
			To_PlumaMusic_Lyrics() *mtproto.PlumaMusic_Lyrics
		})
		if !ok {
			t.Fatalf("plumaMusic.getLyrics returned %T", o)
		}
		return l.To_PlumaMusic_Lyrics(), nil
	}
	l, err := lyrics(tracks[0])
	if err != nil || !l.GetSynced() || len(l.GetLines()) != 2 || l.GetLines()[0].GetTimeMs() == nil || l.GetLines()[1].GetTimeMs().GetValue() != 1500 || l.GetLines()[1].GetText() != "two" {
		t.Errorf("the lyrics: %v %v", l, err)
	}
	const unknown = int64(1) << 60
	if _, err := lyrics(unknown); !mtclient.IsRPCError(err, "MUSIC_TRACK_INVALID") {
		t.Errorf("the lyrics of an unknown track: %v", err)
	}

	radio := func(seed int64) (*mtproto.PlumaMusic_Items, error) {
		o, err := c.Invoke(ctx, &mtproto.TLPlumaMusicGetRadio{Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getRadio), TrackId: seed, Limit: 20})
		if err != nil {
			return nil, err
		}
		return musicItems(t, o), nil
	}
	for seed, want := range map[int64]string{
		unknown:                 "MUSIC_TRACK_INVALID",
		-(1 << 38):              "MUSIC_ARTIST_INVALID",
		-1_000_000_000_000 - 77: "MUSIC_PLAYLIST_INVALID",
	} {
		if _, err := radio(seed); !mtclient.IsRPCError(err, want) {
			t.Errorf("the radio of %d: %v, want %s", seed, err, want)
		}
	}

	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		return
	}
	// The job reads the charts of the countries at the start of the service.
	var world *mtproto.PlumaMusic_Items
	for ctx.Err() == nil {
		o, err := c.Invoke(ctx, &mtproto.TLPlumaMusicGetChart{
			Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getChart),
			Chart:       mtproto.MakeTLPlumaMusicChartWorld(nil).To_PlumaMusicChart(),
		})
		if err != nil {
			t.Fatalf("the chart of the world: %v", err)
		}
		if world = musicItems(t, o); world.GetCount() > 0 {
			break
		}
		time.Sleep(5 * time.Second)
	}
	if world.GetCount() < 50 {
		t.Fatalf("the chart of the world has %d tracks", world.GetCount())
	}
	r, err := radio(world.GetTracks()[0].GetId())
	if err != nil || len(r.GetTracks()) < 10 {
		t.Errorf("the radio of the first track of the world: %d tracks, %v", len(r.GetTracks()), err)
	}
}
