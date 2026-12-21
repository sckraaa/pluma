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
	"slices"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// The music of a profile (task 131): account.saveMusic puts a track at the
// top of the list, moves it after another one or takes it off, and the
// other device of the account and another user read the same list, its
// pages and its first track in userFull. Each change reaches the other
// device as updateUser. The hashes of the list and of a page answer
// notModified. A document that is not music, or with a wrong access_hash,
// is DOCUMENT_INVALID; a bot may not call the method.
func TestSavedMusic(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	phones := testPhones(t, 2)
	phone := login(ctx, t, phones[0], "Alice")
	laptop := login(ctx, t, phones[0], "Alice")
	bob := login(ctx, t, phones[1], "Bob")
	getState(ctx, t, laptop)
	self := &mtproto.InputPeer{Constructor: phone.c.Constructor(mtproto.Predicate_inputPeerSelf)}
	aliceForBob := inputUserOf(ctx, t, bob, phone)
	me := func(u *user) *mtproto.InputUser {
		return &mtproto.InputUser{Constructor: u.c.Constructor(mtproto.Predicate_inputUserSelf)}
	}

	input := func(d *mtproto.Document) *mtproto.InputDocument {
		return mtproto.MakeTLInputDocument(&mtproto.InputDocument{Id: d.GetId(), AccessHash: d.GetAccessHash(), FileReference: d.GetFileReference()}).To_InputDocument()
	}
	// save sends account.saveMusic of u and returns its answer.
	save := func(u *user, d *mtproto.Document, after *mtproto.Document, unsave bool) (bool, error) {
		t.Helper()
		in := &mtproto.TLAccountSaveMusic{
			Constructor: u.c.Constructor(mtproto.Predicate_account_saveMusic),
			Unsave:      unsave,
			Id:          input(d),
		}
		if after != nil {
			in.AfterId = input(after)
		}
		o, err := u.c.Invoke(ctx, in)
		if err != nil {
			return false, err
		}
		b, ok := o.(interface{ To_Bool() *mtproto.Bool })
		if !ok {
			t.Fatalf("account.saveMusic returned %T", o)
		}
		return mtproto.FromBool(b.To_Bool()), nil
	}
	// The laptop learns each change by updateUser about the account.
	waitUpdateUser := func(of *user, what string) {
		t.Helper()
		if _, err := of.c.WaitUpdate(ctx, func(us *mtproto.Updates) bool {
			for _, u := range us.GetUpdates() {
				if u.GetPredicateName() == mtproto.Predicate_updateUser && u.GetUserId() == phone.self.GetId() {
					return true
				}
			}
			return false
		}); err != nil {
			t.Fatalf("%s: no updateUser on the other device: %v", what, err)
		}
	}
	change := func(what string, d, after *mtproto.Document, unsave bool) {
		t.Helper()
		if ok, err := save(phone, d, after, unsave); err != nil || !ok {
			t.Fatalf("%s: account.saveMusic answered %v, %v", what, ok, err)
		}
		waitUpdateUser(laptop, what)
	}

	ids := func(u *user, hash int64) (*mtproto.Account_SavedMusicIds, []int64) {
		t.Helper()
		o, err := u.c.Invoke(ctx, &mtproto.TLAccountGetSavedMusicIds{
			Constructor: u.c.Constructor(mtproto.Predicate_account_getSavedMusicIds),
			Hash:        hash,
		})
		if err != nil {
			t.Fatalf("account.getSavedMusicIds: %v", err)
		}
		r := o.(interface {
			To_Account_SavedMusicIds() *mtproto.Account_SavedMusicIds
		}).To_Account_SavedMusicIds()
		return r, r.GetIds()
	}
	page := func(u *user, of *mtproto.InputUser, offset, limit int32, hash int64) (*mtproto.Users_SavedMusic, []int64) {
		t.Helper()
		o, err := u.c.Invoke(ctx, &mtproto.TLUsersGetSavedMusic{
			Constructor: u.c.Constructor(mtproto.Predicate_users_getSavedMusic),
			Id:          of,
			Offset:      offset,
			Limit:       limit,
			Hash:        hash,
		})
		if err != nil {
			t.Fatalf("users.getSavedMusic: %v", err)
		}
		r := o.(interface {
			To_Users_SavedMusic() *mtproto.Users_SavedMusic
		}).To_Users_SavedMusic()
		got := make([]int64, len(r.GetDocuments()))
		for i, d := range r.GetDocuments() {
			got[i] = d.GetId()
		}
		return r, got
	}
	first := func(u *user, of *mtproto.InputUser) int64 {
		t.Helper()
		o, err := u.c.Invoke(ctx, &mtproto.TLUsersGetFullUser{
			Constructor: u.c.Constructor(mtproto.Predicate_users_getFullUser),
			Id:          of,
		})
		if err != nil {
			t.Fatalf("users.getFullUser: %v", err)
		}
		return o.(interface {
			To_Users_UserFull() *mtproto.Users_UserFull
		}).To_Users_UserFull().GetFullUser().GetSavedMusic().GetId()
	}
	// want checks what u reads of the profile of: the whole list as one
	// page, with its count, and the first track of userFull.
	want := func(what string, u *user, of *mtproto.InputUser, docs ...*mtproto.Document) {
		t.Helper()
		wantIds := make([]int64, len(docs))
		for i, d := range docs {
			wantIds[i] = d.GetId()
		}
		r, got := page(u, of, 0, 50, 0)
		if r.GetPredicateName() != mtproto.Predicate_users_savedMusic || int(r.GetCount()) != len(docs) || !slices.Equal(got, wantIds) {
			t.Fatalf("%s: users.getSavedMusic %s, count %d, %v; want %v", what, r.GetPredicateName(), r.GetCount(), got, wantIds)
		}
		var top int64
		if len(docs) > 0 {
			top = docs[0].GetId()
		}
		if f := first(u, of); f != top {
			t.Fatalf("%s: userFull.saved_music %d, want %d", what, f, top)
		}
	}
	wantIds := func(what string, u *user, docs ...*mtproto.Document) {
		t.Helper()
		w := make([]int64, len(docs))
		for i, d := range docs {
			w[i] = d.GetId()
		}
		if r, got := ids(u, 0); r.GetPredicateName() != mtproto.Predicate_account_savedMusicIds || !slices.Equal(got, w) {
			t.Fatalf("%s: account.getSavedMusicIds %s %v, want %v", what, r.GetPredicateName(), got, w)
		}
	}
	// hashOf folds ids as the clients do (core.telegram.org/api/offsets,
	// Desktop api/api_hash.h:40-70).
	hashOf := func(list []int64) int64 {
		var h uint64
		for _, id := range list {
			h ^= h >> 21
			h ^= h << 35
			h ^= h >> 4
			h += uint64(id)
		}
		return int64(h)
	}

	// song sends a music file to Saved Messages and returns its document;
	// each one is a file of its own.
	song := func(n byte) *mtproto.Document {
		t.Helper()
		// An MP3 frame header is enough: the server keeps the file as it is.
		data := []byte{0xff, 0xfb, 0x90, 0x00, n}
		id := sendMedia(ctx, t, phone, self, mtproto.MakeTLInputMediaUploadedDocument(&mtproto.InputMedia{
			File:     uploadFile(ctx, t, phone, data, fmt.Sprintf("song%d.mp3", n)),
			MimeType: "audio/mpeg",
			Attributes: []*mtproto.DocumentAttribute{
				mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{Duration: 180, Duration_INT32: 180, Title: mtproto.MakeFlagsString(fmt.Sprintf("Song %d", n)), Performer: mtproto.MakeFlagsString("Band")}).To_DocumentAttribute(),
				mtproto.MakeTLDocumentAttributeFilename(&mtproto.DocumentAttribute{FileName: fmt.Sprintf("song%d.mp3", n)}).To_DocumentAttribute(),
			},
		}).To_InputMedia())
		for _, m := range historyMessages(ctx, t, phone, self) {
			if d := m.GetMedia().GetDocument(); m.GetId() == id && d.GetId() != 0 {
				return d
			}
		}
		t.Fatalf("the song %d has no document", n)
		return nil
	}
	s1, s2, s3 := song(1), song(2), song(3)
	wantIds("nothing saved", laptop)
	want("nothing saved", laptop, me(laptop))

	// Saved one after another: the last one is the first.
	change("s1 saved", s1, nil, false)
	change("s2 saved", s2, nil, false)
	change("s3 saved", s3, nil, false)
	wantIds("three saved", laptop, s3, s2, s1)
	want("three saved", laptop, me(laptop), s3, s2, s1)
	want("three saved, for Bob", bob, aliceForBob, s3, s2, s1)

	// Pages: the count is of the whole list, a page past the end is empty.
	for _, p := range []struct {
		offset, limit int32
		docs          []*mtproto.Document
	}{{0, 2, []*mtproto.Document{s3, s2}}, {2, 2, []*mtproto.Document{s1}}, {3, 2, nil}} {
		r, got := page(laptop, me(laptop), p.offset, p.limit, 0)
		w := make([]int64, len(p.docs))
		for i, d := range p.docs {
			w[i] = d.GetId()
		}
		if r.GetPredicateName() != mtproto.Predicate_users_savedMusic || r.GetCount() != 3 || !slices.Equal(got, w) {
			t.Fatalf("page %d+%d: %s, count %d, %v; want %v", p.offset, p.limit, r.GetPredicateName(), r.GetCount(), got, w)
		}
	}

	// Hashes: the list and a page that did not change are notModified.
	all := []int64{s3.GetId(), s2.GetId(), s1.GetId()}
	if r, _ := ids(laptop, hashOf(all)); r.GetPredicateName() != mtproto.Predicate_account_savedMusicIdsNotModified {
		t.Fatalf("account.getSavedMusicIds with the hash of the list: %s", r.GetPredicateName())
	}
	if r, _ := page(laptop, me(laptop), 0, 2, hashOf(all[:2])); r.GetPredicateName() != mtproto.Predicate_users_savedMusicNotModified || r.GetCount() != 3 {
		t.Fatalf("users.getSavedMusic with the hash of the page: %s, count %d", r.GetPredicateName(), r.GetCount())
	}

	// A saved track that is saved again moves to the top.
	change("s1 to the top", s1, nil, false)
	want("s1 to the top", laptop, me(laptop), s1, s3, s2)
	if r, got := ids(laptop, hashOf(all)); r.GetPredicateName() != mtproto.Predicate_account_savedMusicIds || !slices.Equal(got, []int64{s1.GetId(), s3.GetId(), s2.GetId()}) {
		t.Fatalf("account.getSavedMusicIds with the hash of the old list: %s %v", r.GetPredicateName(), got)
	}
	if r, got := page(laptop, me(laptop), 0, 2, hashOf(all[:2])); r.GetPredicateName() != mtproto.Predicate_users_savedMusic || len(got) != 2 {
		t.Fatalf("users.getSavedMusic with the hash of the old page: %s %v", r.GetPredicateName(), got)
	}
	// after_id puts it after another track.
	change("s1 after s2", s1, s2, false)
	want("s1 after s2", laptop, me(laptop), s3, s2, s1)
	want("s1 after s2, for Bob", bob, aliceForBob, s3, s2, s1)

	// A fourth document that is not saved: after_id that is not a track
	// of the list is answered with boolFalse, and nothing changes.
	s4 := song(4)
	if ok, err := save(phone, s1, s4, false); err != nil || ok {
		t.Fatalf("account.saveMusic after a track that is not saved: %v, %v; want boolFalse", ok, err)
	}
	want("after a refused after_id", laptop, me(laptop), s3, s2, s1)

	// users.getSavedMusicByID answers for the tracks of the list only.
	o, err := bob.c.Invoke(ctx, &mtproto.TLUsersGetSavedMusicByID{
		Constructor: bob.c.Constructor(mtproto.Predicate_users_getSavedMusicByID),
		Id:          aliceForBob,
		Documents:   []*mtproto.InputDocument{input(s4), input(s1), input(s3)},
	})
	if err != nil {
		t.Fatalf("users.getSavedMusicByID: %v", err)
	}
	byId := o.(interface {
		To_Users_SavedMusic() *mtproto.Users_SavedMusic
	}).To_Users_SavedMusic()
	if d := byId.GetDocuments(); byId.GetCount() != 2 || len(d) != 2 || d[0].GetId() != s1.GetId() || d[1].GetId() != s3.GetId() {
		t.Fatalf("users.getSavedMusicByID: count %d, %d documents", byId.GetCount(), len(d))
	}

	// What is not a track: a wrong access_hash, a document that is not
	// music.
	wrong := mtproto.MakeTLDocument(&mtproto.Document{Id: s4.GetId(), AccessHash: s4.GetAccessHash() + 1}).To_Document()
	if _, err = save(phone, wrong, nil, false); !mtclient.IsRPCError(err, "DOCUMENT_INVALID") {
		t.Fatalf("account.saveMusic with a wrong access_hash: %v", err)
	}
	voiceId := sendMedia(ctx, t, phone, self, voiceMedia(ctx, t, phone, record(t, "voice.ogg"), 2))
	var voice *mtproto.Document
	for _, m := range historyMessages(ctx, t, phone, self) {
		if m.GetId() == voiceId {
			voice = m.GetMedia().GetDocument()
		}
	}
	if voice.GetId() == 0 {
		t.Fatal("the voice message has no document")
	}
	if _, err = save(phone, voice, nil, false); !mtclient.IsRPCError(err, "DOCUMENT_INVALID") {
		t.Fatalf("account.saveMusic of a voice message: %v", err)
	}
	want("after refused documents", laptop, me(laptop), s3, s2, s1)

	// Hidden by privacy: no music at all for Bob.
	setPrivacy := func(rule string) {
		t.Helper()
		if _, err := phone.c.Invoke(ctx, &mtproto.TLAccountSetPrivacy{
			Constructor: phone.c.Constructor(mtproto.Predicate_account_setPrivacy),
			Key:         &mtproto.InputPrivacyKey{Constructor: phone.c.Constructor(mtproto.Predicate_inputPrivacyKeySavedMusic)},
			Rules:       []*mtproto.InputPrivacyRule{{Constructor: phone.c.Constructor(rule)}},
		}); err != nil {
			t.Fatalf("account.setPrivacy: %v", err)
		}
	}
	setPrivacy(mtproto.Predicate_inputPrivacyValueDisallowAll)
	want("hidden from Bob", bob, aliceForBob)
	want("hidden from Bob, for the account", laptop, me(laptop), s3, s2, s1)
	setPrivacy(mtproto.Predicate_inputPrivacyValueAllowAll)
	want("shown to Bob again", bob, aliceForBob, s3, s2, s1)

	// Taken off from the laptop: the phone reads what is left.
	if ok, err := save(laptop, s3, nil, true); err != nil || !ok {
		t.Fatalf("account.saveMusic unsave: %v, %v", ok, err)
	}
	wantIds("the first one taken off", phone, s2, s1)
	want("the first one taken off", phone, me(phone), s2, s1)
	want("the first one taken off, for Bob", bob, aliceForBob, s2, s1)
	// A track that is not in the list is taken off with boolTrue.
	if ok, err := save(laptop, s3, nil, true); err != nil || !ok {
		t.Fatalf("account.saveMusic unsave of a track that is not saved: %v, %v", ok, err)
	}
	// Taken off and saved again: at the top.
	change("s3 saved again", s3, nil, false)
	want("s3 saved again", laptop, me(laptop), s3, s2, s1)
	for _, d := range []*mtproto.Document{s1, s2, s3} {
		change("taken off", d, nil, true)
	}
	wantIds("all taken off", laptop)
	want("all taken off", laptop, me(laptop))
	want("all taken off, for Bob", bob, aliceForBob)

	// Users only.
	username := fmt.Sprintf("e2e%dbot", randomID()&0xffffff)
	bot := botLoggedInAtLayer(ctx, t, phones[0], username, 236)
	if _, err = save(bot, s1, nil, false); !mtclient.IsRPCError(err, "BOT_METHOD_INVALID") {
		t.Fatalf("account.saveMusic of a bot: %v", err)
	}
}
