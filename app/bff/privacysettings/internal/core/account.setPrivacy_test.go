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
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	chatpb "github.com/teamgram/teamgram-server/app/service/biz/chat/chat"
	chat_client "github.com/teamgram/teamgram-server/app/service/biz/chat/client"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"

	"google.golang.org/protobuf/proto"
)

// privacyUsers keeps the requests of user.setPrivacy.
type privacyUsers struct {
	*fakeUsers
	set []*userpb.TLUserSetPrivacy
}

func (f *privacyUsers) UserSetPrivacy(_ context.Context, in *userpb.TLUserSetPrivacy) (*mtproto.Bool, error) {
	f.set = append(f.set, in)
	return mtproto.BoolTrue, nil
}

// privacyChats has the basic groups of the ids asked for.
type privacyChats struct {
	chat_client.ChatClient
}

func (privacyChats) ChatGetChatListByIdList(_ context.Context, in *chatpb.TLChatGetChatListByIdList) (*chatpb.Vector_MutableChat, error) {
	out := &chatpb.Vector_MutableChat{}
	for _, id := range in.IdList {
		out.Datas = append(out.Datas, mtproto.MakeTLMutableChat(&mtproto.MutableChat{
			Chat: mtproto.MakeTLImmutableChat(&mtproto.ImmutableChat{Id: id, Title: "G"}).To_ImmutableChat(),
			ChatParticipants: []*mtproto.ImmutableChatParticipant{
				mtproto.MakeTLImmutableChatParticipant(&mtproto.ImmutableChatParticipant{ChatId: id, UserId: 1, State: mtproto.ChatMemberStateNormal}).To_ImmutableChatParticipant(),
			},
		}).To_MutableChat())
	}
	return out, nil
}

func peerIds(users []*mtproto.User, chats []*mtproto.Chat) string {
	var s []string
	for _, u := range users {
		s = append(s, fmt.Sprintf("u%d", u.GetId()))
	}
	for _, c := range chats {
		s = append(s, fmt.Sprintf("c%d", c.GetId()))
	}
	return fmt.Sprint(s)
}

