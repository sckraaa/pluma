package listening

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

func newTestStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	// miniredis does not implement CLIENT SETINFO; DisableIdentity keeps the failing
	// connect-time command from tripping the go-zero redis breaker.
	mr := miniredis.RunT(t)
	s, err := NewStore(kv.KvConf{cache.NodeConf{
		RedisConf: redis.RedisConf{Host: mr.Addr(), Type: redis.NodeType, DisableIdentity: true},
		Weight:    100,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return s, mr
}

// clock0 is the start of every scenario.
var clock0 = time.Unix(1_800_000_000, 0)

// player is a user with its devices and a worker, run second by second on a
// clock of its own. log is what the viewers were told: "12 track 1 until 95"
// or "42 nothing", in seconds of the scenario.
type player struct {
	t    *testing.T
	s    *Store
	id   int64
	now  int
	dead bool // the worker makes no push it is given
	log  []string
	// rechecks are the moments the worker was asked to check the viewers.
	rechecks []int
}

func (p *player) at() time.Time { return clock0.Add(time.Duration(p.now) * time.Second) }

func sec(t time.Time) int { return int(t.Sub(clock0) / time.Second) }

// work is one pass of the worker.
func (p *player) work() {
	p.t.Helper()
	ctx := context.Background()
	due, err := p.s.Timers(ctx, p.at(), 1000)
	if err != nil {
		p.t.Fatal(err)
	}
	if !slices.Contains(due, p.id) {
		return
	}
	d, err := p.s.Tick(ctx, p.id, p.at())
	if err != nil {
		p.t.Fatal(err)
	}
	if d.Push != 0 && !p.dead {
		if d.State.Listening() {
			p.log = append(p.log, fmt.Sprintf("%d track %s until %d", p.now, d.State.Track, sec(d.State.Until)))
		} else {
			p.log = append(p.log, fmt.Sprintf("%d nothing", p.now))
		}
		if err := p.s.Ack(ctx, p.id, d, p.at()); err != nil {
			p.t.Fatal(err)
		}
	}
	if d.Recheck != 0 && !p.dead {
		p.rechecks = append(p.rechecks, p.now)
		if err := p.s.Rechecked(ctx, p.id, d.Recheck, p.at()); err != nil {
			p.t.Fatal(err)
		}
	}
}

// until runs the worker to the second at.
func (p *player) until(at int) {
	p.t.Helper()
	for ; p.now < at; p.now++ {
		p.work()
	}
}

// report returns the plays the report tells of: "track 1 from 0 heard 60",
// in seconds of the scenario.
func (p *player) report(dev int64, what What, track int64, dur, pos int32) string {
	p.t.Helper()
	r := Report{UserId: p.id, Device: dev, What: what}
	if what == Playing {
		r.TrackId, r.Duration, r.Position, r.Track = track, dur, pos, []byte(fmt.Sprint(track))
	}
	plays, err := p.s.Report(context.Background(), r, p.at())
	if err != nil {
		p.t.Fatal(err)
	}
	var out []string
	for _, l := range plays {
		out = append(out, fmt.Sprintf("track %d from %d heard %d", l.TrackId, sec(l.StartedAt), l.Heard/time.Second))
	}
	return strings.Join(out, ", ")
}

// wantPlays checks what report returned.
func (p *player) wantPlays(got, want string) {
	p.t.Helper()
	if got != want {
		p.t.Errorf("at %d s the plays: %q, want %q", p.now, got, want)
	}
}

// seen is what somebody who asks now sees.
func (p *player) seen() string {
	p.t.Helper()
	v, err := p.s.Visible(context.Background(), []int64{p.id + 1, p.id}, p.at())
	if err != nil {
		p.t.Fatal(err)
	}
	if len(v) != 2 || v[0].Listening() {
		p.t.Fatalf("states %+v", v)
	}
	if !v[1].Listening() {
		return "nothing"
	}
	return fmt.Sprintf("track %s until %d", v[1].Track, sec(v[1].Until))
}

func (p *player) wantSeen(want string) {
	p.t.Helper()
	if got := p.seen(); got != want {
		p.t.Errorf("at %d s asked: %q, want %q", p.now, got, want)
	}
}

func (p *player) wantLog(want ...string) {
	p.t.Helper()
	if !slices.Equal(p.log, want) {
		p.t.Errorf("the viewers were told\n  %s\nwant\n  %s", strings.Join(p.log, "\n  "), strings.Join(want, "\n  "))
	}
}

const phone, desktop = 1, 2

// The scenarios of a player, run on miniredis here and on the real Redis by
// the integration test.
var scenarios = map[string]func(p *player){
	"the first push comes after 5 s of play": func(p *player) {
		p.wantPlays(p.report(phone, Playing, 1, 300, 0), "track 1 from 0 heard 0")
		p.until(4)
		p.wantSeen("nothing")
		p.until(5)
		p.wantSeen("track 1 until 90")
		p.until(20)
		p.wantLog("5 track 1 until 90")
	},
	"a track stopped before 5 s is seen by nobody": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(4)
		p.report(phone, Stopped, 1, 0, 0)
		p.until(120)
		p.wantLog()
	},
	"a pause before 5 s starts the 5 s again": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(3)
		p.report(phone, Paused, 1, 0, 0)
		p.until(10)
		p.report(phone, Playing, 1, 300, 3)
		p.until(14)
		p.wantSeen("nothing")
		p.until(20)
		p.wantLog("15 track 1 until 100")
	},
	"every heartbeat extends the state": func(p *player) {
		p.report(phone, Playing, 1, 600, 0)
		for at := 60; at <= 180; at += 60 {
			p.until(at)
			p.wantPlays(p.report(phone, Playing, 1, 600, int32(at)), fmt.Sprintf("track 1 from 0 heard %d", at))
		}
		p.until(200)
		p.wantLog("5 track 1 until 90", "60 track 1 until 150", "120 track 1 until 210", "180 track 1 until 270")
	},
	"an early heartbeat extends it when the told time runs low": func(p *player) {
		p.report(phone, Playing, 1, 600, 0)
		p.until(30)
		p.report(phone, Playing, 1, 600, 30)
		p.until(60)
		p.wantLog("5 track 1 until 90", "46 track 1 until 120")
	},
	"a player that went silent": func(p *player) {
		p.report(phone, Playing, 1, 600, 0)
		p.until(89)
		p.wantSeen("track 1 until 90")
		p.until(90)
		p.wantSeen("nothing")
		p.until(200)
		p.wantLog("5 track 1 until 90", "90 nothing")
	},
	"the end of the track": func(p *player) {
		p.report(phone, Playing, 1, 40, 0)
		p.until(100)
		p.wantLog("5 track 1 until 45", "45 nothing")
	},
	"the next track follows without a gap": func(p *player) {
		p.report(phone, Playing, 1, 40, 0)
		p.until(42)
		p.wantPlays(p.report(phone, Playing, 2, 300, 0), "track 1 from 0 heard 42, track 2 from 42 heard 0")
		p.wantSeen("track 2 until 132")
		p.until(60)
		p.wantLog("5 track 1 until 45", "42 track 2 until 132")
	},
	"a stop": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(20)
		p.report(phone, Stopped, 1, 0, 0)
		p.wantSeen("nothing")
		p.until(200)
		p.wantLog("5 track 1 until 90", "20 nothing")
	},
	"a push in 10 s at most, the last state wins": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(6)
		p.report(phone, Playing, 2, 300, 0)
		p.until(8)
		p.report(phone, Playing, 3, 300, 0)
		p.until(9)
		p.wantSeen("track 3 until 98")
		p.until(16)
		p.report(phone, Stopped, 3, 0, 0)
		p.wantSeen("nothing")
		p.until(18)
		p.report(phone, Playing, 4, 300, 0)
		p.until(40)
		p.wantLog("5 track 1 until 90", "15 track 3 until 98", "25 track 4 until 108")
	},
	"a pause of 30 s": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(20)
		p.report(phone, Paused, 1, 0, 20)
		p.until(35)
		p.report(phone, Paused, 1, 0, 20) // a repeated one does not prolong it
		p.until(49)
		p.wantSeen("track 1 until 50")
		p.until(50)
		p.wantSeen("nothing")
		p.until(200)
		p.wantLog("5 track 1 until 90", "50 nothing")
	},
	"a pause shorter than 30 s": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(20)
		p.report(phone, Paused, 1, 0, 20)
		p.until(45)
		p.wantPlays(p.report(phone, Playing, 1, 300, 20), "track 1 from 0 heard 20")
		p.until(60)
		p.wantLog("5 track 1 until 90", "46 track 1 until 135")
	},
	"the state belongs to the device that plays": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(20)
		p.report(desktop, Playing, 2, 300, 0)
		p.until(21)
		p.report(phone, Paused, 1, 0, 20)
		p.until(22)
		p.report(phone, Stopped, 1, 0, 20)
		p.until(60)
		p.wantSeen("track 2 until 110")
		p.report(desktop, Stopped, 2, 0, 40)
		p.until(100)
		p.wantLog("5 track 1 until 90", "20 track 2 until 110", "60 nothing")
	},
	"the same track again is another play": func(p *player) {
		p.report(phone, Playing, 1, 100, 0)
		p.until(60)
		p.wantPlays(p.report(phone, Playing, 1, 100, 60), "track 1 from 0 heard 60")
		p.until(100)
		p.wantPlays(p.report(phone, Playing, 1, 100, 0), "track 1 from 0 heard 100, track 1 from 100 heard 0")
		p.until(110)
		p.wantPlays(p.report(phone, Playing, 1, 100, 2), "track 1 from 100 heard 10") // a seek back
	},
	"what is heard is neither the pauses nor the skipped parts": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(20)
		p.wantPlays(p.report(phone, Paused, 1, 0, 0), "track 1 from 0 heard 20")
		p.until(25)
		p.wantPlays(p.report(phone, Paused, 1, 0, 0), "track 1 from 0 heard 20")
		// The viewers saw the pause end; it is still the same play.
		p.until(900)
		p.wantSeen("nothing")
		p.wantPlays(p.report(phone, Playing, 1, 300, 20), "track 1 from 0 heard 20")
		p.until(905)
		p.wantPlays(p.report(phone, Playing, 1, 300, 200), "track 1 from 0 heard 25") // a seek ahead
		p.until(915)
		p.wantPlays(p.report(phone, Stopped, 1, 0, 0), "track 1 from 0 heard 35")
		p.wantPlays(p.report(phone, Stopped, 1, 0, 0), "")
		p.until(920)
		p.wantPlays(p.report(phone, Playing, 1, 300, 0), "track 1 from 920 heard 0")
	},
	"a short track is heard to its end without a heartbeat": func(p *player) {
		p.report(phone, Playing, 1, 40, 0)
		p.until(45) // the end of the state
		p.wantPlays(p.report(phone, Stopped, 1, 0, 0), "track 1 from 0 heard 45")
	},
	"a late heartbeat still counts": func(p *player) {
		p.report(phone, Playing, 1, 600, 0)
		p.until(90)
		p.wantPlays(p.report(phone, Playing, 1, 600, 90), "track 1 from 0 heard 90")
	},
	"a silent player that comes back goes on with the play": func(p *player) {
		p.report(phone, Playing, 1, 600, 0)
		p.until(60)
		p.report(phone, Playing, 1, 600, 60)
		p.until(200)
		p.wantPlays(p.report(phone, Playing, 1, 600, 200), "track 1 from 0 heard 60")
		p.until(230)
		p.wantPlays(p.report(phone, Playing, 1, 600, 230), "track 1 from 0 heard 90")
	},
	"a player killed at once has not played the track": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(1200)
		p.wantPlays(p.report(phone, Playing, 2, 300, 0), "track 1 from 0 heard 0, track 2 from 1200 heard 0")
	},
	"a track resumed after half an hour is another play": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(20)
		p.report(phone, Paused, 1, 0, 0)
		p.until(20 + int(playKeep/time.Second))
		p.wantPlays(p.report(phone, Playing, 1, 300, 20), fmt.Sprintf("track 1 from %d heard 0", p.now))
	},
	"another device takes the play": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.until(20)
		p.wantPlays(p.report(desktop, Playing, 1, 300, 20), "track 1 from 0 heard 20")
		p.until(30)
		p.wantPlays(p.report(phone, Paused, 1, 0, 0), "")
		p.wantPlays(p.report(phone, Stopped, 1, 0, 0), "")
		p.until(40)
		p.wantPlays(p.report(desktop, Stopped, 1, 0, 0), "track 1 from 0 heard 40")
	},
	"a push that was not made is made again": func(p *player) {
		p.report(phone, Playing, 1, 300, 0)
		p.dead = true
		p.until(14)
		p.dead = false
		p.until(40)
		p.report(phone, Stopped, 1, 0, 0)
		p.dead = true
		p.until(65)
		p.dead = false
		p.until(200)
		p.wantLog("15 track 1 until 90", "70 nothing")
	},
	"a change of the rule is checked at once and once": func(p *player) {
		change := func() {
			if err := p.s.RuleChanged(context.Background(), p.id, p.at()); err != nil {
				p.t.Fatal(err)
			}
		}
		change() // nobody sees anything
		p.until(2)
		p.report(phone, Playing, 1, 300, 0)
		p.until(9)
		change()
		p.until(20)
		p.dead = true
		change()
		p.until(25)
		p.dead = false
		p.until(60)
		if want := []int{9, 30}; !slices.Equal(p.rechecks, want) {
			p.t.Errorf("checked at %v, want %v", p.rechecks, want)
		}
	},
}

