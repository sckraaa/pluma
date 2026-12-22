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

// Package listening keeps what a user is listening to in the Music section
// and decides when the others are told (task 140, ADR 0077 §9).
//
// The player reports a start, a change of the track, a pause, a stop and,
// while it plays, a heartbeat every 60 s (Report). The state belongs to the
// device that said "playing" last: a pause or a stop of another device does
// not touch it. Viewers see the track once it has played for First, until
// the device stops, stays paused for PauseHide, or is silent for longer than
// a heartbeat may be late (MaxAge) or past the end of the track.
//
// The others are told from one place, the worker that asks Due and Tick
// every second. Half of the moments that matter, the 5 seconds of play, the
// 30 of a pause, the end of a track, come without a request, so each user
// has a timer: the moment the state wants to be looked at again. A state and
// its timer change in one script. Tick hands out at most one push in
// PushEvery and keeps it pending until Ack: a push that failed, or whose
// worker died, is handed out again with what is true by then.
//
// The users who were told of a track are kept until it is over for them
// (AddViewers): they are who a stop is told to, and who RuleChanged makes
// the worker check again.
//
// The play is counted beside the state (hear below): when it began and how
// long the track was heard, by the clock of the server between the reports,
// so that neither a pause nor a skipped part counts. The time after a report
// counts once the next one comes while the state may still be shown: a player
// that went silent for longer may have been killed at once, so what followed
// its last report is not heard. The play outlives the state:
// a track paused for longer than PauseHide is hidden from the viewers and
// still the same play when it goes on.
//
// Nothing here is logged with the track: what a user listens to is shown by
// its privacy rule and by nothing else.
package listening

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/zeromicro/go-zero/core/stores/kv"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

const (
	// First is how long a track plays before anyone sees it.
	First = 5 * time.Second
	// PushEvery is the least time between two pushes of one user, and how
	// long a push that was not confirmed waits to be repeated.
	PushEvery = 10 * time.Second
	// PauseHide is how long a paused track is still shown.
	PauseHide = 30 * time.Second
	// MaxAge is how long a report is good for: a heartbeat (60 s) and half
	// as much for one that is late.
	MaxAge = 90 * time.Second
	// TrackGap is added to the end of a track: the report of the next one
	// comes a moment after it, and without the gap the viewers would see
	// the state go out between any two tracks.
	TrackGap = 5 * time.Second

	// refresh: an extended state is told again when less than this is left
	// of what the viewers were told, so that every heartbeat extends it.
	refresh = 45 * time.Second

	// playKeep is how long after its last report a play may go on: a track
	// resumed later is played anew.
	playKeep = 30 * time.Minute

	// keep is how long the state outlives its end when the viewers were not
	// told of it (no worker running): after it their own clients have long
	// dropped it by its expires.
	keep = 10 * time.Minute
	// idle keeps the moment of the last push of a user who listens to
	// nothing.
	idle = time.Minute
)

// The keys are on one node, those of a cluster in one slot by the hash tag:
// a state and the timers are changed by one script.
const (
	keyTag     = "{music:listening}"
	timersKey  = keyTag + ":timers"
	stateKey   = keyTag + ":"
	viewersKey = keyTag + ":viewers:"
)

func userKey(prefix string, userId int64) string { return prefix + strconv.FormatInt(userId, 10) }

