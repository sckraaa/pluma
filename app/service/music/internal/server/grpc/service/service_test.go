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

package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/teamgram/proto/mtproto"
)

// TestNotServed: the methods of RPCPlumaMusic the service does not serve
// yet answer ERR_ENTERPRISE_IS_BLOCKED (400).
func TestNotServed(t *testing.T) {
	served := map[string]bool{
		"PlumaMusicSearch":             true,
		"PlumaMusicGetHints":           true,
		"PlumaMusicGetPlayer":          true,
		"PlumaMusicSavePlayer":         true,
		"PlumaMusicSetPlaylistCover":   true,
		"PlumaMusicGetSuggestions":     true,
		"PlumaMusicGetHome":            true,
		"PlumaMusicGetChart":           true,
		"PlumaMusicGetRadio":           true,
		"PlumaMusicGetLyrics":          true,
		"PlumaMusicGetTracks":          true,
		"PlumaMusicGetAlbum":           true,
		"PlumaMusicGetArtist":          true,
		"PlumaMusicGetTrackFile":       true,
		"PlumaMusicGetTrackClip":       true,
		"PlumaMusicGetLibrary":         true,
		"PlumaMusicGetLibraryIds":      true,
		"PlumaMusicSaveToLibrary":      true,
		"PlumaMusicCreatePlaylist":     true,
		"PlumaMusicEditPlaylist":       true,
		"PlumaMusicDeletePlaylist":     true,
		"PlumaMusicGetPlaylist":        true,
		"PlumaMusicGetHistory":         true,
		"PlumaMusicClearHistory":       true,
		"PlumaMusicStartTransfer":      true,
		"PlumaMusicGetTransfers":       true,
		"PlumaMusicGetTransferMissing": true,
		"PlumaMusicDeleteTransfer":     true,
		"PlumaMusicGetSignIn":          true,
		"PlumaMusicFinishSignIn":       true,
		"PlumaMusicStartSignIn":        true,
		"PlumaMusicGetSignInServices":  true,
	}
	s := New(nil)
	v := reflect.ValueOf(s)
	iface := reflect.TypeOf((*mtproto.RPCPlumaMusicServer)(nil)).Elem()
	n := 0
	for i := range iface.NumMethod() {
		m := iface.Method(i)
		if served[m.Name] {
			continue
		}
		n++
		req := reflect.New(m.Type.In(1).Elem())
		out := v.MethodByName(m.Name).Call([]reflect.Value{reflect.ValueOf(context.Background()), req})
		err, _ := out[1].Interface().(error)
		if !errors.Is(err, mtproto.ErrEnterpriseIsBlocked) {
			t.Errorf("%s: %v, want ERR_ENTERPRISE_IS_BLOCKED", m.Name, err)
		}
	}
	if n != 2 {
		t.Errorf("%d methods not served, want 2", n)
	}
}
