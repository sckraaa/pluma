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

package musicfiles

import (
	"errors"
	"path"
	"strings"
	"testing"
	"time"
)

func TestReference(t *testing.T) {
	k, err := NewKey(strings.Repeat("a", 32))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_798_000_000, 0)
	ref := k.Reference(7, 100, now)
	if !IsReference(ref) || IsReference(nil) || IsReference([]byte{1, 2, 3, 4, 5}) {
		t.Error("IsReference")
	}
	if err := k.Check(ref, 7, 100, now.Add(ReferenceTTL-time.Second)); err != nil {
		t.Errorf("in force: %v", err)
	}
	other, err := NewKey(strings.Repeat("b", 32))
	if err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"another user":     k.Check(ref, 8, 100, now),
		"another document": k.Check(ref, 7, 101, now),
		"swapped":          k.Check(ref, 100, 7, now),
		"at its end":       k.Check(ref, 7, 100, now.Add(ReferenceTTL)),
		"another key":      other.Check(ref, 7, 100, now),
		"empty":            k.Check(nil, 7, 100, now),
		"cut":              k.Check(ref[:len(ref)-1], 7, 100, now),
	} {
		if !errors.Is(err, ErrReference) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for i := range ref {
		bad := append([]byte{}, ref...)
		bad[i] ^= 0x10
		if err := k.Check(bad, 7, 100, now); !errors.Is(err, ErrReference) {
			t.Errorf("byte %d changed: %v", i, err)
		}
	}
	if k, err := NewKey(""); k != nil || err != nil {
		t.Errorf("no key: %v %v", k, err)
	}
	if _, err := NewKey("short"); err == nil || strings.Contains(err.Error(), "short") {
		t.Errorf("a short key: %v", err)
	}
}

func TestPath(t *testing.T) {
	const id = int64(0x1234_5678_9abc_def0)
	p := Path(id)
	if p != "renditions/f0/1311768467463790320.m4a" {
		t.Errorf("path %q", p)
	}
	if got, ok := DocumentOf(path.Base(p)); !ok || got != id {
		t.Errorf("DocumentOf: %d %v", got, ok)
	}
	for _, name := range []string{"", ".m4a", "x.m4a", "-5.m4a", "5.mp4", "5"} {
		if _, ok := DocumentOf(name); ok {
			t.Errorf("%q is a file of a document", name)
		}
	}
}
