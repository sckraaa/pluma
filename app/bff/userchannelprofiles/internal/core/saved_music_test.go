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
	"slices"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/proto/mtproto/rpc/metadata"
	"github.com/teamgram/teamgram-server/app/bff/userchannelprofiles/internal/dao"
	"github.com/teamgram/teamgram-server/app/bff/userchannelprofiles/internal/svc"
	user_client "github.com/teamgram/teamgram-server/app/service/biz/user/client"
	userpb "github.com/teamgram/teamgram-server/app/service/biz/user/user"
	media_client "github.com/teamgram/teamgram-server/app/service/media/client"
	"github.com/teamgram/teamgram-server/app/service/media/media"

	"github.com/zeromicro/go-zero/core/logx"
)

func musicDocs(ids ...int64) []*mtproto.Document {
	out := make([]*mtproto.Document, len(ids))
	for i, id := range ids {
		out[i] = mtproto.MakeTLDocument(&mtproto.Document{Id: id}).To_Document()
	}
	return out
}

func docIds(docs []*mtproto.Document) []int64 {
	out := make([]int64, len(docs))
	for i, d := range docs {
		out[i] = d.GetId()
	}
	return out
}

// The hash of a list of ids is the one Desktop counts (api/api_hash.h:40-70):
// the same fold, and it depends on the order.
func TestSavedMusicHash(t *testing.T) {
	fold := func(ids ...int64) int64 {
		var h uint64
		for _, id := range ids {
			h ^= h >> 21
			h ^= h << 35
			h ^= h >> 4
			h += uint64(id)
		}
		return int64(h)
	}
	if got := savedMusicHash(nil); got != 0 {
		t.Fatalf("hash of no ids %d", got)
	}
	if got, want := savedMusicHash([]int64{7, -3, 1 << 62}), fold(7, -3, 1<<62); got != want {
		t.Fatalf("hash %d, want %d", got, want)
	}
	if savedMusicHash([]int64{1, 2}) == savedMusicHash([]int64{2, 1}) {
		t.Fatal("the hash does not depend on the order")
	}
}

func TestSavedMusicPage(t *testing.T) {
	list := make([]int64, 250)
	for i := range list {
		list[i] = int64(i)
	}
	for _, c := range []struct {
		offset, limit int32
		from, to      int
	}{
		{0, 2, 0, 2},
		{2, 2, 2, 4},
		{248, 30, 248, 250},
		{250, 30, 0, 0},
		{900, 30, 0, 0},
		{-5, 3, 0, 3},
		{0, 0, 0, savedMusicPageLimit},
		{0, -1, 0, savedMusicPageLimit},
		{10, 5000, 10, 10 + savedMusicPageLimit},
		{0, savedMusicPageLimit, 0, savedMusicPageLimit},
	} {
		if got := savedMusicPage(list, c.offset, c.limit); !slices.Equal(got, list[c.from:c.to]) {
			t.Errorf("offset %d limit %d: %d items from %v", c.offset, c.limit, len(got), got[:min(1, len(got))])
		}
	}
	if got := savedMusicPage([]int64(nil), 0, 10); len(got) != 0 {
		t.Fatalf("page of an empty list: %v", got)
	}
}

// The documents come from the media service in no order, without the ones
// it does not have, and a request can name a track twice.
func TestOrderSavedMusic(t *testing.T) {
	got := orderSavedMusic([]int64{5, 9, 2, 5, 7}, musicDocs(2, 7, 5, 11))
	if want := []int64{5, 2, 7}; !slices.Equal(docIds(got), want) {
		t.Fatalf("documents %v, want %v", docIds(got), want)
	}
	if got := orderSavedMusic(nil, nil); got == nil || len(got) != 0 {
		t.Fatalf("no ids: %v", got)
	}
}