func runScenarios(t *testing.T, s *Store, firstUser int64) {
	names := make([]string, 0, len(scenarios))
	for name := range scenarios {
		names = append(names, name)
	}
	slices.Sort(names)
	for i, name := range names {
		t.Run(name, func(t *testing.T) {
			scenarios[name](&player{t: t, s: s, id: firstUser + int64(i)*10})
		})
	}
}

func TestScenarios(t *testing.T) {
	s, _ := newTestStore(t)
	runScenarios(t, s, 100)
}

// A rule that changes while a push is on its way: the push may have gone to
// somebody the rule no longer lets see, so they are checked after it.
func ruleDuringPush(t *testing.T, s *Store, user int64) {
	t.Helper()
	ctx := context.Background()
	p := &player{t: t, s: s, id: user}
	p.report(phone, Playing, 1, 300, 0)
	p.now = 5
	d, err := s.Tick(ctx, user, p.at())
	if err != nil || d.Push == 0 {
		t.Fatalf("tick %+v, %v", d, err)
	}
	if err = s.RuleChanged(ctx, user, p.at()); err != nil {
		t.Fatal(err)
	}
	// Another worker applies the change before the push is over.
	other, err := s.Tick(ctx, user, p.at())
	if err != nil || other.Recheck == 0 || other.Push != 0 {
		t.Fatalf("the other worker got %+v, %v", other, err)
	}
	if err = s.Rechecked(ctx, user, other.Recheck, p.at()); err != nil {
		t.Fatal(err)
	}
	if err = s.Ack(ctx, user, d, p.at()); err != nil {
		t.Fatal(err)
	}
	p.now++
	p.work()
	if !slices.Equal(p.rechecks, []int{6}) {
		t.Errorf("checked at %v, want once after the push", p.rechecks)
	}
}

