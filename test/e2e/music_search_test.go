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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
	"github.com/teamgram/teamgram-server/pkg/musicquery"

	"google.golang.org/protobuf/types/known/wrapperspb"
)

// searchMusic is plumaMusic.search.
func searchMusic(ctx context.Context, u *user, q, filter, offset string, limit int32) (*mtproto.PlumaMusic_Items, error) {
	o, err := u.c.Invoke(ctx, &mtproto.TLPlumaMusicSearch{
		Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_search),
		Q:           q,
		Filter:      &mtproto.PlumaMusicFilter{Constructor: u.c.Constructor(filter)},
		Offset:      offset,
		Limit:       limit,
	})
	if err != nil {
		return nil, err
	}
	r, ok := o.(interface {
		To_PlumaMusic_Items() *mtproto.PlumaMusic_Items
	})
	if !ok {
		return nil, fmt.Errorf("plumaMusic.search returned %T", o)
	}
	return r.To_PlumaMusic_Items(), nil
}

// TestMusicSearch: with or without the engine a search finds what the
// registry knows, in whatever script it is typed, by pages, what the user
// saved first; what nobody knows is MUSIC_UNAVAILABLE without the engine
// (task 136).
func TestMusicSearch(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := loginMusic(ctx, t, phones[0], "Alice", 0, true)
	// Words nothing else on the stand has.
	word := "Щука" + randomWord()
	var ids []int64
	for i, title := range []string{word + " плывёт", word + " плывёт дальше", "Вторая " + word} {
		key := musicquery.SearchKey("Хор " + title)
		id, err := strconv.ParseInt(stackSQL(t, fmt.Sprintf(
			"INSERT INTO music_tracks (title, performer, duration, identity_key, key_hash, search_key, created_at, updated_at)"+
				" VALUES ('%s', 'Хор', %d, '%s', UNHEX(SHA2('%s', 256)), '%s', 1, 1); SELECT LAST_INSERT_ID()", title, 200+i, key, key, key)), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if _, err := alice.c.Invoke(ctx, &mtproto.TLPlumaMusicSaveToLibrary{
		Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_saveToLibrary),
		Item:        mtproto.MakeTLInputPlumaMusicTrack(&mtproto.InputPlumaMusicItem{Id: ids[2]}).To_InputPlumaMusicItem(),
	}); err != nil {
		t.Fatalf("plumaMusic.saveToLibrary: %v", err)
	}

	latin := musicquery.ToLatin(strings.ToLower(word))
	for _, q := range []string{word, latin} {
		r, err := searchMusic(ctx, alice, q, mtproto.Predicate_plumaMusicFilterTracks, "", 2)
		if err != nil {
			t.Fatalf("plumaMusic.search %q: %v", q, err)
		}
		if r.GetCount() < 3 || len(r.GetTracks()) != 2 || r.GetTracks()[0].GetId() != ids[2] || r.GetNextOffset() == nil {
			t.Fatalf("%q: %v", q, r)
		}
		next, err := searchMusic(ctx, alice, q, mtproto.Predicate_plumaMusicFilterTracks, r.GetNextOffset().GetValue(), 100)
		if err != nil {
			t.Fatalf("the next page of %q: %v", q, err)
		}
		found := map[int64]int{}
		for _, x := range slices.Concat(r.GetTracks(), next.GetTracks()) {
			found[x.GetId()]++
		}
		for _, id := range ids {
			if found[id] != 1 {
				t.Errorf("%q: the track %d is found %d times", q, id, found[id])
			}
		}
	}
	if _, err := searchMusic(ctx, alice, word, mtproto.Predicate_plumaMusicFilterAll, "x", 10); !mtclient.IsRPCError(err, "OFFSET_INVALID") {
		t.Errorf("a broken offset: %v", err)
	}
	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		if _, err := searchMusic(ctx, alice, "zzz"+randomWord(), mtproto.Predicate_plumaMusicFilterAll, "", 10); !mtclient.IsRPCError(err, "MUSIC_UNAVAILABLE") {
			t.Errorf("a search nobody knows an answer to, without the engine: %v", err)
		}
	}
}

// randomWord is a word no other test has, of letters that are read alike
// in both scripts: a digit would make another word of it.
func randomWord() string {
	const alphabet = "bdgklmnprvzaou"
	var b strings.Builder
	for n := uint64(randomID()); n > 0; n /= uint64(len(alphabet)) {
		b.WriteByte(alphabet[n%uint64(len(alphabet))])
	}
	return b.String()
}

