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
	"encoding/binary"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"
)

// musicParams are the params of initConnection of a client with the Music
// section: {"pluma_music": 1} (ADR 0077 §6).
func musicParams() *mtproto.JSONValue { return musicParamsOf(1) }

// musicParamsOf declares a version of the capability.
func musicParamsOf(version float64) *mtproto.JSONValue {
	return mtproto.MakeTLJsonObject(&mtproto.JSONValue{Value_VECTORJSONOBJECTVALUE: []*mtproto.JSONObjectValue{
		mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{
			Key:   "pluma_music",
			Value: mtproto.MakeTLJsonNumber(&mtproto.JSONValue{Value_FLOAT64: version}).To_JSONValue(),
		}).To_JSONObjectValue(),
	}}).To_JSONValue()
}

// stringVector decodes a Vector<string>, whose elements are bare.
func stringVector(t *testing.T, raw []byte) []string {
	t.Helper()
	if len(raw) < 8 || mtproto.TLConstructor(int32(binary.LittleEndian.Uint32(raw))) != mtproto.CRC32_vector {
		t.Fatalf("not a vector: %x", raw)
	}
	d := mtproto.NewDecodeBuf(raw[4:])
	n := d.Int()
	var out []string
	for range n {
		out = append(out, d.String())
	}
	if err := d.GetError(); err != nil {
		t.Fatalf("a vector of strings: %v", err)
	}
	return out
}

// TestMusicCatalog: the methods of the catalog reach the music service
// through the session and bff (the route of session.yaml, the service of
// bff, the music service in etcd) and answer from its registry, with or
// without the engine (task 134).
func TestMusicCatalog(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	phones := testPhones(t, 1)
	cfg := config(t, "e2e Music")
	cfg.Params = musicParams()
	listener := loginWith(ctx, t, phones[0], "Music", cfg)
	c := listener.c
	const unknown = int64(1) << 60

	raw, err := c.InvokeRaw(ctx, &mtproto.TLPlumaMusicGetSuggestions{
		Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getSuggestions),
		Q:           "qzxqzx",
	})
	if err != nil {
		t.Fatalf("plumaMusic.getSuggestions: %v", err)
	}
	if got := stringVector(t, raw); len(got) != 0 {
		t.Errorf("plumaMusic.getSuggestions of nothing: %q", got)
	}

	raw, err = c.InvokeRaw(ctx, &mtproto.TLPlumaMusicGetTracks{
		Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getTracks),
		Id:          []int64{unknown},
	})
	if err != nil {
		t.Fatalf("plumaMusic.getTracks: %v", err)
	}
	if tracks, err := mtclient.DecodeVector(raw); err != nil || len(tracks) != 0 {
		t.Errorf("plumaMusic.getTracks of an unknown id: %v %v", tracks, err)
	}

	_, err = c.Invoke(ctx, &mtproto.TLPlumaMusicGetAlbum{
		Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getAlbum),
		Id:          unknown,
	})
	if !mtclient.IsRPCError(err, "MUSIC_ALBUM_INVALID") {
		t.Errorf("plumaMusic.getAlbum of an unknown id: %v", err)
	}
	_, err = c.Invoke(ctx, &mtproto.TLPlumaMusicGetArtist{
		Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getArtist),
		Id:          unknown,
	})
	if !mtclient.IsRPCError(err, "MUSIC_ARTIST_INVALID") {
		t.Errorf("plumaMusic.getArtist of an unknown id: %v", err)
	}
	_, err = c.Invoke(ctx, &mtproto.TLPlumaMusicGetTrackClip{
		Constructor: c.Constructor(mtproto.Predicate_plumaMusic_getTrackClip),
		Id:          unknown,
	})
	if !mtclient.IsRPCError(err, "MUSIC_TRACK_INVALID") {
		t.Errorf("plumaMusic.getTrackClip of an unknown id: %v", err)
	}
}
