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

package svc

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/app/service/media/media"
	"github.com/teamgram/teamgram-server/pkg/langpack"

	"github.com/zeromicro/go-zero/core/collection"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/metric"
	"github.com/zeromicro/go-zero/core/syncx"
	"github.com/zeromicro/go-zero/core/threading"
)

// upload.getFile gives a document or a photo to whoever knows its id: the
// access_hash of the request is not looked at. It is to be refused with
// FILE_ID_INVALID once no client of ours sends a wrong one (docs/tasks/
// 162-file-access.md); FileAccess counts them until then and changes no
// answer.

const (
	// accessTTL is how long a file a client reads is not looked up again,
	// accessFiles how many are remembered.
	accessTTL   = 10 * time.Minute
	accessFiles = 10000
	// accessLookups bounds the lookups at once and accessWait each: they
	// are beside the answer, and one more is skipped and counted so.
	accessLookups = 4
	accessWait    = 3 * time.Second
	// accessLogEvery is how often the mismatches are told in the log.
	accessLogEvery = time.Minute
)

// The results of files_access_hash_total.
const (
	accessMatch    = "match"
	accessMismatch = "mismatch"
	accessEmpty    = "empty"   // no access_hash in the request
	accessUnknown  = "unknown" // no such document or photo in media
	accessSkipped  = "skipped"
	accessError    = "error"
)

var metricAccessHash = metric.NewCounterVec(&metric.CounterVecOpts{
	Namespace: "files",
	Name:      "access_hash_total",
	Help:      "Files that clients started to read, by app, kind of location and what the access_hash of the request is to the stored one: match, mismatch, empty, unknown (no such file), skipped (not looked up), error.",
	Labels:    []string{"app", "kind", "result"},
})

// FileAccess compares the access_hash of the files read with the stored one.
type FileAccess struct {
	media mediaSource
	seen  *collection.Cache
	slots syncx.Limit
	count func(app, kind, result string)
	now   func() time.Time

	mu sync.Mutex
	// mismatches are those since logged by "app kind", example the last.
	mismatches map[string]int
	example    int64
	logged     time.Time
}

// NewFileAccess returns the count over the files of m.
func NewFileAccess(m mediaSource) (*FileAccess, error) {
	seen, err := collection.NewCache(accessTTL, collection.WithLimit(accessFiles), collection.WithName("file_access"))
	if err != nil {
		return nil, err
	}
	return &FileAccess{
		media: m, seen: seen, slots: syncx.NewLimit(accessLookups), now: time.Now, mismatches: map[string]int{},
		count: func(app, kind, result string) { metricAccessHash.Inc(app, kind, result) },
	}, nil
}

// Look compares the access_hash of a request for the first part of a
// document or a photo with the stored one, beside the answer. pack is the
// language pack of the client, which names its app. Every other part of the
// file has the same location, and every other location no access_hash to
// compare here.
func (a *FileAccess) Look(ctx context.Context, pack string, loc *mtproto.InputFileLocation, offset int64) {
	if a == nil || offset != 0 {
		return
	}
	kind := ""
	switch loc.GetPredicateName() {
	case mtproto.Predicate_inputDocumentFileLocation:
		kind = "document"
		if loc.GetThumbSize() != "" {
			kind = "document_thumb"
		}
	case mtproto.Predicate_inputPhotoFileLocation:
		kind = "photo"
	default:
		return
	}
	app := appOf(pack)
	key := fmt.Sprintf("%s:%s:%d:%d", app, kind, loc.GetId(), loc.GetAccessHash())
	if _, ok := a.seen.Get(key); ok {
		return
	}
	if !a.slots.TryBorrow() {
		a.count(app, kind, accessSkipped)
		return
	}
	a.seen.Set(key, struct{}{})
	ctx = context.WithoutCancel(ctx)
	threading.GoSafe(func() {
		defer func() { _ = a.slots.Return() }()
		ctx, cancel := context.WithTimeout(ctx, accessWait)
		defer cancel()
		result, err := a.compare(ctx, loc)
		if err != nil {
			a.seen.Del(key)
			logx.WithContext(ctx).Errorf("files: the access_hash of a %s: %v", kind, err)
		}
		a.count(app, kind, result)
		if result == accessMismatch || result == accessEmpty {
			a.tell(ctx, app+" "+kind, loc.GetId())
		}
	})
}

func (a *FileAccess) compare(ctx context.Context, loc *mtproto.InputFileLocation) (string, error) {
	var (
		stored int64
		found  bool
	)
	if loc.GetPredicateName() == mtproto.Predicate_inputPhotoFileLocation {
		p, err := a.media.MediaGetPhoto(ctx, &media.TLMediaGetPhoto{PhotoId: loc.GetId()})
		if err != nil {
			return accessError, fmt.Errorf("media.getPhoto: %w", err)
		}
		stored, found = p.GetAccessHash(), p.GetPredicateName() == mtproto.Predicate_photo
	} else {
		d, err := a.media.MediaGetDocument(ctx, &media.TLMediaGetDocument{Id: loc.GetId()})
		if err != nil {
			return accessError, fmt.Errorf("media.getDocument: %w", err)
		}
		stored, found = d.GetAccessHash(), d.GetPredicateName() == mtproto.Predicate_document
	}
	switch {
	case !found:
		return accessUnknown, nil
	case loc.GetAccessHash() == stored:
		return accessMatch, nil
	case loc.GetAccessHash() == 0:
		return accessEmpty, nil
	}
	return accessMismatch, nil
}

// tell writes the mismatches to the log, a line for all of accessLogEvery:
// how many of each app and kind, and the id of the last file, from which its
// origin is found. Nothing names the user.
func (a *FileAccess) tell(ctx context.Context, what string, id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.mismatches[what]++
	a.example = id
	now := a.now()
	if now.Sub(a.logged) < accessLogEvery {
		return
	}
	parts := make([]string, 0, len(a.mismatches))
	for w, n := range a.mismatches {
		parts = append(parts, fmt.Sprintf("%s %d", w, n))
	}
	sort.Strings(parts)
	logx.WithContext(ctx).Infof("files: read with another access_hash than the stored one, answered all the same: %s; the last file %d",
		strings.Join(parts, ", "), a.example)
	a.mismatches, a.logged = map[string]int{}, now
}

// appOf is the app of a language pack; anything else a client may send is
// one name, so that the metric has a bounded number of series.
func appOf(pack string) string {
	if p := langpack.CanonicalPack(pack); slices.Contains(langpack.Packs, p) {
		return p
	}
	return "other"
}
