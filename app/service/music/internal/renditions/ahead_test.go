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
	"testing"
	"time"
)

// TestBudget: a few tracks at once, then one in a while, and none for long
// after the source has refused the server.
func TestBudget(t *testing.T) {
	var b budget
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	for i := range aheadBurst {
		if !b.take(now) {
			t.Fatalf("track %d of the burst refused", i)
		}
	}
	if b.take(now.Add(aheadEvery - time.Second)) {
		t.Error("one more than the burst")
	}
	now = now.Add(aheadEvery)
	if !b.take(now) || b.take(now) {
		t.Error("want one more after a while, and one only")
	}
	b.refused(now)
	if b.take(now.Add(aheadQuiet - time.Second)) {
		t.Error("fetched ahead soon after a refusal")
	}
	if now = now.Add(aheadQuiet); !b.take(now) {
		t.Error("nothing is fetched ahead long after a refusal")
	}
}
