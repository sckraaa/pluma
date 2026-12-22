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

package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/config"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/limits"
	"github.com/teamgram/teamgram-server/app/bff/music/internal/svc"
	sync_client "github.com/teamgram/teamgram-server/app/messenger/sync/client"
	syncpb "github.com/teamgram/teamgram-server/app/messenger/sync/sync"
	user_client "github.com/teamgram/teamgram-server/app/service/biz/user/client"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	musicclient "github.com/teamgram/teamgram-server/app/service/music/client"
	"github.com/teamgram/teamgram-server/pkg/listening"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"
	"github.com/teamgram/teamgram-server/pkg/musicswitch"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"google.golang.org/protobuf/proto"
)

// The people of the tests. Alice listens; Bob has her in his contacts, Dave
// and Erin have a chat with her, Carol is a stranger, robot is a bot.
const (
	alice int64 = iota + 1
	bob
	carol
	dave
	erin
	robot
)

// world is biz user and sync as bff sees them.
type world struct {
	user_client.UserClient
	sync_client.SyncClient

	rules    []*mtproto.PrivacyRule // of PLUMA_LISTENING of Alice
	ghost    bool                   // Alice is the support ghost
	watchers []int64
	blocks   map[[2]int64]bool // who blocked whom
	failPush map[int64]bool
	failWho  error // of the reading of users
	pushed   []string
}

func (w *world) UserGetStatusWatchers(context.Context, *userpb.TLUserGetStatusWatchers) (*userpb.Vector_Long, error) {
	return &userpb.Vector_Long{Datas: w.watchers}, nil
}

func (w *world) UserGetMutableUsers(_ context.Context, in *userpb.TLUserGetMutableUsers) (*userpb.Vector_ImmutableUser, error) {
	if w.failWho != nil {
		return nil, w.failWho
	}
	out := &userpb.Vector_ImmutableUser{}
	for _, id := range in.Id {
		if id > robot {
			continue
		}
		u := &mtproto.ImmutableUser{User: mtproto.MakeTLUserData(&mtproto.UserData{Id: id, UserType: userpb.UserTypeRegular}).To_UserData()}
		if id == robot {
			u.User.UserType = userpb.UserTypeBot
			u.User.Bot = mtproto.MakeTLBotData(&mtproto.BotData{Id: id}).To_BotData()
		}
		if id == alice {
			u.User.Ghost = w.ghost
			// The music of her profile is hidden: the two keys are apart.
			u.KeysPrivacyRules = []*mtproto.PrivacyKeyRules{
				{Key: mtproto.SAVED_MUSIC, Rules: []*mtproto.PrivacyRule{mtproto.MakeTLPrivacyValueDisallowAll(nil).To_PrivacyRule()}},
				{Key: mtproto.PLUMA_LISTENING, Rules: w.rules},
			}
		}
		out.Datas = append(out.Datas, mtproto.MakeTLImmutableUser(u).To_ImmutableUser())
	}
	return out, nil
}

func (w *world) UserCheckBlockUserList(_ context.Context, in *userpb.TLUserCheckBlockUserList) (*userpb.Vector_Long, error) {
	out := &userpb.Vector_Long{}
	for _, id := range in.Id {
		if w.blocks[[2]int64{in.UserId, id}] {
			out.Datas = append(out.Datas, id)
		}
	}
	return out, nil
}

func (w *world) UserBlockedByUser(_ context.Context, in *userpb.TLUserBlockedByUser) (*mtproto.Bool, error) {
	return mtproto.ToBool(w.blocks[[2]int64{in.UserId, in.PeerUserId}]), nil
}

func (w *world) SyncPushUpdates(_ context.Context, in *syncpb.TLSyncPushUpdates) (*mtproto.Void, error) {
	if w.failPush[in.UserId] {
		return nil, errors.New("the outbox is down")
	}
	u := in.GetUpdates()
	if u.GetPredicateName() != mtproto.Predicate_updateShort || u.GetUpdate().GetPredicateName() != mtproto.Predicate_updatePlumaUserListening {
		return nil, fmt.Errorf("pushed %s of %s", u.GetPredicateName(), u.GetUpdate().GetPredicateName())
	}
	w.pushed = append(w.pushed, fmt.Sprintf("%d: %s", in.UserId, describe(u.GetUpdate().GetListening())))
	return mtproto.EmptyVoid, nil
}

