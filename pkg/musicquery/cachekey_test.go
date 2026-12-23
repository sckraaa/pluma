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

package musicquery

import (
	"strings"
	"testing"
	"time"
)

func TestCacheKeys(t *testing.T) {
	if CacheTTL != 14*24*time.Hour {
		t.Errorf("CacheTTL = %v, want two weeks (ADR 0077 §5)", CacheTTL)
	}
	same := [][2]string{
		{"Кино, Группа крови!", "кино группа крови"},
		{"Ёлка", "елка"},
		{"  Radiohead  ", "radiohead"},
	}
	for _, p := range same {
		if AnswerCacheKey(p[0]) != AnswerCacheKey(p[1]) {
			t.Errorf("AnswerCacheKey(%q) != AnswerCacheKey(%q)", p[0], p[1])
		}
	}
	keys := map[string]string{}
	for _, q := range []string{"кино группа крови", "kino gruppa krovi", "кино", "земфира искала"} {
		k := AnswerCacheKey(q)
		if other, dup := keys[k]; dup {
			t.Errorf("%q and %q share a key", q, other)
		}
		keys[k] = q
		if !strings.HasPrefix(k, "music:search:answer:2:") || strings.Contains(k, q) || len(k) != len("music:search:answer:2:")+32 {
			t.Errorf("AnswerCacheKey(%q) = %q", q, k)
		}
	}
	if EngineCacheKey("Би-2") == EngineCacheKey("би 2") {
		t.Error("EngineCacheKey folds texts the engine may treat differently")
	}
	text := "земфира искала"
	if k := EngineCacheKey(text); k != EngineCacheKey(strings.Clone(text)) || !strings.HasPrefix(k, "music:search:engine:2:") {
		t.Errorf("EngineCacheKey(%q) = %q", text, k)
	}
	if AnswerCacheKey("кино") == EngineCacheKey("кино") {
		t.Error("answer and engine keys share a name space")
	}
}