// TestMusicSearchEngine: the searches the engine alone answered badly on the
// stand (music-prototype eval: another script, another keyboard layout, an
// album) find what was meant among the first three; the item found opens and
// carries nothing with an address. It needs the engine and the internet.
func TestMusicSearchEngine(t *testing.T) {
	if os.Getenv("PLUMA_E2E_MUSIC_ENGINE") == "" {
		t.Skip("needs the music engine: E2E_MUSIC_ENGINE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := loginMusic(ctx, t, phones[0], "Alice", 0, true)
	is := func(got, want string) bool {
		return strings.Contains(" "+musicquery.SearchKey(got)+" ", " "+musicquery.SearchKey(want)+" ")
	}
	for _, c := range []struct{ q, filter, performer, title string }{
		{"Кино Группа крови", mtproto.Predicate_plumaMusicFilterTracks, "Кино", "Группа крови"},
		{"kino gruppa krovi", mtproto.Predicate_plumaMusicFilterTracks, "Кино", "Группа крови"},
		{"zemfira iskala", mtproto.Predicate_plumaMusicFilterTracks, "Земфира", "Искала"},
		{"rbyj uheggf rhjdb", mtproto.Predicate_plumaMusicFilterTracks, "Кино", "Группа крови"},
		{"Queen Bohemian Rhapsody", mtproto.Predicate_plumaMusicFilterTracks, "Queen", "Bohemian Rhapsody"},
		{"radiohead ok computer", mtproto.Predicate_plumaMusicFilterAlbums, "Radiohead", "OK Computer"},
		{"сплин гранатовый альбом", mtproto.Predicate_plumaMusicFilterAlbums, "Сплин", "Гранатовый альбом"},
	} {
		r, err := searchMusic(ctx, alice, c.q, c.filter, "", 3)
		if err != nil {
			t.Errorf("%q: %v", c.q, err)
			continue
		}
		var names []string
		hit := false
		for _, x := range r.GetTracks() {
			names = append(names, x.GetPerformer()+" — "+x.GetTitle())
			hit = hit || is(x.GetPerformer(), c.performer) && is(x.GetTitle(), c.title)
		}
		for _, x := range r.GetAlbums() {
			names = append(names, x.GetPerformer()+" — "+x.GetTitle())
			hit = hit || is(x.GetPerformer(), c.performer) && is(x.GetTitle(), c.title)
		}
		if !hit {
			t.Errorf("%q: the first three are %q", c.q, names)
		}
		if strings.Contains(r.String(), "http") {
			t.Errorf("%q: an address in the answer: %v", c.q, r)
		}
		if len(r.GetAlbums()) > 0 {
			if _, err := alice.c.Invoke(ctx, &mtproto.TLPlumaMusicGetAlbum{
				Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_getAlbum), Id: r.GetAlbums()[0].GetId(),
			}); err != nil {
				t.Errorf("%q: the album found does not open: %v", c.q, err)
			}
		}
	}
}

// TestMusicHistoryOfPlayback: a track that was heard is in the history of
// the listener, one that was only started is not (ADR 0077 §9). The tracks
// are short, so that half of one is a few seconds.
func TestMusicHistoryOfPlayback(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := loginMusic(ctx, t, phones[0], "Alice", 0, true)
	heard := seedTrack(t, "E2E Band", fmt.Sprintf("Heard %d", randomID()&0xffffff), 10)
	skipped := seedTrack(t, "E2E Band", fmt.Sprintf("Skipped %d", randomID()&0xffffff), 10)
	report := func(id int64, state string) {
		t.Helper()
		if _, err := alice.c.Invoke(ctx, &mtproto.TLPlumaMusicReportPlayback{
			Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_reportPlayback),
			Id:          id,
			State:       &mtproto.PlumaMusicPlaybackState{Constructor: alice.c.Constructor(state)},
		}); err != nil {
			t.Fatalf("plumaMusic.reportPlayback: %v", err)
		}
	}
	report(heard, mtproto.Predicate_plumaMusicPlaybackPlaying)
	sleepCtx(ctx, t, 6*time.Second)
	report(skipped, mtproto.Predicate_plumaMusicPlaybackPlaying)
	sleepCtx(ctx, t, time.Second)
	report(skipped, mtproto.Predicate_plumaMusicPlaybackStopped)
	o, err := alice.c.Invoke(ctx, &mtproto.TLPlumaMusicGetHistory{
		Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_getHistory), Limit: 10,
	})
	if err != nil {
		t.Fatalf("plumaMusic.getHistory: %v", err)
	}
	r := o.(interface {
		To_PlumaMusic_Items() *mtproto.PlumaMusic_Items
	}).To_PlumaMusic_Items()
	if len(r.GetTracks()) != 1 || r.GetTracks()[0].GetId() != heard {
		t.Errorf("the history: %v, want the track %d alone", r, heard)
	}
}

// TestMusicCopyInMessage: the file of a track sent as a document goes as the
// track, in the cache and out of it, and is not put into the profile (task
// 139).
func TestMusicCopyInMessage(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	alice := loginMusic(ctx, t, phones[0], "Alice", 0, true)
	track := seedTrack(t, "E2E Band", fmt.Sprintf("Copy %d", randomID()&0xffffff), 200)
	document, _ := seedFile(t, track, 4096)
	in := mtproto.MakeTLInputDocument(&mtproto.InputDocument{Id: document, FileReference: []byte{}}).To_InputDocument()
	self := mtproto.MakeTLInputPeerSelf(nil).To_InputPeer()
	send := func(what string) {
		t.Helper()
		m := sendFromMusic(ctx, t, alice, self, &mtproto.InputMedia{
			Constructor:      alice.c.Constructor(mtproto.Predicate_inputMediaDocument),
			Id_INPUTDOCUMENT: in, VideoTimestamp: wrapperspb.Int32(40),
		}, "")
		if m.GetMedia().GetTrack().GetId() != track || m.GetMedia().GetStartTs().GetValue() != 40 || m.GetMedia().GetDocument() != nil {
			t.Errorf("%s: %v", what, m.GetMedia())
		}
	}
	send("a file in the cache")
	if _, err := alice.c.Invoke(ctx, &mtproto.TLAccountSaveMusic{Constructor: alice.c.Constructor(mtproto.Predicate_account_saveMusic), Id: in}); !mtclient.IsRPCError(err, "DOCUMENT_INVALID") {
		t.Errorf("account.saveMusic of the file of a track: %v", err)
	}
	stackSQL(t, fmt.Sprintf("UPDATE music_renditions SET state = 2, ready_track_id = NULL, evicted_at = %d WHERE document_id = %d", time.Now().UnixMilli(), document))
	send("a file that left the cache")
}