func describe(l *mtproto.PlumaUserListening) string {
	if l.GetTrack() == nil {
		if l.GetExpires() != 0 {
			return fmt.Sprintf("%d nothing until %d", l.GetUserId(), l.GetExpires())
		}
		return fmt.Sprintf("%d nothing", l.GetUserId())
	}
	return fmt.Sprintf("%d %s", l.GetUserId(), l.GetTrack().GetTitle())
}

// catalog has the tracks 1 and 2 of 300 s.
type catalog struct {
	musicclient.MusicClient
	err error
}

func (c *catalog) PlumaMusicGetTracks(_ context.Context, in *mtproto.TLPlumaMusicGetTracks) (*mtproto.Vector_PlumaMusicTrack, error) {
	if c.err != nil {
		return nil, c.err
	}
	out := &mtproto.Vector_PlumaMusicTrack{}
	for _, id := range in.Id {
		if id == 1 || id == 2 {
			out.Datas = append(out.Datas, track(id))
		}
	}
	return out, nil
}

func track(id int64) *mtproto.PlumaMusicTrack {
	return mtproto.MakeTLPlumaMusicTrack(&mtproto.PlumaMusicTrack{Id: id, Title: fmt.Sprintf("track %d", id), Performer: "P", Duration: 300}).To_PlumaMusicTrack()
}

// plays keeps what the history was given, and fails.
type plays struct{ got []musiclibrary.Play }

func (p *plays) RecordPlay(_ context.Context, play musiclibrary.Play) (bool, error) {
	p.got = append(p.got, play)
	return false, errors.New("the history is down")
}

type stand struct {
	t *testing.T
	*world
	catalog *catalog
	plays   *plays
	svcCtx  *svc.ServiceContext
	worker  *ListeningWorker
	// skew is how far the worker's clock is ahead: a test does not wait.
	skew time.Duration
}

func newStand(t *testing.T) *stand {
	t.Helper()
	mr := miniredis.RunT(t)
	conf := kv.KvConf{cache.NodeConf{
		RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType, DisableIdentity: true},
		Weight:    100,
	}}
	store, err := listening.NewStore(conf)
	if err != nil {
		t.Fatal(err)
	}
	s := &stand{
		t: t,
		world: &world{
			rules:    []*mtproto.PrivacyRule{mtproto.MakeTLPrivacyValueAllowAll(nil).To_PrivacyRule()},
			watchers: []int64{bob, dave, erin, robot},
			blocks:   map[[2]int64]bool{},
			failPush: map[int64]bool{},
		},
		catalog: &catalog{},
		plays:   &plays{},
	}
	s.svcCtx = &svc.ServiceContext{Config: config.Config{Section: musicswitch.Everyone()}, Music: s.catalog, Users: s.world, Sync: s.world, Listening: store, Plays: s.plays, Limits: limits.New(kv.NewStore(conf))}
	s.worker = &ListeningWorker{svcCtx: s.svcCtx}
	return s
}

func (s *stand) as(user int64) *MusicCore {
	ctx := context.Background()
	return &MusicCore{ctx: ctx, svcCtx: s.svcCtx, Logger: logx.WithContext(ctx),
		MD: &metadata.RpcMetadata{UserId: user, PermAuthKeyId: user * 100, IsBot: user == robot}}
}

func (s *stand) report(id int64, state *mtproto.PlumaMusicPlaybackState) error {
	r, err := s.as(alice).PlumaMusicReportPlayback(&mtproto.TLPlumaMusicReportPlayback{Id: id, State: state})
	if err == nil && !mtproto.FromBool(r) {
		s.t.Errorf("reportPlayback answered %v", r)
	}
	return err
}