// account.setPrivacy passes the rules and the users and chats they name to
// biz, which stores them and pushes updatePrivacy with seq to every device
// of the account (ADR 0020); the answer has the same rules and peers.
func TestSetPrivacyPassesTheNamedPeers(t *testing.T) {
	c, fake, _ := newCore()
	users := &privacyUsers{fakeUsers: fake}
	c.svcCtx.Dao.UserClient = users
	c.svcCtx.Dao.ChatClient = privacyChats{}

	r, err := c.AccountSetPrivacy(&mtproto.TLAccountSetPrivacy{
		Key: mtproto.MakeTLInputPrivacyKeyStatusTimestamp(nil).To_InputPrivacyKey(),
		Rules: []*mtproto.InputPrivacyRule{
			mtproto.MakeTLInputPrivacyValueAllowContacts(nil).To_InputPrivacyRule(),
			mtproto.MakeTLInputPrivacyValueAllowUsers(&mtproto.InputPrivacyRule{Users: inputUsers(2)}).To_InputPrivacyRule(),
			mtproto.MakeTLInputPrivacyValueAllowChatParticipants(&mtproto.InputPrivacyRule{Chats: []int64{10}}).To_InputPrivacyRule(),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(users.set) != 1 {
		t.Fatalf("%d requests of user.setPrivacy", len(users.set))
	}
	in := users.set[0]
	if in.GetUserId() != 1 || in.GetKeyType() != mtproto.STATUS_TIMESTAMP || len(in.GetRules()) != 3 || len(in.GetRules()) != len(r.GetRules()) {
		t.Fatalf("request %v, answer %v", in, r)
	}
	for i := range in.GetRules() {
		if !proto.Equal(in.GetRules()[i], r.GetRules()[i]) {
			t.Errorf("rule %d: stored %v, answered %v", i, in.GetRules()[i], r.GetRules()[i])
		}
	}
	if got, want := peerIds(in.GetUsers(), in.GetChats()), "[u1 u2 c10]"; got != want {
		t.Errorf("peers of the push %s, want %s", got, want)
	}
	if got, want := peerIds(r.GetUsers(), r.GetChats()), "[u1 u2 c10]"; got != want {
		t.Errorf("peers of the answer %s, want %s", got, want)
	}
}

func (f *privacyUsers) UserGetPrivacy(_ context.Context, in *userpb.TLUserGetPrivacy) (*userpb.Vector_PrivacyRule, error) {
	out := &userpb.Vector_PrivacyRule{}
	for _, s := range f.set {
		if s.GetKeyType() == in.GetKeyType() {
			out.Datas = s.GetRules()
		}
	}
	return out, nil
}

// fakeListening keeps whose rule of what they listen to changed, and what
// was stored by then.
type fakeListening struct {
	changed []int64
	err     error
}

func (f *fakeListening) RuleChanged(_ context.Context, userId int64, _ time.Time) error {
	f.changed = append(f.changed, userId)
	return f.err
}

// The key of what the user listens to (task 140) is a key like the others,
// apart from the music of the profile: everybody until it is set, then what
// was set. A change of it, and of no other key, is told to pkg/listening,
// whose failure does not undo the rule that is stored.
func TestPrivacyOfListening(t *testing.T) {
	c, fake, _ := newCore()
	users := &privacyUsers{fakeUsers: fake}
	c.svcCtx.Dao.UserClient = users
	c.svcCtx.Dao.ChatClient = privacyChats{}
	told := &fakeListening{err: errors.New("redis is down")}
	c.svcCtx.Listening = told
	listening := mtproto.MakeTLInputPrivacyKeyPlumaListening(nil).To_InputPrivacyKey()
	savedMusic := mtproto.MakeTLInputPrivacyKeySavedMusic(nil).To_InputPrivacyKey()
	get := func(key *mtproto.InputPrivacyKey) string {
		t.Helper()
		r, err := c.AccountGetPrivacy(&mtproto.TLAccountGetPrivacy{Key: key})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, rule := range r.GetRules() {
			names = append(names, rule.GetPredicateName())
		}
		return fmt.Sprint(names)
	}
	set := func(key *mtproto.InputPrivacyKey, rules ...*mtproto.InputPrivacyRule) {
		t.Helper()
		if _, err := c.AccountSetPrivacy(&mtproto.TLAccountSetPrivacy{Key: key, Rules: rules}); err != nil {
			t.Fatal(err)
		}
	}

	if got := get(listening); got != "[privacyValueAllowAll]" {
		t.Errorf("the default is %s", got)
	}
	set(savedMusic, mtproto.MakeTLInputPrivacyValueDisallowAll(nil).To_InputPrivacyRule())
	if got := get(listening); got != "[privacyValueAllowAll]" || len(told.changed) != 0 {
		t.Errorf("after a change of savedMusic: %s, told %v", got, told.changed)
	}
	set(listening,
		mtproto.MakeTLInputPrivacyValueAllowUsers(&mtproto.InputPrivacyRule{Users: inputUsers(2)}).To_InputPrivacyRule(),
		mtproto.MakeTLInputPrivacyValueDisallowAll(nil).To_InputPrivacyRule())
	if got := get(listening); got != "[privacyValueAllowUsers privacyValueDisallowAll]" {
		t.Errorf("after the change: %s", got)
	}
	if got := users.set[len(users.set)-1].GetKeyType(); got != mtproto.PLUMA_LISTENING {
		t.Errorf("stored under key %d", got)
	}
	if fmt.Sprint(told.changed) != "[1]" {
		t.Errorf("told of the changes of %v, want of user 1 once", told.changed)
	}
}

// A privacy key the server does not keep is PRIVACY_KEY_INVALID (400) in
// account.getPrivacy and account.setPrivacy, never a panic that the gRPC
// server turns into a 500 the clients send again.
func TestPrivacyKeyNotKept(t *testing.T) {
	c, _, _ := newCore()
	key := &mtproto.InputPrivacyKey{PredicateName: "inputPrivacyKeyUnknown"}
	if _, err := c.AccountGetPrivacy(&mtproto.TLAccountGetPrivacy{Key: key}); err != mtproto.ErrPrivacyKeyInvalid {
		t.Errorf("account.getPrivacy: %v, want PRIVACY_KEY_INVALID", err)
	}
	_, err := c.AccountSetPrivacy(&mtproto.TLAccountSetPrivacy{
		Key:   key,
		Rules: []*mtproto.InputPrivacyRule{mtproto.MakeTLInputPrivacyValueAllowAll(nil).To_InputPrivacyRule()},
	})
	if err != mtproto.ErrPrivacyKeyInvalid {
		t.Errorf("account.setPrivacy: %v, want PRIVACY_KEY_INVALID", err)
	}
}
