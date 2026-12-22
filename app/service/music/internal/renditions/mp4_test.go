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

package renditions

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine/enginetest"
)

// TestInspect: a whole recording is taken with its length; one that is cut
// short at any byte, or is something else, is not.
func TestInspect(t *testing.T) {
	whole := enginetest.M4A(236, 4000, 1)
	s, err := inspectAudio(bytes.NewReader(whole), int64(len(whole)))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(s.seconds-236) > 0.01 {
		t.Errorf("%v seconds, want 236", s.seconds)
	}
	// The boxes before the sound are not enough either: a cut between two
	// boxes is only a shorter file, which its length tells (Files.write).
	boundaries := 0
	for n := range whole {
		if _, err := inspectAudio(bytes.NewReader(whole[:n]), int64(n)); err == nil {
			boundaries++
		} else if !errors.Is(err, errNotWhole) {
			t.Fatalf("cut at %d: %v", n, err)
		}
	}
	if boundaries > 2 {
		t.Errorf("%d cut files taken for whole ones", boundaries)
	}
	for name, b := range map[string][]byte{
		"empty":     nil,
		"a page":    []byte("<!DOCTYPE html><html><body>an error</body></html>"),
		"no AAC":    bytes.Replace(whole, []byte("mp4a"), []byte("Opus"), 1),
		"no sound":  bytes.ReplaceAll(whole, []byte("mdat"), []byte("free")),
		"no header": bytes.Replace(whole, []byte("moov"), []byte("free"), 1),
		"not MP4":   whole[24:],
	} {
		if _, err := inspectAudio(bytes.NewReader(b), int64(len(b))); !errors.Is(err, errNotWhole) {
			t.Errorf("%s: %v, want errNotWhole", name, err)
		}
	}
}
