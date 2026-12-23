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
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// The lists of another service come in a file a client uploads (task 157):
// each one is a transfer of the caller at once, with an empty playlist, and
// can be given up. Their tracks are looked for in the catalog, which the
// stand has not without the engine.
func TestMusicTransfer(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cfg := config(t, "e2e Music")
	cfg.Params = musicParams()
	alice := loginWith(ctx, t, testPhones(t, 1)[0], "Alice", cfg)
	invoke := func(in mtproto.TLObject) mtproto.TLObject {
		t.Helper()
		o, err := alice.c.Invoke(ctx, in)
		if err != nil {
			t.Fatalf("%T: %v", in, err)
		}
		return o
	}
	start := func(data, name string) (mtproto.TLObject, error) {
		return alice.c.Invoke(ctx, &mtproto.TLPlumaMusicStartTransfer{
			Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_startTransfer),
			File:        uploadBigFile(ctx, t, alice, []byte(data), name),
		})
	}
	if _, err := start("\x00\x01\x02", "noise.bin"); !mtclient.IsRPCError(err, "MUSIC_FILE_INVALID") {
		t.Errorf("a file without a list: %v", err)
	}
	o, err := start("Track name,Artist name,Album,Playlist name,Type,ISRC\nOne,Band,,Road,Playlist,\nTwo,Band,,Road,Playlist,\nThree,Band,,,Favorite,\n", "My music.csv")
	if err != nil {
		t.Fatal(err)
	}
	list := o.(*mtproto.Vector_PlumaMusicTransfer).GetDatas()
	if len(list) != 2 {
		t.Fatalf("%d transfers of a playlist and the liked ones: %v", len(list), list)
	}
	for _, m := range list {
		if m.GetFavorites() != (m.GetPlaylist() == nil) || !m.GetFavorites() && (m.GetTitle() != "Road" || m.GetTotal() != 2) {
			t.Errorf("a transfer: %v", m)
		}
		invoke(&mtproto.TLPlumaMusicDeleteTransfer{Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_deleteTransfer), Id: m.GetId()})
	}
	o = invoke(&mtproto.TLPlumaMusicGetTransfers{Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_getTransfers)})
	if left := o.(*mtproto.Vector_PlumaMusicTransfer).GetDatas(); len(left) != 0 {
		t.Errorf("after they were given up: %v", left)
	}
}
