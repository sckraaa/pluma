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

//go:build integration

package dao

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/zeromicro/go-zero/core/jsonx"

	"github.com/teamgram/teamgram-server/app/service/authsession/authsession"
	"github.com/teamgram/teamgram-server/pkg/cdn"
	"github.com/teamgram/teamgram-server/pkg/layercompat"
)

// The params and the proxy of initConnection reach the readers of the
// client of a key (authsession.getAuthStateData): bff reads pluma_cdn
// (task 107) and the time zone of help.getPromoData from them. Each new
// initConnection that is stored replaces the cached client.
func TestInitConnectionParamsRead(t *testing.T) {
	ctx := context.Background()
	d := newIntegrationDao(t, itFullDB)
	id := storeKey(t, d, mtproto.AuthKeyTypePerm, 0)

	params := func(cdnVersion float64) string {
		t.Helper()
		kv := []*mtproto.JSONObjectValue{
			mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{
				Key: "tz_offset", Value: mtproto.MakeTLJsonNumber(&mtproto.JSONValue{Value_FLOAT64: 10800}).To_JSONValue(),
			}).To_JSONObjectValue(),
		}
		if cdnVersion > 0 {
			kv = append(kv, mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{
				Key: cdn.PlumaCdnParam, Value: mtproto.MakeTLJsonNumber(&mtproto.JSONValue{Value_FLOAT64: cdnVersion}).To_JSONValue(),
			}).To_JSONObjectValue())
		}
		// As the session stores them (sess.MainAuthWrapper).
		s, err := jsonx.MarshalToString(mtproto.MakeTLJsonObject(&mtproto.JSONValue{Value_VECTORJSONOBJECTVALUE: kv}).To_JSONValue())
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	set := func(params string) {
		t.Helper()
		if err := d.SetInitConnection(ctx, &authsession.TLAuthsessionSetInitConnection{
			AuthKeyId: id, ApiId: 1, DeviceModel: "it", SystemVersion: "go", AppVersion: "1.0",
			SystemLangCode: "en", LangCode: "en", Proxy: `{"address":"proxy.example","port":443}`, Params: params,
		}); err != nil {
			t.Fatalf("SetInitConnection: %v", err)
		}
	}
	read := func() *authsession.ClientSession {
		t.Helper()
		c, err := d.GetCacheAuthData(ctx, id)
		if err != nil {
			t.Fatalf("GetCacheAuthData: %v", err)
		}
		return c.GetClient()
	}
	sameJSON := func(name, got, want string) {
		t.Helper()
		var g, w any
		if err := json.Unmarshal([]byte(got), &g); err != nil {
			t.Fatalf("%s %q: %v", name, got, err)
		}
		if err := json.Unmarshal([]byte(want), &w); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}

	first := params(1)
	set(first)
	c := read()
	sameJSON("params", c.GetParams(), first)
	sameJSON("proxy", c.GetProxy(), `{"address":"proxy.example","port":443}`)
	if v := cdn.PlumaCdnVersion(c.GetParams()); v != 1 {
		t.Errorf("pluma_cdn of the stored params: %d, want 1", v)
	}
	if c = read(); cdn.PlumaCdnVersion(c.GetParams()) != 1 {
		t.Error("the cached client lost pluma_cdn")
	}

	set(params(0))
	if v := cdn.PlumaCdnVersion(read().GetParams()); v != 0 {
		t.Errorf("pluma_cdn after an initConnection without it: %d, want 0", v)
	}
	set("")
	if p := read().GetParams(); p != "null" {
		t.Errorf("params of an initConnection without them: %q, want null", p)
	}
	if got := layercompat.CapsFromParams(read().GetParams()); got != layercompat.NoCaps {
		t.Errorf("capabilities of an initConnection without params: %+v", got)
	}
}

// pluma_music of initConnection (ADR 0077 §6) is read back from the stored
// params of the key as it was sent: the session serves by it the sessions
// that have not sent an initConnection of their own, after a restart too. The
// column is JSON, which the database writes in its own order and spacing.
func TestInitConnectionCapabilityRead(t *testing.T) {
	ctx := context.Background()
	d := newIntegrationDao(t, itFullDB)
	id := storeKey(t, d, mtproto.AuthKeyTypePerm, 0)

	number := func(v float64) *mtproto.JSONValue {
		return mtproto.MakeTLJsonNumber(&mtproto.JSONValue{Value_FLOAT64: v}).To_JSONValue()
	}
	set := func(numbers map[string]float64) {
		t.Helper()
		kv := []*mtproto.JSONObjectValue{
			mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{Key: "tz_offset", Value: number(10800)}).To_JSONObjectValue(),
		}
		for _, key := range []string{cdn.PlumaCdnParam, layercompat.PlumaMusicParam} {
			if v, ok := numbers[key]; ok {
				kv = append(kv, mtproto.MakeTLJsonObjectValue(&mtproto.JSONObjectValue{Key: key, Value: number(v)}).To_JSONObjectValue())
			}
		}
		// As the session stores them (sess.MainAuthWrapper).
		params, err := jsonx.MarshalToString(mtproto.MakeTLJsonObject(&mtproto.JSONValue{Value_VECTORJSONOBJECTVALUE: kv}).To_JSONValue())
		if err != nil {
			t.Fatal(err)
		}
		if err := d.SetInitConnection(ctx, &authsession.TLAuthsessionSetInitConnection{
			AuthKeyId: id, ApiId: 1, DeviceModel: "it", SystemVersion: "go", AppVersion: "1.0",
			SystemLangCode: "en", LangCode: "en", Params: params,
		}); err != nil {
			t.Fatalf("SetInitConnection: %v", err)
		}
	}
	stored := func() layercompat.Caps {
		t.Helper()
		c, err := d.GetCacheAuthData(ctx, id)
		if err != nil {
			t.Fatalf("GetCacheAuthData: %v", err)
		}
		return layercompat.CapsFromParams(c.GetClient().GetParams())
	}

	set(map[string]float64{cdn.PlumaCdnParam: 1})
	if got := stored(); got != layercompat.NoCaps {
		t.Errorf("no pluma_music stored, read %+v", got)
	}
	set(map[string]float64{cdn.PlumaCdnParam: 1, layercompat.PlumaMusicParam: 1})
	if got := stored(); got != (layercompat.Caps{Music: 1}) {
		t.Errorf("pluma_music 1 stored, read %+v", got)
	}
	if got := stored(); got != (layercompat.Caps{Music: 1}) {
		t.Errorf("the cached client: %+v", got)
	}
	set(map[string]float64{layercompat.PlumaMusicParam: 2})
	if got := stored(); got != (layercompat.Caps{Music: 2}) {
		t.Errorf("pluma_music 2 stored, read %+v", got)
	}
	set(map[string]float64{cdn.PlumaCdnParam: 1})
	if got := stored(); got != layercompat.NoCaps {
		t.Errorf("pluma_music dropped, read %+v", got)
	}
}
