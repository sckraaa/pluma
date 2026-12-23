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
	cfg.Params = musicParamsOf(4)
	alice := loginWith(ctx, t, testPhones(t, 1)[0], "Alice", cfg)
	transfers := func(raw []byte, err error) []*mtproto.PlumaMusicTransfer {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		list, err := mtclient.DecodeVector(raw)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]*mtproto.PlumaMusicTransfer, 0, len(list))
		for _, o := range list {
			out = append(out, o.(*mtproto.TLPlumaMusicTransfer).To_PlumaMusicTransfer())
		}
		return out
	}
	start := func(data, name string) ([]byte, error) {
		return alice.c.InvokeRaw(ctx, &mtproto.TLPlumaMusicStartTransfer{
			Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_startTransfer),
			File:        uploadBigFile(ctx, t, alice, []byte(data), name),
		})
	}
	if _, err := start("\x00\x01\x02", "noise.bin"); !mtclient.IsRPCError(err, "MUSIC_FILE_INVALID") {
		t.Errorf("a file without a list: %v", err)
	}
	// The stand has no application in another service: none is offered, and
	// a client that asks all the same gets an error it reads.
	if raw, err := alice.c.InvokeRaw(ctx, &mtproto.TLPlumaMusicGetSignInServices{Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_getSignInServices)}); err != nil {
		t.Errorf("the services to sign in to: %v", err)
	} else if list := stringVector(t, raw); len(list) != 0 {
		t.Errorf("the services to sign in to: %v", list)
	}
	if _, err := alice.c.Invoke(ctx, &mtproto.TLPlumaMusicStartSignIn{Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_startSignIn), Service: "youtube"}); !mtclient.IsRPCError(err, "MUSIC_SIGN_IN_INVALID") {
		t.Errorf("a sign-in to no service: %v", err)
	}
	if _, err := alice.c.Invoke(ctx, &mtproto.TLPlumaMusicFinishSignIn{Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_finishSignIn), Id: "x", Ticket: "x"}); !mtclient.IsRPCError(err, "MUSIC_SIGN_IN_INVALID") {
		t.Errorf("the end of no sign-in: %v", err)
	}
	list := transfers(start("Track name,Artist name,Album,Playlist name,Type,ISRC\nOne,Band,,Road,Playlist,\nTwo,Band,,Road,Playlist,\nThree,Band,,,Favorite,\n", "My music.csv"))
	if len(list) != 2 {
		t.Fatalf("%d transfers of a playlist and the liked ones: %v", len(list), list)
	}
	for _, m := range list {
		if m.GetFavorites() != (m.GetPlaylist() == nil) || !m.GetFavorites() && (m.GetTitle() != "Road" || m.GetTotal() != 2) {
			t.Errorf("a transfer: %v", m)
		}
		if _, err := alice.c.Invoke(ctx, &mtproto.TLPlumaMusicDeleteTransfer{Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_deleteTransfer), Id: m.GetId()}); err != nil {
			t.Errorf("giving up a transfer: %v", err)
		}
	}
	left := transfers(alice.c.InvokeRaw(ctx, &mtproto.TLPlumaMusicGetTransfers{Constructor: alice.c.Constructor(mtproto.Predicate_plumaMusic_getTransfers)}))
	if len(left) != 0 {
		t.Errorf("after they were given up: %v", left)
	}
}