// The hash of a user:
//
//	dev, track, data                 the device and the track
//	state                            playing or paused; none: listens to nothing
//	since, until, hide               the start of the play, the end of the
//	                                 state, the end of a pause
//	shown                            the track is visible to the others
//	told, told_until                 the track the viewers were told last and
//	                                 until when; none: that there is none
//	sent, seq, pending               the last push: its moment, its number,
//	                                 and the number again until it is confirmed
//	rule, recheck, recheck_at        the number of the last change of who may
//	                                 see it, the one not applied yet, and when
//	p_track, p_dev                   the play: the track, the device,
//	p_start, p_heard                 when it began, how long it was heard,
//	p_pos, p_at, p_until             where the track was at the last report,
//	                                 the moment of it (none: paused) and until
//	                                 when the next one shows that it sounded
//	p_last                           the last report of the play
//
// Moments are unix milliseconds of the caller's clock (ARGV[1]).
//
// settle brings the state to now and sets the timer; with push it may hand
// out a push {number, data of the track or "", until}.
var prelude = fmt.Sprintf("local FIRST, EVERY, REFRESH, KEEP, IDLE, PLAY = %d, %d, %d, %d, %d, %d",
	First.Milliseconds(), PushEvery.Milliseconds(), refresh.Milliseconds(), keep.Milliseconds(), idle.Milliseconds(), playKeep.Milliseconds()) + `
local S, T = KEYS[1], KEYS[2]
local now, user = tonumber(ARGV[1]), ARGV[2]
local function get(f) return redis.call('HGET', S, f) or '' end
local function num(f) return tonumber(get(f)) or 0 end
local function set(f, v)
  if type(v) == 'number' then v = string.format('%.3f', v) end
  redis.call('HSET', S, f, v)
end
local function drop()
  redis.call('HDEL', S, 'dev', 'track', 'data', 'state', 'since', 'until', 'hide', 'shown')
end
local function settle(push)
  local state, over = get('state'), 0
  if state ~= '' then
    if state == 'paused' then over = num('hide') else over = num('until') end
    if now >= over then
      drop()
      state = ''
    elseif state == 'playing' and get('shown') == '' and now >= num('since') + FIRST then
      set('shown', '1')
    end
  end
  local want = ''
  if state ~= '' and get('shown') ~= '' then want = get('track') end
  local told, told_until, need = get('told'), num('told_until'), false
  if want ~= told then
    need = true
  elseif want ~= '' and state == 'playing' and over > told_until and told_until - now < REFRESH then
    need = true
  end
  local free, pending = num('sent') + EVERY, get('pending') ~= ''
  if pending and now >= free then need = true end
  local out = {0, '', 0}
  if need and push and now >= free then
    local seq = redis.call('HINCRBY', S, 'seq', 1)
    set('pending', tostring(seq))
    set('sent', now)
    if want == '' then
      redis.call('HDEL', S, 'told', 'told_until')
      out = {seq, '', 0}
    else
      set('told', want)
      set('told_until', over)
      out = {seq, get('data'), over}
    end
    told, told_until, need, free, pending = want, over, false, now + EVERY, true
  end
  local due
  local function at(t) if not due or t < due then due = t end end
  if need then at(math.max(free, now)) end
  if pending then at(math.max(free, now)) end
  if state ~= '' then
    at(over)
    if state == 'playing' then
      if get('shown') == '' then
        at(num('since') + FIRST)
      elseif not need and over > told_until then
        at(math.max(told_until - REFRESH, now))
      end
    end
  end
  if get('recheck') ~= '' then at(math.max(num('recheck_at'), now)) end
  if due then redis.call('ZADD', T, string.format('%.0f', due), user) else redis.call('ZREM', T, user) end
  local ttl, stay = redis.call('PTTL', S), IDLE
  if state ~= '' then
    stay = over - now + KEEP
  elseif told ~= '' or pending or get('recheck') ~= '' then
    stay = KEEP
  end
  if get('p_track') ~= '' then stay = math.max(stay, num('p_last') + PLAY - now) end
  if state ~= '' or ttl < 0 or ttl > stay then redis.call('PEXPIRE', S, string.format('%.0f', stay)) end
  return out
end
`

