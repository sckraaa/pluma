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

package homenet

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHas(t *testing.T) {
	file := filepath.Join(t.TempDir(), "address")
	now := time.Now()
	n := New(file)
	n.now = func() time.Time { return now }
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		now = now.Add(readEvery)
		if err := os.Chtimes(file, now, now); err != nil {
			t.Fatal(err)
		}
	}
	if n.Has("203.0.113.7") {
		t.Error("without a file")
	}
	write("203.0.113.7\n")
	if !n.Has("203.0.113.7") || !n.Has("::ffff:203.0.113.7") || n.Has("203.0.113.8") || n.Has("") || n.Has("x") {
		t.Error("the address of the network")
	}
	write("203.0.113.8")
	if n.Has("203.0.113.7") || !n.Has("203.0.113.8") {
		t.Error("the address has changed")
	}
	now = now.Add(maxAge + time.Minute)
	if n.Has("203.0.113.8") {
		t.Error("an old file")
	}
	for _, text := range []string{"", "192.168.0.1", "127.0.0.1", "<html>"} {
		write(text)
		if n.Has(text) {
			t.Errorf("%q is taken", text)
		}
	}
	if (*Network)(nil).Has("203.0.113.7") || New("") != nil {
		t.Error("no network")
	}
}