// played has Alice playing the track 1 for long enough to be seen.
func (s *stand) played(ago time.Duration) {
	s.t.Helper()
	data, err := proto.Marshal(track(1))
	if err != nil {
		s.t.Fatal(err)
	}
	if _, err = s.svcCtx.Listening.Report(context.Background(), listening.Report{
		UserId: alice, Device: alice * 100, What: listening.Playing, TrackId: 1, Duration: 300, Track: data,
	}, time.Now().Add(-ago)); err != nil {
		s.t.Fatal(err)
	}
}

// work is a pass of the worker after d and returns what it pushed.
func (s *stand) work(d time.Duration) string {
	s.skew += d
	s.pushed = nil
	s.worker.pass(context.Background(), func() time.Time { return time.Now().Add(s.skew) })
	slices.Sort(s.pushed)
	return strings.Join(s.pushed, ", ")
}

func (s *stand) want(what, got, want string) {
	s.t.Helper()
	if got != want {
		s.t.Errorf("%s: %q, want %q", what, got, want)
	}
}

// asks is what getListening tells user of ids.
func (s *stand) asks(user int64, ids ...int64) string {
	s.t.Helper()
	in := &mtproto.TLPlumaMusicGetListening{}
	for _, id := range ids {
		in.Id = append(in.Id, mtproto.MakeTLInputUser(&mtproto.InputUser{UserId: id}).To_InputUser())
	}
	r, err := s.as(user).PlumaMusicGetListening(in)
	if err != nil {
		s.t.Fatalf("getListening: %v", err)
	}
	var out []string
	for _, l := range r.GetDatas() {
		out = append(out, describe(l))
	}
	return strings.Join(out, ", ")
}

func (s *stand) setRules(rules ...*mtproto.PrivacyRule) {
	s.t.Helper()
	s.rules = rules
	if err := s.svcCtx.Listening.RuleChanged(context.Background(), alice, time.Now().Add(s.skew)); err != nil {
		s.t.Fatal(err)
	}
}

var (
	playing = mtproto.MakeTLPlumaMusicPlaybackPlaying(nil).To_PlumaMusicPlaybackState()
	paused  = mtproto.MakeTLPlumaMusicPlaybackPaused(nil).To_PlumaMusicPlaybackState()
	stopped = mtproto.MakeTLPlumaMusicPlaybackStopped(nil).To_PlumaMusicPlaybackState()
)

// A start, five seconds and a stop, through the handler and the worker: the
// people who see Alice's status are told, a bot and a stranger are not.
func TestListeningIsTold(t *testing.T) {
	s := newStand(t)
	if err := s.report(1, playing); err != nil {
		t.Fatal(err)
	}
	s.want("at once", s.work(0), "")
	s.want("after 5 s", s.work(listening.First+time.Second), "2: 1 track 1, 4: 1 track 1, 5: 1 track 1")
	s.want("again", s.work(time.Second), "")
	if err := s.report(1, stopped); err != nil {
		t.Fatal(err)
	}
	s.want("after the stop", s.work(listening.PushEvery), "2: 1 nothing, 4: 1 nothing, 5: 1 nothing")
	s.want("later", s.work(time.Minute), "")
}

// Every report goes to the history with the start and the heard time of the
// play; the play a new track ends is written too. A history that fails does
// not fail the report.
func TestReportsGoToTheHistory(t *testing.T) {
	s := newStand(t)
	s.played(40 * time.Second)
	for _, r := range []struct {
		id    int64
		state *mtproto.PlumaMusicPlaybackState
	}{{1, playing}, {2, playing}, {2, paused}, {2, stopped}} {
		if err := s.report(r.id, r.state); err != nil {
			t.Fatal(err)
		}
	}
	got := s.plays.got
	if len(got) != 5 {
		t.Fatalf("the history was given %v", got)
	}
	for i, p := range got {
		want, heard := int64(1), 40*time.Second
		if i >= 2 {
			want, heard = 2, 0
		}
		first := got[0].StartedAt
		if i >= 2 {
			first = got[2].StartedAt
		}
		if p.UserID != alice || p.TrackID != want || !p.StartedAt.Equal(first) || p.Played < heard || p.Played > heard+10*time.Second {
			t.Errorf("report %d: %+v, want track %d heard about %v since %v", i, p, want, heard, first)
		}
	}
	if d := got[2].StartedAt.Sub(got[0].StartedAt); d < 40*time.Second {
		t.Errorf("the second play began %v after the first", d)
	}
}