// ARGV: now, user, what ("playing", "paused", "stopped"), device, then for
// playing: track, its length and position in seconds, until, data; for
// paused: how long it is still shown.
// Returns {track, start, heard} twice: of the play the report ended and of
// the one that goes on, zeros for none.
var reportScript = prelude + `
local what, dev = ARGV[3], ARGV[4]
local function forget()
  redis.call('HDEL', S, 'p_track', 'p_dev', 'p_start', 'p_heard', 'p_pos', 'p_at', 'p_until', 'p_last')
end
local function hear()
  if get('p_track') ~= '' and now >= num('p_last') + PLAY then forget() end
  if get('p_at') == '' then return end
  if now <= num('p_until') then
    local d = math.max(now - num('p_at'), 0)
    set('p_heard', num('p_heard') + d)
    set('p_pos', num('p_pos') + d / 1000)
  end
  set('p_at', now)
end
local function play()
  if get('p_track') == '' then return '0', '0', '0' end
  return get('p_track'), string.format('%.0f', num('p_start')), string.format('%.0f', num('p_heard'))
end
local state = get('state')
if state ~= '' then
  local over
  if state == 'paused' then over = num('hide') else over = num('until') end
  if now >= over then
    drop()
    state = ''
  end
end
local track, start, heard, mine = '0', '0', '0', true
if what == 'playing' then
  local dur, pos = tonumber(ARGV[6]), tonumber(ARGV[7])
  hear()
  if get('p_track') ~= ARGV[5] or (dur > 0 and pos < 10 and num('p_pos') >= dur / 2) then
    track, start, heard = play()
    forget()
    set('p_track', ARGV[5])
    set('p_start', now)
  end
  set('p_dev', dev)
  set('p_pos', pos)
  set('p_at', now)
  set('p_until', tonumber(ARGV[8]))
  set('p_last', now)
  if state ~= 'playing' then set('since', now) end
  redis.call('HDEL', S, 'hide')
  set('state', 'playing')
  set('dev', dev)
  set('track', ARGV[5])
  set('until', tonumber(ARGV[8]))
  set('data', ARGV[9])
else
  mine = dev == get('p_dev')
  if mine then hear() end
  if what == 'stopped' then
    if mine then
      track, start, heard = play()
      forget()
    end
    if state ~= '' and dev == get('dev') then drop() end
  else
    if mine and get('p_at') ~= '' then
      redis.call('HDEL', S, 'p_at')
      set('p_last', now)
    end
    if state == 'playing' and dev == get('dev') then
      set('state', 'paused')
      set('hide', now + tonumber(ARGV[5]))
    end
  end
end
settle(false)
if not mine then return {'0', '0', '0', '0', '0', '0'} end
return {track, start, heard, play()}`

// Returns {push number or 0, data, until, rule, rule to check again or 0}.
var tickScript = prelude + `
local out = settle(true)
local recheck = 0
if get('recheck') ~= '' and now >= num('recheck_at') then
  recheck = tonumber(get('recheck'))
  set('recheck_at', now + EVERY)
  settle(false)
end
return {out[1], out[2], string.format('%.0f', out[3]), num('rule'), recheck}`

// ARGV[3] the number of the push, ARGV[4] the rule it was made under. A
// change of the rule meanwhile may have missed the viewers of this push:
// they are checked again.
var ackScript = prelude + `
if get('pending') == ARGV[3] then redis.call('HDEL', S, 'pending') end
if num('rule') > tonumber(ARGV[4]) then
  set('recheck', get('rule'))
  set('recheck_at', now)
end
settle(false)
return 0`

// A user nobody sees listening has nobody to check.
var ruleScript = prelude + `
if get('state') == '' and get('told') == '' and get('pending') == '' then return 0 end
set('recheck', tostring(redis.call('HINCRBY', S, 'rule', 1)))
set('recheck_at', now)
settle(false)
return 1`

// ARGV[3] the rule that was applied.
var recheckedScript = prelude + `
if get('recheck') == ARGV[3] then redis.call('HDEL', S, 'recheck', 'recheck_at') end
settle(false)
return 0`

// KEYS states, ARGV now and First. Returns the data and the end of each visible
// state, "" and 0 for the others.
const visibleScript = `
local now, out = tonumber(ARGV[1]), {}
for _, key in ipairs(KEYS) do
  local v = redis.call('HMGET', key, 'state', 'until', 'hide', 'shown', 'since', 'data')
  local data, over = '', 0
  if v[1] == 'paused' then over = tonumber(v[3]) or 0 elseif v[1] then over = tonumber(v[2]) or 0 end
  if v[1] and now < over and (v[4] or (v[1] == 'playing' and now >= (tonumber(v[5]) or 0) + tonumber(ARGV[2]))) then
    data = v[6] or ''
  end
  if data == '' then over = 0 end
  out[#out + 1] = data
  out[#out + 1] = string.format('%.0f', over)
end
return out`

