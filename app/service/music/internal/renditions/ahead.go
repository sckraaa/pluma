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
	"sync"
	"time"
)

const (
	// aheadBurst and aheadEvery bound the tracks fetched before anybody
	// plays them: so many at once, then one more in this time. YouTube
	// counts the requests of an address and asks the one that sends many to
	// prove it is a person, and then nothing plays at all.
	aheadBurst = 5
	aheadEvery = 2 * time.Minute
	// aheadQuiet is how long nothing is fetched ahead after a refusal: what
	// the address may still have is for those who listen.
	aheadQuiet = 3 * time.Hour
)

// budget says when a track may be fetched ahead. It is safe for concurrent
// use; its zero value is full.
type budget struct {
	mu    sync.Mutex
	spent int
	since time.Time // when spent last went down
	quiet time.Time // nothing before
}

// take spends one, if there is one at now.
func (b *budget) take(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if now.Before(b.quiet) {
		return false
	}
	if n := int(now.Sub(b.since) / aheadEvery); n > 0 {
		b.spent = max(0, b.spent-n)
		b.since = b.since.Add(time.Duration(n) * aheadEvery)
	}
	if b.spent >= aheadBurst {
		return false
	}
	if b.spent == 0 {
		b.since = now
	}
	b.spent++
	return true
}

// refused is told of the source refusing the server at now.
func (b *budget) refused(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.quiet = now.Add(aheadQuiet)
}
