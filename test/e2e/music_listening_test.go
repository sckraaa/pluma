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
	"strconv"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// listeningTrack adds a track to the catalog of the stand, which has no
// music engine to learn one from, and returns its id.
func listeningTrack(t *testing.T, title string) int64 {
	t.Helper()
	key := fmt.Sprintf("e2e %s %d", title, time.Now().UnixNano())
	out := storiesSQL(t, fmt.Sprintf("INSERT INTO music_tracks (title, performer, duration, identity_key, key_hash, search_key, created_at, updated_at)"+
		" VALUES ('%s', 'E2E', 600, '%s', UNHEX(SHA2('%s', 256)), '%s', UNIX_TIMESTAMP(), UNIX_TIMESTAMP()); SELECT LAST_INSERT_ID()", title, key, key, key))
	id, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		t.Fatalf("the id of a track: %v", err)
	}
	return id
}

func reportPlayback(ctx context.Context, t *testing.T, u *user, track int64, position int32, state string) {
	t.Helper()
	if _, err := u.c.Invoke(ctx, &mtproto.TLPlumaMusicReportPlayback{
		Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_reportPlayback),
		Id:          track,
		Position:    position,
		State:       &mtproto.PlumaMusicPlaybackState{Constructor: u.c.Constructor(state)},
	}); err != nil {
		t.Fatalf("plumaMusic.reportPlayback %s: %v", state, err)
	}
}

// listeningUpdate waits on u for updatePlumaUserListening of userId and
// returns what it says, or nil if none comes within wait.
func listeningUpdate(ctx context.Context, u *user, userId int64, wait time.Duration) *mtproto.PlumaUserListening {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	var got *mtproto.PlumaUserListening
	_, _ = u.c.WaitUpdate(ctx, func(us *mtproto.Updates) bool {
		for _, x := range append(us.GetUpdates(), us.GetUpdate()) {
			if x.GetPredicateName() == mtproto.Predicate_updatePlumaUserListening && x.GetListening().GetUserId() == userId {
				got = x.GetListening()
				return true
			}
		}
		return false
	})
	return got
}

// getListening asks as u what of listens to.
func getListening(ctx context.Context, t *testing.T, u *user, of *mtproto.InputUser) *mtproto.PlumaUserListening {
	t.Helper()
	raw, err := u.c.InvokeRaw(ctx, &mtproto.TLPlumaMusicGetListening{
		Constructor: u.c.Constructor(mtproto.Predicate_plumaMusic_getListening),
		Id:          []*mtproto.InputUser{of},
	})
	if err != nil {
		t.Fatalf("plumaMusic.getListening: %v", err)
	}
	list, err := mtclient.DecodeVector(raw)
	if err != nil || len(list) != 1 {
		t.Fatalf("plumaMusic.getListening: %d entries, %v", len(list), err)
	}
	l, ok := list[0].(interface {
		To_PlumaUserListening() *mtproto.PlumaUserListening
	})
	if !ok {
		t.Fatalf("plumaMusic.getListening returned %T", list[0])
	}
	return l.To_PlumaUserListening()
}

