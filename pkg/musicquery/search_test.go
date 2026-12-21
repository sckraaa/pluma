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
	"context"
	"errors"
	"testing"
	"time"
)

// fakeEngine answers each text from a table and records the calls.
type fakeEngine struct {
	answers map[string]Results
	errs    map[string]error
	calls   []string
}

func (e *fakeEngine) Search(ctx context.Context, text string) (Results, error) {
	e.calls = append(e.calls, text)
	if err := ctx.Err(); err != nil {
		return Results{}, err
	}
	if err := e.errs[text]; err != nil {
		return Results{}, err
	}
	return e.answers[text], nil
}

func TestSearchStopsAtConfidentAnswer(t *testing.T) {
	e := &fakeEngine{answers: map[string]Results{
		"Кино Группа крови": {Songs: songs([3]string{"Кино", "Группа крови", "Группа крови"})},
	}}
	a, err := Search(context.Background(), e, "Кино Группа крови")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.calls) != 1 || !a.Confident || a.Top != KindSong || firstSong(a) != "Кино — Группа крови" {
		t.Errorf("calls %q, answer %+v", e.calls, a)
	}
}

func TestSearchFallsBackToTranslit(t *testing.T) {
	e := &fakeEngine{answers: map[string]Results{
		"zemfira iskala": {Songs: songs([3]string{"Iskala Band", "Zemfira Days (Live)", "Live"})},
		"земфира искала": {Songs: songs([3]string{"Земфира", "Искала", "Земфира"})},
	}}
	a, err := Search(context.Background(), e, "zemfira iskala")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.calls) != 2 || e.calls[1] != "земфира искала" || len(a.Tried) != 2 || a.Tried[1].Kind != VariantTranslit {
		t.Errorf("calls %q, tried %v", e.calls, a.Tried)
	}
	if firstSong(a) != "Земфира — Искала" || !a.Confident || len(a.Songs) != 2 {
		t.Errorf("answer %+v", a)
	}
}

func TestSearchFixesTheLayout(t *testing.T) {
	e := &fakeEngine{answers: map[string]Results{
		"кино группа крови": {Songs: songs([3]string{"Кино", "Группа крови", "Группа крови"})},
	}}
	a, err := Search(context.Background(), e, "rbyj uheggf rhjdb")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.calls) != 2 || e.calls[1] != "кино группа крови" || a.Tried[1].Kind != VariantLayout {
		t.Errorf("calls %q, tried %v", e.calls, a.Tried)
	}
	if firstSong(a) != "Кино — Группа крови" || !a.Confident {
		t.Errorf("answer %+v", a)
	}
}

func TestSearchTriesEveryVariantWhenNothingFits(t *testing.T) {
	e := &fakeEngine{}
	a, err := Search(context.Background(), e, "rbyj uheggf rhjdb")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.calls) != MaxVariants || len(a.Tried) != MaxVariants || a.Confident || a.Incomplete != nil {
		t.Errorf("calls %q, answer %+v", e.calls, a)
	}
}

func TestSearchErrors(t *testing.T) {
	down := errors.New("engine down")

	// The first call fails: the engine cannot be reached.
	e := &fakeEngine{errs: map[string]error{"zemfira iskala": down}}
	if _, err := Search(context.Background(), e, "zemfira iskala"); !errors.Is(err, down) {
		t.Errorf("first call failed: err %v, want %v", err, down)
	}

	// A later call fails: the answer has what the first found and says so.
	e = &fakeEngine{
		answers: map[string]Results{"zemfira iskala": {Songs: songs([3]string{"Iskala Band", "Zemfira Days (Live)", "Live"})}},
		errs:    map[string]error{"земфира искала": down},
	}
	a, err := Search(context.Background(), e, "zemfira iskala")
	if err != nil || !errors.Is(a.Incomplete, down) || len(a.Songs) != 1 || len(a.Tried) != 1 {
		t.Errorf("later call failed: err %v, answer %+v", err, a)
	}

	// The context ends between calls.
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	e = &fakeEngine{errs: map[string]error{"земфира искала": context.Canceled}}
	cancel()
	if _, err := Search(ctx, e, "zemfira iskala"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: err %v", err)
	}
}

func TestSearchWithoutWords(t *testing.T) {
	e := &fakeEngine{}
	a, err := Search(context.Background(), e, " !!! ")
	if err != nil || len(e.calls) != 0 || a.Query != " !!! " {
		t.Errorf("calls %q, answer %+v, err %v", e.calls, a, err)
	}
}