func TestRuleDuringPush(t *testing.T) {
	s, _ := newTestStore(t)
	ruleDuringPush(t, s, 7)
}

// oncePerPush has n workers ask at once and returns how many got the push.
func oncePerPush(t *testing.T, s *Store, user int64, n int) int {
	t.Helper()
	p := &player{t: t, s: s, id: user}
	p.report(phone, Playing, 1, 300, 0)
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		pushes int
	)
	for range n {
		wg.Go(func() {
			d, err := s.Tick(context.Background(), user, clock0.Add(First))
			if err != nil {
				t.Error(err)
			}
			if d.Push != 0 {
				mu.Lock()
				pushes++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return pushes
}

func TestWorkersAtOnce(t *testing.T) {
	s, _ := newTestStore(t)
	if n := oncePerPush(t, s, 7, 16); n != 1 {
		t.Errorf("%d workers got the push, want 1", n)
	}
}

func viewers(t *testing.T, s *Store, user int64) {
	t.Helper()
	ctx := context.Background()
	add := func(at, until int, ids ...int64) []int64 {
		t.Helper()
		got, err := s.AddViewers(ctx, user, ids, clock0.Add(time.Duration(until)*time.Second), clock0.Add(time.Duration(at)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	who := func(after time.Time) []int64 {
		t.Helper()
		got, err := s.Viewers(ctx, user, after)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		return got
	}
	if got := add(0, 90, 1, 2); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("new viewers %v", got)
	}
	if got := add(10, 100, 2, 3); !slices.Equal(got, []int64{3}) {
		t.Errorf("new viewers %v", got)
	}
	if got := who(time.Time{}); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("viewers %v", got)
	}
	if got := who(clock0.Add(90 * time.Second)); !slices.Equal(got, []int64{2, 3}) {
		t.Errorf("viewers whose state is not over %v", got)
	}
	if err := s.DropViewers(ctx, user, []int64{2, 9}); err != nil {
		t.Fatal(err)
	}
	add(155, 200, 4) // 1's ended over a minute ago, 3's did not
	if got := who(time.Time{}); !slices.Equal(got, []int64{3, 4}) {
		t.Errorf("viewers later %v", got)
	}
}

func TestViewers(t *testing.T) {
	s, _ := newTestStore(t)
	viewers(t, s, 7)
}

// What a user listened to does not stay in Redis: the track goes with the
// state, the rest within minutes.
func TestNothingStays(t *testing.T) {
	s, mr := newTestStore(t)
	p := &player{t: t, s: s, id: 7}
	p.report(phone, Playing, 1, 300, 0)
	if ttl := mr.TTL(userKey(stateKey, 7)); ttl != playKeep {
		t.Errorf("ttl of a play %v, want %v", ttl, playKeep)
	}
	p.until(20)
	p.report(phone, Stopped, 1, 0, 0)
	for _, field := range []string{"data", "track", "p_track"} {
		if mr.HGet(userKey(stateKey, 7), field) != "" {
			t.Errorf("%s outlived the stop", field)
		}
	}
	p.until(40)
	if ttl := mr.TTL(userKey(stateKey, 7)); ttl <= 0 || ttl > idle {
		t.Errorf("ttl after the stop was told %v, want at most %v", ttl, idle)
	}
	if mr.Exists(timersKey) {
		t.Error("a timer of a user who listens to nothing")
	}
	mr.FastForward(idle)
	if keys := mr.Keys(); len(keys) != 0 {
		t.Errorf("keys left: %v", keys)
	}
}

func TestRedisDown(t *testing.T) {
	s, mr := newTestStore(t)
	mr.Close()
	ctx := context.Background()
	if _, err := s.Report(ctx, Report{UserId: 1, Device: 1, What: Stopped}, clock0); err == nil {
		t.Error("a report: no error with Redis down")
	}
	if _, err := s.Visible(ctx, []int64{1}, clock0); err == nil {
		t.Error("states: no error with Redis down")
	}
	if err := s.RuleChanged(ctx, 1, clock0); err == nil {
		t.Error("a change of the rule: no error with Redis down")
	}
}

func TestNoNode(t *testing.T) {
	if _, err := NewStore(nil); err == nil {
		t.Error("no error without a Redis node")
	}
}