// What a user listens to (task 140, ADR 0077 §9): a contact is told after a
// few seconds of play, a stranger sees it by default when she opens the
// profile; once the user hides it everybody who saw it is told at once that
// there is nothing, and nobody it is hidden from sees it again; a block
// hides it both ways. A build without the Music section is told nothing: no
// state (its getListening is an empty list), no key, no update.
func TestMusicListening(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	phones := testPhones(t, 3)
	music := config(t, "e2e Music")
	music.Params = musicParams()
	alice := loginWith(ctx, t, phones[0], "Alice", music)
	tablet := loginWith(ctx, t, phones[0], "Alice", music)
	oldAlice := login(ctx, t, phones[0], "Alice")
	bob := loginWith(ctx, t, phones[1], "Bob", music) // has Alice as a contact
	oldBob := login(ctx, t, phones[1], "Bob")
	carol := loginWith(ctx, t, phones[2], "Carol", music) // nothing to do with Alice
	importContacts(ctx, t, bob, phoneContact(bob.c, 1, phones[0], "Alice", ""))
	aliceForBob, aliceForCarol := inputUserOf(ctx, t, bob, alice), inputUserOf(ctx, t, carol, alice)
	for _, u := range []*user{tablet, oldAlice, bob, oldBob, carol} {
		getState(ctx, t, u)
	}
	id := alice.self.GetId()
	first, second := listeningTrack(t, "First"), listeningTrack(t, "Second")
	const (
		playing = mtproto.Predicate_plumaMusicPlaybackPlaying
		stopped = mtproto.Predicate_plumaMusicPlaybackStopped
		key     = mtproto.Predicate_inputPrivacyKeyPlumaListening
	)

	before := time.Now().Unix()
	reportPlayback(ctx, t, alice, first, 0, playing)
	if l := getListening(ctx, t, carol, aliceForCarol); l.GetTrack() != nil {
		t.Errorf("a track is seen at once: %v", l.GetTrack().GetId())
	}
	l := listeningUpdate(ctx, bob, id, 20*time.Second)
	if l.GetTrack().GetId() != first || int64(l.GetExpires()) < before+85 || int64(l.GetExpires()) > time.Now().Unix()+90 {
		t.Fatalf("the contact was told track %d until %d, want %d for 90 s", l.GetTrack().GetId(), l.GetExpires(), first)
	}
	if l = listeningUpdate(ctx, carol, id, 3*time.Second); l != nil {
		t.Errorf("a stranger was told of track %d", l.GetTrack().GetId())
	}
	for name, u := range map[string]struct {
		u  *user
		of *mtproto.InputUser
	}{"the contact": {bob, aliceForBob}, "the stranger": {carol, aliceForCarol}} {
		if l = getListening(ctx, t, u.u, u.of); l.GetUserId() != id || l.GetTrack().GetId() != first || l.GetTrack().GetTitle() != "First" {
			t.Errorf("%s sees track %d", name, l.GetTrack().GetId())
		}
	}
	raw, err := oldBob.c.InvokeRaw(ctx, &mtproto.TLPlumaMusicGetListening{
		Constructor: oldBob.c.Constructor(mtproto.Predicate_plumaMusic_getListening),
		Id:          []*mtproto.InputUser{inputUserOf(ctx, t, oldBob, alice)},
	})
	if err != nil {
		t.Fatalf("a build without the section asked: %v", err)
	}
	// The objects it does not know are left out of the list, whose elements
	// it could not read (layercompat, TestOwnVectorAnswerWithoutCapability).
	if list, err := mtclient.DecodeVector(raw); err != nil || len(list) != 0 {
		t.Errorf("a build without the section was given %d entries, %v", len(list), err)
	}

	// Hidden from everybody: whoever saw it is told that it is over.
	mustSetPrivacy(ctx, t, alice, key, ruleOf(alice, mtproto.Predicate_inputPrivacyValueDisallowAll))
	for name, u := range map[string]*user{"the contact": bob, "the stranger": carol} {
		if l = listeningUpdate(ctx, u, id, 10*time.Second); l == nil || l.GetTrack() != nil {
			t.Errorf("%s was told %v after the change, want no track", name, l)
		}
	}
	updatedKey := func(u *user, wait time.Duration) bool {
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		_, err := u.c.WaitUpdate(ctx, func(us *mtproto.Updates) bool {
			for _, x := range append(us.GetUpdates(), us.GetUpdate()) {
				if x.GetPredicateName() == mtproto.Predicate_updatePrivacy {
					return true
				}
			}
			return false
		})
		return err == nil
	}
	if !updatedKey(tablet, 10*time.Second) {
		t.Error("no updatePrivacy on the other device")
	}
	if updatedKey(oldAlice, 3*time.Second) {
		t.Error("updatePrivacy of a key the build does not know")
	}
	reportPlayback(ctx, t, alice, second, 0, playing)
	for name, u := range map[string]*user{"the contact": bob, "the stranger": carol} {
		if l = listeningUpdate(ctx, u, id, 13*time.Second); l != nil {
			t.Errorf("%s was told track %d it is hidden from", name, l.GetTrack().GetId())
		}
	}
	if l = getListening(ctx, t, bob, aliceForBob); l.GetTrack() != nil || l.GetExpires() != 0 {
		t.Errorf("the contact sees %v it is hidden from", l)
	}
	if l = getListening(ctx, t, carol, aliceForCarol); l.GetTrack() != nil || l.GetExpires() != 0 {
		t.Errorf("the stranger sees %v it is hidden from", l)
	}

	// Everybody but Carol.
	never := ruleOf(alice, mtproto.Predicate_inputPrivacyValueDisallowUsers)
	never.Users = []*mtproto.InputUser{inputUserOf(ctx, t, alice, carol)}
	mustSetPrivacy(ctx, t, alice, key, never, ruleOf(alice, mtproto.Predicate_inputPrivacyValueAllowAll))
	reportPlayback(ctx, t, alice, first, 0, playing)
	if l = listeningUpdate(ctx, bob, id, 20*time.Second); l.GetTrack().GetId() != first {
		t.Errorf("the contact was told track %d, want %d", l.GetTrack().GetId(), first)
	}
	if l = getListening(ctx, t, carol, aliceForCarol); l.GetTrack() != nil {
		t.Errorf("the exception sees track %d", l.GetTrack().GetId())
	}

	// Bob blocks Alice: he does not see what she listens to any more.
	if _, err := bob.c.Invoke(ctx, &mtproto.TLContactsBlock{
		Constructor: bob.c.Constructor(mtproto.Predicate_contacts_block),
		Id: &mtproto.InputPeer{
			Constructor: bob.c.Constructor(mtproto.Predicate_inputPeerUser),
			UserId:      aliceForBob.GetUserId(),
			AccessHash:  aliceForBob.GetAccessHash(),
		},
	}); err != nil {
		t.Fatalf("contacts.block: %v", err)
	}
	if l = listeningUpdate(ctx, bob, id, 10*time.Second); l == nil || l.GetTrack() != nil {
		t.Errorf("after the block Bob was told %v, want no track", l)
	}
	if l = getListening(ctx, t, bob, aliceForBob); l.GetTrack() != nil {
		t.Errorf("after the block Bob sees track %d", l.GetTrack().GetId())
	}
	reportPlayback(ctx, t, alice, first, 30, stopped)
	if l = getListening(ctx, t, alice, inputSelf(alice)); l.GetTrack() != nil {
		t.Errorf("after the stop Alice sees track %d", l.GetTrack().GetId())
	}
	for name, u := range map[string]*user{"Bob": oldBob, "Alice": oldAlice} {
		if l = listeningUpdate(ctx, u, id, time.Second); l != nil {
			t.Errorf("the build of %s without the section was told of a track", name)
		}
	}
}