// KEYS[1] viewers; ARGV the end of the state, the ttl of the key, now, the
// viewers. Returns who of them was not there. Those whose state ended long
// ago go: their clients dropped it by its expires.
const viewersScript = `
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', '(' .. string.format('%.0f', tonumber(ARGV[3]) - 60000))
local new = {}
for i = 4, #ARGV do
  local was = redis.call('ZSCORE', KEYS[1], ARGV[i])
  if not was then new[#new + 1] = ARGV[i] end
  if not was or tonumber(was) < tonumber(ARGV[1]) then redis.call('ZADD', KEYS[1], ARGV[1], ARGV[i]) end
end
if redis.call('PTTL', KEYS[1]) < tonumber(ARGV[2]) then redis.call('PEXPIRE', KEYS[1], ARGV[2]) end
return new`

// What is what a player reports.
type What string

const (
	Playing What = "playing"
	Paused  What = "paused"
	Stopped What = "stopped"
)

// Report is one report of a player.
type Report struct {
	UserId int64
	// Device is the authorization the player runs on.
	Device int64
	What   What
	// TrackId, Duration and Position (seconds) and Track, the track as the
	// viewers get it, are of What Playing alone.
	TrackId  int64
	Duration int32
	Position int32
	Track    []byte
}

// Until is the end of the state a report opens at now: the end of the track
// with TrackGap, at most MaxAge ahead. A track of unknown length has no end.
func (r Report) Until(now time.Time) time.Time {
	left := MaxAge
	if r.Duration > 0 {
		left = min(left, max(time.Duration(r.Duration-r.Position)*time.Second, 0)+TrackGap)
	}
	return now.Add(left)
}

// Play is one playing of a track, from its start to its end, the next track
// or the stop. A heartbeat, a seek and a resumed pause go on with it; the
// same track from its start, once half of it was played, is another one.
type Play struct {
	TrackId int64
	// StartedAt is when it began, the same in every report of the play.
	StartedAt time.Time
	// Heard is how long the track has sounded up to the report, without the
	// time after a report that none followed before the state ran out.
	Heard time.Duration
}

// State is a track the others may see.
type State struct {
	// Track is Report.Track; empty: listens to nothing.
	Track []byte
	Until time.Time
}

// Listening says whether there is a track.
func (s State) Listening() bool { return len(s.Track) > 0 }

// Due is what a user's timer asks the worker to do.
type Due struct {
	// Push is the number of a push to make, 0 for none, and State what to
	// tell. Ack confirms it with Rule.
	Push  int64
	State State
	Rule  int64
	// Recheck is the number of a change of who may see the state that has
	// to be applied to the viewers, 0 for none. Rechecked confirms it.
	Recheck int64
}

// Store keeps the states in Redis.
type Store struct {
	rds *redis.Redis
}

// NewStore returns a Store on the first node of c: every instance of bff
// takes the same one.
func NewStore(c kv.KvConf) (*Store, error) {
	if len(c) == 0 {
		return nil, errors.New("listening: no Redis node")
	}
	rds, err := redis.NewRedis(c[0].RedisConf)
	if err != nil {
		return nil, fmt.Errorf("listening: redis: %w", err)
	}
	return &Store{rds: rds}, nil
}

// MustNewStore is NewStore that panics on an error, at the start of a
// service.
func MustNewStore(c kv.KvConf) *Store {
	s, err := NewStore(c)
	if err != nil {
		panic(err)
	}
	return s
}

