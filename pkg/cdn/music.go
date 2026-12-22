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

package cdn

import (
	"container/list"
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/zeromicro/go-zero/core/logx"
)

// The audio files of the Music section through the CDN (task 135, ADR 0077
// §4), a kind of their own. They are the documents of a cache: hundreds a
// day, most of them heard once, so only a file several people listened to
// lately is worth a preparation and a pull from home. They are prepared
// after every other file, and take at most their share of the monthly budget
// of a delivery, so that music never keeps the files of the messenger off
// the CDN.
const (
	// hotListeners is how many people must have asked for a file within
	// hotWindow.
	hotListeners = 2
	hotWindow    = 24 * time.Hour
	// maxHotFiles bounds the files remembered; the ones asked for the
	// longest ago go first.
	maxHotFiles = 20000

	// musicProbe is how much of a music file the origin reads to see that
	// it is still there.
	musicProbe = 4096
)

// priorityOf is the priority of the preparation of a file of kind.
func priorityOf(kind FileKind) int8 {
	if kind == KindMusic {
		return PriorityMusic
	}
	return 0
}

// RedirectMusic is Redirect for an audio file of the Music section, the
// document of documentID, asked for by userID. The caller checked that the
// user may read it. The result is empty when music does not go through the
// CDN.
func (h *Home) RedirectMusic(ctx context.Context, authKeyID, userID int64, clientAddr string, documentID, offset int64) (*mtproto.Upload_File, string) {
	if !h.set.AllowsKind(KindMusic) {
		return nil, ""
	}
	key := FileKey{Kind: KindMusic, Id: documentID}
	if !h.hot.heard(documentID, userID, h.now()) {
		metricMusicRedirects.Inc(strconv.Itoa(int(h.router.First().ID)), ResultCold)
		return nil, ResultCold
	}
	res, dc, result, err := h.redirect(ctx, authKeyID, clientAddr, key, Location(key), offset)
	if err != nil {
		logx.WithContext(ctx).Errorf("cdn: upload.getFile of music served from home: %v", err)
	}
	metricMusicRedirects.Inc(strconv.Itoa(int(dc)), result)
	return res, result
}

// ServedHomeMusic is ServedHome for an audio file of the Music section.
func (h *Home) ServedHomeMusic(authKeyID, documentID int64) bool {
	return h.servedHome(authKeyID, FileKey{Kind: KindMusic, Id: documentID})
}

// musicTable is the usageTable of cdn_music_usage.
type musicTable struct{ store Store }

func (t musicTable) AddUsage(ctx context.Context, dcId int32, month string, originBytes, edgeBytesEst int64) error {
	return t.store.AddMusicUsage(ctx, dcId, month, originBytes, edgeBytesEst)
}

func (t musicTable) Usage(ctx context.Context, dcId int32, month string) (DeliveryUsage, error) {
	return t.store.MusicUsage(ctx, dcId, month)
}

// NewMusicUsage returns the budget of music of the deliveries of set over
// store: MusicShare percent of the budget of each.
func NewMusicUsage(store Store, set *Settings) *Usage {
	shares := make([]Delivery, len(set.Deliveries))
	for i, d := range set.Deliveries {
		shares[i] = Delivery{ID: d.ID, MonthlyBytes: d.MonthlyBytes / 100 * set.MusicShare}
	}
	return newUsage(musicTable{store}, shares, metricMusicUsage, metricMusicUsageLimit)
}

// redirectCounts is the RedirectObserver of the Runtime: every redirect
// counts in all, one of music in music too.
type redirectCounts struct{ all, music *Usage }

func (c redirectCounts) Redirected(authKeyID int64, f *File, dc int32, now time.Time) {
	c.all.Redirected(authKeyID, f, dc, now)
	if f.Key.Kind == KindMusic {
		c.music.Redirected(authKeyID, f, dc, now)
	}
}

// hotFiles remembers who asked for which file lately, in memory only: after
// a restart a file is cold until it is listened to again, and nothing about
// who listens to what is stored.
type hotFiles struct {
	mu        sync.Mutex
	max       int
	listeners int
	window    time.Duration
	order     *list.List // of *hotFile, the most recent first
	byID      map[int64]*list.Element
}

type hotFile struct {
	id int64
	// heard is when each of the last listeners asked for the file, at most
	// hotFiles.listeners of them.
	heard map[int64]time.Time
}

func newHotFiles(maxFiles, listeners int, window time.Duration) *hotFiles {
	return &hotFiles{max: maxFiles, listeners: listeners, window: window, order: list.New(), byID: map[int64]*list.Element{}}
}

// heard counts user asking for the file of id at now and reports whether
// enough people did within the window.
func (h *hotFiles) heard(id, user int64, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	el, ok := h.byID[id]
	if !ok {
		el = h.order.PushFront(&hotFile{id: id, heard: map[int64]time.Time{}})
		h.byID[id] = el
		for h.order.Len() > h.max {
			old := h.order.Back()
			h.order.Remove(old)
			delete(h.byID, old.Value.(*hotFile).id)
		}
	} else {
		h.order.MoveToFront(el)
	}
	f := el.Value.(*hotFile)
	for u, at := range f.heard {
		if now.Sub(at) >= h.window {
			delete(f.heard, u)
		}
	}
	if _, known := f.heard[user]; known || len(f.heard) < h.listeners {
		f.heard[user] = now
	}
	return len(f.heard) >= h.listeners
}
