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

package cacheaudit

import (
	"reflect"
	"strconv"
	"testing"
)

// TestRepository keeps the services whose cached rows box transactions
// change free of plain cache reads. To fix a finding, use the leased take;
// if nobody deletes the key, mark the call with a
// "// cacheaudit:ok <reason>" comment.
func TestRepository(t *testing.T) {
	findings, err := Check("../..", "app/service/biz/chat", "app/service/biz/user", "app/service/biz/dialog")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		t.Error(f)
	}
}

// TestRules runs the checker over a fixture: its comments say which lines
// are plain reads.
func TestRules(t *testing.T) {
	findings, err := Check("testdata", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range findings {
		got = append(got, f.Call+"@"+f.Pos.Filename+":"+strconv.Itoa(f.Pos.Line))
	}
	want := []string{
		"QueryRow@fixture/fixture.go:14",
		"QueryRows@fixture/fixture.go:15",
		"QueryRow@fixture/fixture.go:16",
		"QueryRow@fixture/fixture.go:23",
		"QueryRow@fixture/fixture.go:25",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings\n%v\nwant\n%v", got, want)
	}
}