func TestSavedMusicAnswer(t *testing.T) {
	all := musicDocs(30, 20, 10)

	page := savedMusicAnswer(all, 0, 2, 0)
	if page.GetPredicateName() != mtproto.Predicate_users_savedMusic || page.GetCount() != 3 ||
		!slices.Equal(docIds(page.GetDocuments()), []int64{30, 20}) {
		t.Fatalf("first page: %s, count %d, %v", page.GetPredicateName(), page.GetCount(), docIds(page.GetDocuments()))
	}
	page = savedMusicAnswer(all, 2, 2, 0)
	if page.GetCount() != 3 || !slices.Equal(docIds(page.GetDocuments()), []int64{10}) {
		t.Fatalf("second page: count %d, %v", page.GetCount(), docIds(page.GetDocuments()))
	}
	// Past the end: the count stays, the page is empty and not nil, so
	// that a client stops.
	page = savedMusicAnswer(all, 3, 2, 0)
	if page.GetPredicateName() != mtproto.Predicate_users_savedMusic || page.GetCount() != 3 ||
		page.GetDocuments() == nil || len(page.GetDocuments()) != 0 {
		t.Fatalf("page past the end: %s, count %d, %v", page.GetPredicateName(), page.GetCount(), page.GetDocuments())
	}

	// The hash is of the page asked for, not of the list.
	same := savedMusicAnswer(all, 0, 2, savedMusicHash([]int64{30, 20}))
	if same.GetPredicateName() != mtproto.Predicate_users_savedMusicNotModified || same.GetCount() != 3 || len(same.GetDocuments()) != 0 {
		t.Fatalf("the hash of the page: %s, count %d", same.GetPredicateName(), same.GetCount())
	}
	for name, hash := range map[string]int64{
		"of the whole list":  savedMusicHash([]int64{30, 20, 10}),
		"of another order":   savedMusicHash([]int64{20, 30}),
		"of the second page": savedMusicHash([]int64{10}),
	} {
		if got := savedMusicAnswer(all, 0, 2, hash); got.GetPredicateName() != mtproto.Predicate_users_savedMusic || len(got.GetDocuments()) != 2 {
			t.Errorf("a hash %s: %s", name, got.GetPredicateName())
		}
	}

	// An empty list has the hash 0, which always gets the list.
	empty := savedMusicAnswer(nil, 0, 50, 0)
	if empty.GetPredicateName() != mtproto.Predicate_users_savedMusic || empty.GetCount() != 0 || empty.GetDocuments() == nil {
		t.Fatalf("empty list: %s, count %d, %v", empty.GetPredicateName(), empty.GetCount(), empty.GetDocuments())
	}
}

// profileFiles has every document as an audio file but 32, the file of a
// track; profileUsers keeps what is saved.
type profileFiles struct{ media_client.MediaClient }

func (profileFiles) MediaGetDocument(_ context.Context, in *media.TLMediaGetDocument) (*mtproto.Document, error) {
	if in.GetId() == 32 {
		return mtproto.MakeTLDocumentEmpty(&mtproto.Document{Id: in.GetId()}).To_Document(), nil
	}
	return mtproto.MakeTLDocument(&mtproto.Document{Id: in.GetId(), AccessHash: 1, Attributes: []*mtproto.DocumentAttribute{
		mtproto.MakeTLDocumentAttributeAudio(&mtproto.DocumentAttribute{}).To_DocumentAttribute(),
	}}).To_Document(), nil
}

type profileUsers struct {
	user_client.UserClient
	saved []int64
}

func (u *profileUsers) UserSaveMusic(_ context.Context, in *userpb.TLUserSaveMusic) (*mtproto.Bool, error) {
	u.saved = append(u.saved, in.GetId())
	return mtproto.BoolTrue, nil
}

type profileCopies struct{ err error }

func (c profileCopies) TrackOfDocument(_ context.Context, id int64) (int64, error) {
	if id == 32 {
		return 11, c.err
	}
	return 0, c.err
}

// The file of a track of the Music section does not go to the profile, which
// would keep a cache that goes; it can leave the list all the same.
func TestSaveMusicRefusesCopies(t *testing.T) {
	for name, c := range map[string]struct {
		id     int64
		copies profileCopies
		unsave bool
		want   error
	}{
		"an audio file":    {31, profileCopies{}, false, nil},
		"a copy":           {32, profileCopies{}, false, mtproto.ErrDocumentInvalid},
		"it is not known":  {31, profileCopies{err: errors.New("no database")}, false, mtproto.ErrInternalServerError},
		"a copy taken off": {32, profileCopies{}, true, nil},
	} {
		users := &profileUsers{}
		ctx := context.Background()
		core := &UserChannelProfilesCore{ctx: ctx, Logger: logx.WithContext(ctx), MD: &metadata.RpcMetadata{UserId: 7},
			svcCtx: &svc.ServiceContext{Dao: &dao.Dao{MediaClient: profileFiles{}, UserClient: users}, MusicCopies: c.copies}}
		_, err := core.AccountSaveMusic(&mtproto.TLAccountSaveMusic{Unsave: c.unsave,
			Id: mtproto.MakeTLInputDocument(&mtproto.InputDocument{Id: c.id, AccessHash: 1}).To_InputDocument()})
		if !errors.Is(err, c.want) || (err == nil) != (len(users.saved) == 1) {
			t.Errorf("%s: %v, want %v; saved %v", name, err, c.want, users.saved)
		}
	}
}
