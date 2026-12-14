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

package apiapp

import (
	"errors"
	"os"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mtclient"

	zeroconf "github.com/zeromicro/go-zero/core/conf"
)

var android = App{Name: "android", Id: 10001, Hash: "41ea38d2d0f65e642f3147e47c7e28b6"}

func TestCheck(t *testing.T) {
	l, err := New(Config{Apps: []App{android, {Name: "web", Id: 10004, Hash: "036e9bcfb4175b817eae73952c7da3c5"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Check(10001, "41ea38d2d0f65e642f3147e47c7e28b6"); err != nil {
		t.Fatalf("a listed app: %v", err)
	}
	if err := l.Check(10004, "036e9bcfb4175b817eae73952c7da3c5"); err != nil {
		t.Fatalf("a listed app: %v", err)
	}
	for _, c := range []struct {
		id   int32
		hash string
	}{
		{1, "e2e"},
		{2040, "41ea38d2d0f65e642f3147e47c7e28b6"},  // a listed hash under another id
		{10001, "036e9bcfb4175b817eae73952c7da3c5"}, // another app's hash
		{10001, "41EA38D2D0F65E642F3147E47C7E28B6"},
		{10001, ""},
		{0, ""},
	} {
		if err := l.Check(c.id, c.hash); !errors.Is(err, mtproto.ErrApiIdInvalid) {
			t.Errorf("api_id %d, api_hash %q: %v, want API_ID_INVALID", c.id, c.hash, err)
		}
	}
	var none *List
	if err := none.Check(10001, android.Hash); !errors.Is(err, mtproto.ErrApiIdInvalid) {
		t.Fatalf("no list: %v", err)
	}
}

// The old behaviour, every app in, only by AnyApp; never by an empty list.
func TestAnyAppOnlyExplicitly(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("an empty list without AnyApp was accepted")
	}
	l, err := New(Config{AnyApp: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Check(2040, "anything"); err != nil {
		t.Fatalf("AnyApp: %v", err)
	}
}

func TestNewRejectsMalformedLists(t *testing.T) {
	for name, apps := range map[string][]App{
		"zero id":        {{Name: "x", Id: 0, Hash: android.Hash}},
		"negative id":    {{Name: "x", Id: -1, Hash: android.Hash}},
		"short hash":     {{Name: "x", Id: 5, Hash: "41ea38d2"}},
		"uppercase hash": {{Name: "x", Id: 5, Hash: "41EA38D2D0F65E642F3147E47C7E28B6"}},
		"empty hash":     {{Name: "x", Id: 5}},
		"duplicate id":   {android, {Name: "copy", Id: 10001, Hash: "036e9bcfb4175b817eae73952c7da3c5"}},
	} {
		if _, err := New(Config{Apps: apps}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The bff configs list the five apps of Pluma with the pairs of their
// config/app.env, not the pair of the test stands, and do
// not let every app in.
func TestBffConfigs(t *testing.T) {
	want := map[int32]string{
		10001: "41ea38d2d0f65e642f3147e47c7e28b6", // Android
		10002: "f25c102168e1b20e51a4f8e90abebaa4", // iOS
		10003: "c62739c93dc105640862bf4dcea3ba1d", // Desktop
		10004: "036e9bcfb4175b817eae73952c7da3c5", // Web
		10005: "d0cb02e06f5db145da6d7400b8c3aa72", // macOS
	}
	for _, f := range []string{"../../teamgramd/etc/bff.yaml", "../../teamgramd/etc2/bff.yaml", "../../app/bff/bff/etc/bff.yaml"} {
		content, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v struct {
			ApiApps Config
		}
		if err := zeroconf.LoadFromYamlBytes(content, &v); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		l, err := New(v.ApiApps)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if v.ApiApps.AnyApp {
			t.Fatalf("%s lets every app in", f)
		}
		for id, hash := range want {
			if err := l.Check(id, hash); err != nil {
				t.Errorf("%s: api_id %d: %v", f, id, err)
			}
		}
		if err := l.Check(mtclient.TestAPIID, mtclient.TestAPIHash); err == nil {
			t.Errorf("%s lets the test stands' app in", f)
		}
		if len(v.ApiApps.Apps) != len(want) {
			t.Errorf("%s: apps %+v, want the five of Pluma", f, v.ApiApps.Apps)
		}
	}
}