func TestReportRefused(t *testing.T) {
	s := newStand(t)
	for _, c := range []struct {
		name  string
		id    int64
		state *mtproto.PlumaMusicPlaybackState
		want  error
	}{
		{"no track", 0, playing, mtproto.ErrMusicTrackInvalid},
		{"a track the registry has not", 77, playing, mtproto.ErrMusicTrackInvalid},
		{"no state", 1, nil, mtproto.ErrInputRequestInvalid},
	} {
		if err := s.report(c.id, c.state); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := s.as(robot).PlumaMusicReportPlayback(&mtproto.TLPlumaMusicReportPlayback{Id: 1, State: playing}); !errors.Is(err, mtproto.ErrBotMethodInvalid) {
		t.Errorf("a bot: %v", err)
	}

	s.catalog.err = mtproto.ErrMusicUnavailable
	err := s.report(1, playing)
	if !errors.Is(err, mtproto.ErrMusicUnavailable) {
		t.Errorf("without the music service: %v", err)
	}
	s.catalog.err, err = nil, nil
	for i := 0; i < 20 && err == nil; i++ {
		err = s.report(1, playing)
	}
	if got := fmt.Sprint(err); !strings.Contains(got, "FLOOD_WAIT_5") {
		t.Errorf("past the limit: %v, want FLOOD_WAIT_5", err)
	}
	// The music service is not needed to stop, nor does the limit apply.
	s.catalog.err = mtproto.ErrMusicUnavailable
	for _, st := range []*mtproto.PlumaMusicPlaybackState{paused, stopped} {
		if err = s.report(1, st); err != nil {
			t.Errorf("%s: %v", st.GetPredicateName(), err)
		}
	}
	s.want("after the stop", s.work(time.Minute), "")
}

// getListening answers one entry for each user. A stranger sees the track by
// default, though she is told of nothing on her own, but for the end.
func TestGetListening(t *testing.T) {
	s := newStand(t)
	s.want("before", s.asks(carol, alice), "1 nothing")
	s.played(20 * time.Second)
	s.want("a stranger", s.asks(carol, bob, alice, 99, alice), "2 nothing, 1 track 1, 99 nothing")
	s.want("herself", s.asks(alice, alice), "1 track 1")
	s.want("the push", s.work(0), "2: 1 track 1, 4: 1 track 1, 5: 1 track 1")

	s.ghost = true
	s.want("the support ghost", s.asks(carol, alice), "1 nothing")
	s.ghost = false

	s.setRules(mtproto.MakeTLPrivacyValueDisallowAll(nil).To_PrivacyRule())
	s.want("hidden", s.asks(carol, alice), "1 nothing")
	s.want("the hidden from", s.work(0), "2: 1 nothing, 3: 1 nothing, 4: 1 nothing, 5: 1 nothing")

	if _, err := s.as(robot).PlumaMusicGetListening(&mtproto.TLPlumaMusicGetListening{}); !errors.Is(err, mtproto.ErrBotMethodInvalid) {
		t.Errorf("a bot: %v", err)
	}
	if _, err := s.as(carol).PlumaMusicGetListening(&mtproto.TLPlumaMusicGetListening{Id: make([]*mtproto.InputUser, maxListening+1)}); !errors.Is(err, mtproto.ErrLimitInvalid) {
		t.Errorf("too many users: %v", err)
	}
	s.failWho = errors.New("biz is down")
	if _, err := s.as(dave).PlumaMusicGetListening(&mtproto.TLPlumaMusicGetListening{Id: []*mtproto.InputUser{
		mtproto.MakeTLInputUser(&mtproto.InputUser{UserId: alice}).To_InputUser(),
	}}); err == nil {
		t.Error("no error when who may see it is unknown")
	}
	s.failWho = nil
	var err error
	for i := 0; i < 40 && err == nil; i++ {
		_, err = s.as(erin).PlumaMusicGetListening(&mtproto.TLPlumaMusicGetListening{})
	}
	if !strings.Contains(fmt.Sprint(err), "FLOOD_WAIT_") {
		t.Errorf("past the limit: %v", err)
	}
}

// While the section is on for some users only (ADR 0077 §11), the others are
// neither pushed nor given what one of them listens to.
func TestListeningOfTheSectionForSome(t *testing.T) {
	s := newStand(t)
	s.svcCtx.Config.Section = musicswitch.Users(alice, bob)
	s.played(20 * time.Second)
	s.want("the push", s.work(0), "2: 1 track 1")
	s.want("on for bob", s.asks(bob, alice), "1 track 1")
	s.want("off for dave", s.asks(dave, alice), "1 nothing")
}

// A rule with exceptions, and one that changes while the track is seen:
// whoever may not see it any more is told at once that there is none, those
// who still may are told nothing.
func TestListeningRules(t *testing.T) {
	s := newStand(t)
	s.rules = []*mtproto.PrivacyRule{
		mtproto.MakeTLPrivacyValueDisallowUsers(&mtproto.PrivacyRule{Users: []int64{dave}}).To_PrivacyRule(),
		mtproto.MakeTLPrivacyValueAllowAll(nil).To_PrivacyRule(),
	}
	s.played(20 * time.Second)
	s.want("everybody but Dave", s.work(0), "2: 1 track 1, 5: 1 track 1")
	s.want("Dave asks", s.asks(dave, alice), "1 nothing")
	s.want("Carol asks", s.asks(carol, alice), "1 track 1")

	s.setRules(
		mtproto.MakeTLPrivacyValueAllowUsers(&mtproto.PrivacyRule{Users: []int64{bob}}).To_PrivacyRule(),
		mtproto.MakeTLPrivacyValueDisallowAll(nil).To_PrivacyRule())
	s.want("nobody but Bob", s.work(0), "3: 1 nothing, 5: 1 nothing")
	s.want("Bob asks", s.asks(bob, alice), "1 track 1")
	s.want("Carol asks again", s.asks(carol, alice), "1 nothing")
	if err := s.report(1, stopped); err != nil {
		t.Fatal(err)
	}
	s.want("the stop", s.work(listening.PushEvery), "2: 1 nothing")
}

func TestListeningBlocks(t *testing.T) {
	s := newStand(t)
	s.blocks[[2]int64{alice, bob}] = true
	s.blocks[[2]int64{dave, alice}] = true
	s.blocks[[2]int64{carol, alice}] = true
	s.played(20 * time.Second)
	s.want("the push", s.work(0), "5: 1 track 1")
	for _, id := range []int64{bob, carol, dave} {
		s.want(fmt.Sprintf("%d asks", id), s.asks(id, alice), "1 nothing")
	}
	s.blocks[[2]int64{erin, alice}] = true
	if err := s.svcCtx.Listening.RuleChanged(context.Background(), alice, time.Now()); err != nil {
		t.Fatal(err)
	}
	s.want("a block while it is seen", s.work(0), "5: 1 nothing")
}

// A push that fails for one viewer goes to the others and is made again,
// and so is the check of the viewers after a change of the rule.
func TestListeningRetries(t *testing.T) {
	s := newStand(t)
	s.watchers = []int64{bob, dave}
	s.failPush[bob] = true
	s.played(20 * time.Second)
	s.want("the push", s.work(0), "4: 1 track 1")
	delete(s.failPush, bob)
	s.want("too early", s.work(5*time.Second), "")
	s.want("again", s.work(5*time.Second), "2: 1 track 1, 4: 1 track 1")

	s.failPush[dave] = true
	s.setRules(mtproto.MakeTLPrivacyValueDisallowAll(nil).To_PrivacyRule())
	s.want("the change", s.work(0), "2: 1 nothing")
	delete(s.failPush, dave)
	s.want("the change again", s.work(10*time.Second), "4: 1 nothing")
}

// The worker runs by itself and stops when told.
func TestListeningWorker(t *testing.T) {
	s := newStand(t)
	s.watchers = []int64{bob}
	s.played(20 * time.Second)
	w := StartListening(s.svcCtx)
	time.Sleep(listeningTick + listeningTick/2)
	w.Stop()
	s.want("told by the worker", strings.Join(s.pushed, ", "), "2: 1 track 1")
}
