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

//go:build integration

package core

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
	"github.com/teamgram/teamgram-server/app/service/music/internal/home"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/svc"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	"google.golang.org/protobuf/proto"
)

// setupHome is setup with the double of the engine and the lists over it.
func setupHome(t *testing.T) (*fixture, *enginetest.Engine) {
	t.Helper()
	f := setup(t)
	e := enginetest.New()
	t.Cleanup(e.Close)
	c := engine.Config{URL: e.Server.URL, User: "pluma", Password: "0123456789abcdef0123456789abcdef", Slots: 4, Queue: 16, Timeout: 5 * time.Second}
	e.User, e.Password = c.User, c.Password
	client, err := engine.New(c)
	f.must(err)
	reg := registry.New(f.db, client, noPhotos{})
	lists, err := home.New(home.Charts{World: "us"}, reg, f.svc.Library, client)
	f.must(err)
	f.svc = &svc.ServiceContext{Engine: client, Registry: reg, Library: f.svc.Library, Home: lists}
	return f, e
}

func numbered(n int) []engine.Song {
	out := make([]engine.Song, 0, n)
	for i := range n {
		out = append(out, engine.Song{ID: fmt.Sprintf("n%d", i), Title: fmt.Sprintf("Song %d", i), Artist: fmt.Sprintf("Act %d", i), Duration: 200})
	}
	return out
}

// TestHomeAndCharts: the job fills the charts, the methods answer them by
// pages and hashes, and go on when the engine has stopped.
func TestHomeAndCharts(t *testing.T) {
	f, e := setupHome(t)
	const alice = 101
	e.Charts["kz"] = numbered(50)
	e.Charts["us"] = numbered(3)
	me := f.as(alice)

	// Before the job has run there is nothing to show, and no error.
	r, err := me.PlumaMusicGetHome(&mtproto.TLPlumaMusicGetHome{})
	f.must(err)
	if r.GetPredicateName() != mtproto.Predicate_plumaMusic_home || len(r.GetSections()) != 0 || r.GetHash() == 0 {
		t.Errorf("an empty home: %v", r)
	}
	cis := mtproto.MakeTLPlumaMusicChartCis(nil).To_PlumaMusicChart()
	c, err := me.PlumaMusicGetChart(&mtproto.TLPlumaMusicGetChart{Chart: cis})
	f.must(err)
	if c.GetCount() != 0 || len(c.GetTracks()) != 0 || c.GetNextOffset() != nil {
		t.Errorf("a chart not made yet: %v", c)
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.svc.Home.Run(ctx)
	}()
	defer func() {
		stop()
		<-done
	}()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		w, err := me.PlumaMusicGetChart(&mtproto.TLPlumaMusicGetChart{Chart: mtproto.MakeTLPlumaMusicChartWorld(nil).To_PlumaMusicChart()})
		f.must(err)
		if w.GetCount() == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the job made no charts")
		}
	}
	e.Close()

	var titles []string
	offset := ""
	for range 3 {
		c, err = me.PlumaMusicGetChart(&mtproto.TLPlumaMusicGetChart{Chart: cis, Offset: offset, Limit: 20})
		f.must(err)
		if c.GetCount() != 50 {
			t.Errorf("the chart has %d tracks", c.GetCount())
		}
		for _, tr := range c.GetTracks() {
			titles = append(titles, tr.GetTitle())
		}
		offset = c.GetNextOffset().GetValue()
	}
	if len(titles) != 50 || titles[0] != "Song 0" || titles[49] != "Song 49" || offset != "" {
		t.Errorf("the pages of the chart: %v, next %q", titles, offset)
	}
	again, err := me.PlumaMusicGetChart(&mtproto.TLPlumaMusicGetChart{Chart: cis, Offset: "40", Limit: 20, Hash: c.GetHash()})
	if err != nil || again.GetPredicateName() != mtproto.Predicate_plumaMusic_itemsNotModified {
		t.Errorf("the same page again: %v %v", again, err)
	}
	pluma, err := me.PlumaMusicGetChart(&mtproto.TLPlumaMusicGetChart{Chart: mtproto.MakeTLPlumaMusicChartPluma(nil).To_PlumaMusicChart()})
	if err != nil || pluma.GetCount() != 0 {
		t.Errorf("the chart of Pluma without listeners: %v %v", pluma, err)
	}
	for _, bad := range []string{"x", "-1", "0", "9999999999"} {
		if _, err := me.PlumaMusicGetChart(&mtproto.TLPlumaMusicGetChart{Chart: cis, Offset: bad}); !mtproto.StatusErrEqual(err, mtproto.ErrOffsetInvalid) {
			t.Errorf("offset %q: %v", bad, err)
		}
	}
	if _, err := me.PlumaMusicGetChart(&mtproto.TLPlumaMusicGetChart{}); !mtproto.StatusErrEqual(err, mtproto.ErrInputRequestInvalid) {
		t.Errorf("no chart named: %v", err)
	}

	r, err = me.PlumaMusicGetHome(&mtproto.TLPlumaMusicGetHome{})
	f.must(err)
	var kinds []string
	for _, s := range r.GetSections() {
		kinds = append(kinds, s.GetKind())
		if s.GetTitle() != nil {
			t.Errorf("%s has a title of the server", s.GetKind())
		}
	}
	if !slices.Equal(kinds, []string{"chart_cis", "chart_world"}) || len(r.GetSections()[0].GetTracks()) != 12 {
		t.Errorf("the home of a newcomer: %v", kinds)
	}
	same, err := me.PlumaMusicGetHome(&mtproto.TLPlumaMusicGetHome{Hash: r.GetHash()})
	if err != nil || same.GetPredicateName() != mtproto.Predicate_plumaMusic_homeNotModified {
		t.Errorf("the same home again: %v %v", same, err)
	}
	// It is another once something was listened to.
	if ok, err := f.svc.Library.RecordPlay(ctx, musiclibrary.Play{UserID: alice, TrackID: r.GetSections()[0].GetTracks()[0].GetId(), StartedAt: time.Now(), Played: time.Minute}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	r, err = me.PlumaMusicGetHome(&mtproto.TLPlumaMusicGetHome{Hash: r.GetHash()})
	if err != nil || r.GetPredicateName() != mtproto.Predicate_plumaMusic_home || r.GetSections()[0].GetKind() != "recent" {
		t.Errorf("the home after a play: %v %v", r, err)
	}
	// What a client gets is written as TL whole.
	if b, err := proto.Marshal(r); err != nil || len(b) == 0 {
		t.Errorf("the home does not encode: %v", err)
	}
}

