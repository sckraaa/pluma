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

package musiclibrary

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReorder(t *testing.T) {
	list := []int64{1, 2, 3, 4}
	for _, c := range []struct {
		name        string
		order, want []int64
	}{
		{"none", nil, []int64{1, 2, 3, 4}},
		{"whole", []int64{4, 2, 1, 3}, []int64{4, 2, 1, 3}},
		{"a part goes first", []int64{3}, []int64{3, 1, 2, 4}},
		{"what is not there and repeats", []int64{9, 4, 4, 1}, []int64{4, 1, 2, 3}},
	} {
		if got := reorder(list, c.order); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if !slices.Equal(list, []int64{1, 2, 3, 4}) {
		t.Errorf("the list was changed: %v", list)
	}
}

// A listen is 30 seconds of a track, or half of one shorter than a minute.
func TestCounts(t *testing.T) {
	for _, c := range []struct {
		played   time.Duration
		duration int32
		want     bool
	}{
		{29 * time.Second, 240, false},
		{30 * time.Second, 240, true},
		{30 * time.Second, 60, true},
		{14 * time.Second, 30, false},
		{15 * time.Second, 30, true},
		{0, 1, false},
		{29 * time.Second, 0, false},
		{30 * time.Second, 0, true},
	} {
		if got := counts(c.played, c.duration); got != c.want {
			t.Errorf("%v of %d s: %v", c.played, c.duration, got)
		}
	}
}

func TestTexts(t *testing.T) {
	if got, err := checkTitle("  Дорога  "); err != nil || got != "Дорога" {
		t.Errorf("a title: %q %v", got, err)
	}
	if _, err := checkTitle(strings.Repeat("ж", MaxTitle)); err != nil {
		t.Errorf("the longest title: %v", err)
	}
	for _, s := range []string{"", " \n", strings.Repeat("ж", MaxTitle+1)} {
		if _, err := checkTitle(s); !errors.Is(err, ErrTitle) {
			t.Errorf("a title of %d bytes: %v", len(s), err)
		}
	}
	if _, err := checkAbout(strings.Repeat("ж", MaxAbout)); err != nil {
		t.Errorf("the longest description: %v", err)
	}
	if _, err := checkAbout(strings.Repeat("ж", MaxAbout+1)); !errors.Is(err, ErrAbout) {
		t.Errorf("a description too long: %v", err)
	}
}

func TestFigures(t *testing.T) {
	f := Figures{Seconds: 1000, Plays: 4, SavedPlays: 3}
	if f.Bytes(KbpsYouTube) != 16_000_000 || f.Bytes(KbpsLossless) != 112_500_000 || f.SavedShare() != 0.75 {
		t.Errorf("%d %d %v", f.Bytes(KbpsYouTube), f.Bytes(KbpsLossless), f.SavedShare())
	}
	if (Figures{}).SavedShare() != 0 {
		t.Error("a share of no plays")
	}
}