func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// onUser runs a script on the state of a user and the timers.
func (s *Store) onUser(ctx context.Context, what, script string, userId int64, now time.Time, args ...any) (any, error) {
	r, err := s.rds.EvalCtx(ctx, script, []string{userKey(stateKey, userId), timersKey},
		append([]any{ms(now), strconv.FormatInt(userId, 10)}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("listening: %s of user %d: %w", what, userId, err)
	}
	return r, nil
}

// Report records what a player says and returns the plays it tells of: the
// one it ended, if any, and then the one that goes on. The last report of a
// play is the one that ends it, so both are to be written to the history. A
// pause or a stop of a device that does not play tells of none.
func (s *Store) Report(ctx context.Context, r Report, now time.Time) ([]Play, error) {
	args := []any{string(r.What), strconv.FormatInt(r.Device, 10)}
	switch r.What {
	case Playing:
		if r.TrackId <= 0 || len(r.Track) == 0 {
			return nil, fmt.Errorf("listening: a report of user %d without a track", r.UserId)
		}
		args = append(args, strconv.FormatInt(r.TrackId, 10), r.Duration, r.Position, ms(r.Until(now)), string(r.Track))
	case Paused:
		args = append(args, PauseHide.Milliseconds())
	case Stopped:
	default:
		return nil, fmt.Errorf("listening: a report of user %d of an unknown kind", r.UserId)
	}
	v, err := s.onUser(ctx, "report", reportScript, r.UserId, now, args...)
	if err != nil {
		return nil, err
	}
	n, err := ints(v, 6)
	if err != nil {
		return nil, fmt.Errorf("listening: report of user %d: %w", r.UserId, err)
	}
	var out []Play
	for ; len(n) > 0; n = n[3:] {
		if n[0] != 0 {
			out = append(out, Play{TrackId: n[0], StartedAt: time.UnixMilli(n[1]), Heard: time.Duration(n[2]) * time.Millisecond})
		}
	}
	return out, nil
}

// Visible returns the states of users the others may see at now, in their
// order.
func (s *Store) Visible(ctx context.Context, userIds []int64, now time.Time) ([]State, error) {
	if len(userIds) == 0 {
		return nil, nil
	}
	keys := make([]string, len(userIds))
	for i, id := range userIds {
		keys[i] = userKey(stateKey, id)
	}
	r, err := s.rds.EvalCtx(ctx, visibleScript, keys, ms(now), First.Milliseconds())
	if err != nil {
		return nil, fmt.Errorf("listening: states: %w", err)
	}
	v, ok := r.([]any)
	if !ok || len(v) != 2*len(userIds) {
		return nil, fmt.Errorf("listening: states: unexpected reply %T", r)
	}
	out := make([]State, len(userIds))
	for i := range out {
		if out[i], err = state(v[2*i], v[2*i+1]); err != nil {
			return nil, fmt.Errorf("listening: states: %w", err)
		}
	}
	return out, nil
}

// Timers returns the users whose timers ran out by now, the earliest first.
func (s *Store) Timers(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	pairs, err := s.rds.ZrangebyscoreWithScoresAndLimitCtx(ctx, timersKey, 0, now.UnixMilli(), 0, limit)
	if err != nil {
		return nil, fmt.Errorf("listening: timers: %w", err)
	}
	out := make([]int64, 0, len(pairs))
	for _, p := range pairs {
		id, err := strconv.ParseInt(p.Key, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("listening: timers: %w", err)
		}
		out = append(out, id)
	}
	return out, nil
}

// Tick brings the state of a user to now, sets its next timer and says what
// there is to do. Of several workers asking at once one is told.
func (s *Store) Tick(ctx context.Context, userId int64, now time.Time) (Due, error) {
	r, err := s.onUser(ctx, "tick", tickScript, userId, now)
	if err != nil {
		return Due{}, err
	}
	fail := func(err error) (Due, error) {
		return Due{}, fmt.Errorf("listening: tick of user %d: %w", userId, err)
	}
	v, ok := r.([]any)
	if !ok || len(v) != 5 {
		return fail(fmt.Errorf("unexpected reply %T", r))
	}
	n, err := ints([]any{v[0], v[3], v[4]}, 3)
	if err != nil {
		return fail(err)
	}
	d := Due{Push: n[0], Rule: n[1], Recheck: n[2]}
	if d.State, err = state(v[1], v[2]); err != nil {
		return fail(err)
	}
	return d, nil
}

// Ack confirms the push of d: the viewers were told.
func (s *Store) Ack(ctx context.Context, userId int64, d Due, now time.Time) error {
	_, err := s.onUser(ctx, "ack", ackScript, userId, now, d.Push, d.Rule)
	return err
}

// RuleChanged has the worker look at once whether those who see what the
// user listens to still may: its privacy rule changed, or it blocked or was
// blocked by somebody. It is called after the change is committed.
func (s *Store) RuleChanged(ctx context.Context, userId int64, now time.Time) error {
	_, err := s.onUser(ctx, "change of the rule", ruleScript, userId, now)
	return err
}

// Rechecked confirms that the change number rule is applied; a later one
// stays to be.
func (s *Store) Rechecked(ctx context.Context, userId, rule int64, now time.Time) error {
	_, err := s.onUser(ctx, "check of the viewers", recheckedScript, userId, now, rule)
	return err
}

// AddViewers records, before they are told, the users who are about to
// learn that userId listens to a track until until, and returns those of
// them who did not know.
func (s *Store) AddViewers(ctx context.Context, userId int64, viewers []int64, until, now time.Time) ([]int64, error) {
	if len(viewers) == 0 {
		return nil, nil
	}
	args := []any{ms(until), (until.Sub(now) + keep).Milliseconds(), ms(now)}
	for _, id := range viewers {
		args = append(args, strconv.FormatInt(id, 10))
	}
	r, err := s.rds.EvalCtx(ctx, viewersScript, []string{userKey(viewersKey, userId)}, args...)
	if err != nil {
		return nil, fmt.Errorf("listening: viewers of user %d: %w", userId, err)
	}
	v, ok := r.([]any)
	if !ok {
		return nil, fmt.Errorf("listening: viewers of user %d: unexpected reply %T", userId, r)
	}
	out, err := ints(v, len(v))
	if err != nil {
		return nil, fmt.Errorf("listening: viewers of user %d: %w", userId, err)
	}
	return out, nil
}

// Viewers returns the users who were told of a track of userId and not of
// its end; with a non-zero after only those whose state ends after it, the
// others' clients have dropped it by its expires.
func (s *Store) Viewers(ctx context.Context, userId int64, after time.Time) ([]int64, error) {
	from := int64(0)
	if !after.IsZero() {
		from = after.UnixMilli() + 1
	}
	pairs, err := s.rds.ZrangebyscoreWithScoresCtx(ctx, userKey(viewersKey, userId), from, 1<<53)
	if err != nil {
		return nil, fmt.Errorf("listening: viewers of user %d: %w", userId, err)
	}
	out := make([]int64, 0, len(pairs))
	for _, p := range pairs {
		id, err := strconv.ParseInt(p.Key, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("listening: viewers of user %d: %w", userId, err)
		}
		out = append(out, id)
	}
	return out, nil
}

// DropViewers forgets viewers who were told there is no track any more.
func (s *Store) DropViewers(ctx context.Context, userId int64, viewers []int64) error {
	if len(viewers) == 0 {
		return nil
	}
	ids := make([]any, len(viewers))
	for i, id := range viewers {
		ids[i] = strconv.FormatInt(id, 10)
	}
	if _, err := s.rds.ZremCtx(ctx, userKey(viewersKey, userId), ids...); err != nil {
		return fmt.Errorf("listening: viewers of user %d: %w", userId, err)
	}
	return nil
}

// ints reads a reply of n integers, given as numbers or as strings.
func ints(r any, n int) ([]int64, error) {
	v, ok := r.([]any)
	if !ok || len(v) != n {
		return nil, fmt.Errorf("unexpected reply %T", r)
	}
	out := make([]int64, n)
	for i := range v {
		switch x := v[i].(type) {
		case int64:
			out[i] = x
		case string:
			var err error
			if out[i], err = strconv.ParseInt(x, 10, 64); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unexpected reply element %T", x)
		}
	}
	return out, nil
}

func state(data, until any) (State, error) {
	d, ok := data.(string)
	if !ok {
		return State{}, fmt.Errorf("unexpected reply element %T", data)
	}
	if d == "" {
		return State{}, nil
	}
	n, err := ints([]any{until}, 1)
	if err != nil {
		return State{}, err
	}
	return State{Track: []byte(d), Until: time.UnixMilli(n[0])}, nil
}