func TestRadioAndLyrics(t *testing.T) {
	f, e := setupHome(t)
	const alice, bob = 101, 102
	ids, err := f.svc.Registry.RegisterSongs(context.Background(), []engine.Song{{ID: "s1", Title: "Кукушка", Artist: "Кино", ArtistID: "ar1", Duration: 399}})
	f.must(err)
	tracks, err := f.svc.Registry.Tracks(context.Background(), ids)
	f.must(err)
	artist := tracks[0].ArtistID
	playlist, err := f.svc.Library.CreatePlaylist(context.Background(), alice, "Mine", "", ids)
	f.must(err)
	e.Similar["s1"], e.Similar["ar1"] = numbered(45), numbered(8)
	e.Lyrics["s1"] = &engine.Lyrics{Synced: true, Lines: []engine.LyricsLine{{StartMS: 0, Text: "one"}, {StartMS: 900, Text: "two"}}}
	me := f.as(alice)

	for seed, want := range map[int64]int{ids[0]: 30, -artist: 8, -playlistSeedBase - playlist: 30} {
		r, err := me.PlumaMusicGetRadio(&mtproto.TLPlumaMusicGetRadio{TrackId: seed})
		if err != nil || len(r.GetTracks()) != want || int(r.GetCount()) != want || r.GetHash() == 0 {
			t.Errorf("the radio of %d: %d tracks, %v", seed, len(r.GetTracks()), err)
		}
	}
	for seed, want := range map[int64]error{
		0: mtproto.ErrMusicTrackInvalid, 1 << 60: mtproto.ErrMusicTrackInvalid,
		-1 << 30: mtproto.ErrMusicArtistInvalid, -playlistSeedBase - 1<<30: mtproto.ErrMusicPlaylistInvalid,
	} {
		if _, err := me.PlumaMusicGetRadio(&mtproto.TLPlumaMusicGetRadio{TrackId: seed}); !mtproto.StatusErrEqual(err, want) {
			t.Errorf("the radio of %d: %v, want %v", seed, err, want)
		}
	}
	if _, err := f.as(bob).PlumaMusicGetRadio(&mtproto.TLPlumaMusicGetRadio{TrackId: -playlistSeedBase - playlist}); !mtproto.StatusErrEqual(err, mtproto.ErrMusicPlaylistInvalid) {
		t.Errorf("the radio of another's playlist: %v", err)
	}

	l, err := me.PlumaMusicGetLyrics(&mtproto.TLPlumaMusicGetLyrics{TrackId: ids[0]})
	if err != nil || !l.GetSynced() || len(l.GetLines()) != 2 || l.GetLines()[0].GetTimeMs() == nil || l.GetLines()[1].GetTimeMs().GetValue() != 900 {
		t.Errorf("synced lyrics: %v %v", l, err)
	}
	other, err := me.PlumaMusicGetRadio(&mtproto.TLPlumaMusicGetRadio{TrackId: ids[0], Limit: 1})
	f.must(err)
	l, err = me.PlumaMusicGetLyrics(&mtproto.TLPlumaMusicGetLyrics{TrackId: other.GetTracks()[0].GetId()})
	if err != nil || l.GetPredicateName() != mtproto.Predicate_plumaMusic_lyrics || l.GetSynced() || len(l.GetLines()) != 0 {
		t.Errorf("no lyrics: %v %v", l, err)
	}
	for _, id := range []int64{0, -1, 1 << 60} {
		if _, err := me.PlumaMusicGetLyrics(&mtproto.TLPlumaMusicGetLyrics{TrackId: id}); !mtproto.StatusErrEqual(err, mtproto.ErrMusicTrackInvalid) {
			t.Errorf("the lyrics of %d: %v", id, err)
		}
	}
	got, err := me.PlumaMusicGetTracks(&mtproto.TLPlumaMusicGetTracks{Id: ids})
	if err != nil || !got.GetDatas()[0].GetHasLyrics() {
		t.Errorf("the track does not say it has lyrics: %v %v", got, err)
	}

	e.Close()
	if _, err := me.PlumaMusicGetRadio(&mtproto.TLPlumaMusicGetRadio{TrackId: ids[0]}); !mtproto.StatusErrEqual(err, mtproto.ErrMusicUnavailable) {
		t.Errorf("the radio with the engine stopped: %v", err)
	}
	if l, err = me.PlumaMusicGetLyrics(&mtproto.TLPlumaMusicGetLyrics{TrackId: ids[0]}); err != nil || len(l.GetLines()) != 2 {
		t.Errorf("known lyrics with the engine stopped: %v %v", l, err)
	}
}
