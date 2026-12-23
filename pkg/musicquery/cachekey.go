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
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// CacheTTL is how long an answer is kept in Redis (ADR 0077 §5). One that is
// not fresh any more is given at once all the same and found anew beside it.
const CacheTTL = 14 * 24 * time.Hour

// The prefixes of the cache keys. The number is the version of what is kept
// under them: it changes when the ranking or the form of a cached value does,
// so that an answer ranked by older rules is not served after a deploy.
const (
	answerKeyPrefix = "music:search:answer:2:"
	engineKeyPrefix = "music:search:engine:2:"
)

// AnswerCacheKey is the Redis key of the ranked answer to query. Queries that
// normalize alike ("Кино, группа крови!" and "кино группа крови", "Ёлка"
// and "елка") share it. The answer does not depend on the person asking, nor
// on the tab: what is personal (the person's own library first) and the
// filter of a tab are applied to the cached answer, not stored in it. An
// Answer with Incomplete set is not cached.
func AnswerCacheKey(query string) string {
	return answerKeyPrefix + digest(Normalize(query))
}

// EngineCacheKey is the Redis key of the engine's rows for one variant text,
// the text exactly as it is sent (Variant.Text): the engine may treat case
// and punctuation its own way, so only the same text shares the rows. The
// variants of different queries often come to one text ("zemfira iskala"
// transliterated and "земфира искала" typed) and then share one call.
func EngineCacheKey(text string) string {
	return engineKeyPrefix + digest(text)
}

// digest keeps keys short and free of the query's text: Redis keys show up
// in monitoring, the text a person searched for must not.
func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}
