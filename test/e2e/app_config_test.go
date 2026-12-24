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

//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/mentionall"

	"gopkg.in/yaml.v3"
)

// jsonOf returns v as encoding/json would decode it.
func jsonOf(t *testing.T, v *mtproto.JSONValue) any {
	t.Helper()
	switch v.GetPredicateName() {
	case mtproto.Predicate_jsonObject:
		m := make(map[string]any)
		for _, kv := range v.GetValue_VECTORJSONOBJECTVALUE() {
			m[kv.GetKey()] = jsonOf(t, kv.GetValue())
		}
		return m
	case mtproto.Predicate_jsonArray:
		a := make([]any, 0, len(v.GetValue_VECTORJSONVALUE()))
		for _, e := range v.GetValue_VECTORJSONVALUE() {
			a = append(a, jsonOf(t, e))
		}
		return a
	case mtproto.Predicate_jsonString:
		return v.GetValue_STRING()
	case mtproto.Predicate_jsonNumber:
		return v.GetValue_FLOAT64()
	case mtproto.Predicate_jsonBool:
		return mtproto.FromBool(v.GetValue_BOOL())
	case mtproto.Predicate_jsonNull:
		return nil
	}
	t.Fatalf("JSON value %s", v.GetPredicateName())
	return nil
}

// radioCredit is MusicRadioCredit of the bff.yaml the stand's one is made of
// (run.sh).
func radioCredit(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "teamgramd", "etc2", "bff.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		MusicRadioCredit string `yaml:"MusicRadioCredit"`
	}
	if err = yaml.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c.MusicRadioCredit
}

// The app config (task 015): help.getAppConfig gives the whole of
// teamgramd/bin/app_config.json, and with its hash help.appConfigNotModified.
func TestAppConfig(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	u := login(ctx, t, testPhones(t, 1)[0], "Config")

	data, err := os.ReadFile(filepath.Join("..", "..", "teamgramd", "bin", "app_config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err = json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}

	o, err := u.c.Invoke(ctx, &mtproto.TLHelpGetAppConfig61E3F854{
		Constructor: u.c.Constructor(mtproto.Predicate_help_getAppConfig61E3F854),
	})
	if err != nil {
		t.Fatalf("help.getAppConfig: %v", err)
	}
	r, ok := o.(*mtproto.TLHelpAppConfig)
	if !ok {
		t.Fatalf("help.getAppConfig returned %T, want help.appConfig", o)
	}
	if r.GetHash() == 0 {
		t.Error("help.appConfig with hash 0")
	}
	got := jsonOf(t, r.GetConfig())
	// pluma_edge is the stand's edges for a client of no country (task 109,
	// edge_origin_test.go), set over the file.
	if edgeWSURLs != "" {
		if m, _ := got.(map[string]any); !reflect.DeepEqual(m["pluma_edge"], any(wantStackEdge(t, false))) {
			t.Errorf("pluma_edge %v, want %v", m["pluma_edge"], wantStackEdge(t, false))
		}
		delete(got.(map[string]any), "pluma_edge")
	}
	// pluma_probe is set over the file for every client, with its country
	// (task 113, path_probe_test.go): none for the stand's own network.
	if m, _ := got.(map[string]any); !reflect.DeepEqual(m["pluma_probe"], any(wantStackProbe(""))) {
		t.Errorf("pluma_probe %v, want %v", m["pluma_probe"], wantStackProbe(""))
	}
	delete(got.(map[string]any), "pluma_probe")
	// The largest supergroup "@all" mentions (task 119).
	if m, _ := got.(map[string]any); m["pluma_mention_all_max_members"] != float64(mentionall.MaxMembers) {
		t.Errorf("pluma_mention_all_max_members %v, want %d", m["pluma_mention_all_max_members"], mentionall.MaxMembers)
	}
	delete(got.(map[string]any), "pluma_mention_all_max_members")
	// The Music section is on in the stand (MUSIC_ENABLED of run.sh, ADR
	// 0077 §11): the boolean true, for the older constructor too (below).
	if m, _ := got.(map[string]any); m["pluma_music"] != true {
		t.Errorf("pluma_music %v, want true", m["pluma_music"])
	}
	delete(got.(map[string]any), "pluma_music")
	// Whose data the radio of the Music section stands on (task 138).
	// Empty is no line, and no key.
	credit := radioCredit(t)
	m, _ := got.(map[string]any)
	if value, ok := m["pluma_music_radio_credit"]; ok != (credit != "") || ok && value != credit {
		t.Errorf("pluma_music_radio_credit %q (there: %v), want MusicRadioCredit of bff.yaml %q", value, ok, credit)
	}
	delete(got.(map[string]any), "pluma_music_radio_credit")
	if !reflect.DeepEqual(got, any(want)) {
		t.Errorf("help.getAppConfig: %v, want app_config.json %v", got, want)
	}
	for key, v := range map[string]any{
		"premium_purchase_blocked":                                true,
		"dialog_filters_limit_premium":                            float64(30),
		"dialog_filters_chats_limit_premium":                      float64(200),
		"new_noncontact_peers_require_premium_without_ownpremium": false,
	} {
		if m, _ := got.(map[string]any); m[key] != v {
			t.Errorf("%s %v, want %v", key, m[key], v)
		}
	}

	o, err = u.c.Invoke(ctx, &mtproto.TLHelpGetAppConfig61E3F854{
		Constructor: u.c.Constructor(mtproto.Predicate_help_getAppConfig61E3F854),
		Hash:        r.GetHash(),
	})
	if err != nil {
		t.Fatalf("help.getAppConfig with the hash: %v", err)
	}
	if _, ok := o.(*mtproto.TLHelpAppConfigNotModified); !ok {
		t.Errorf("help.getAppConfig with the hash returned %T, want help.appConfigNotModified", o)
	}

	// The older constructor answers the same config, without a hash.
	raw, err := u.c.InvokeRaw(ctx, &mtproto.TLHelpGetAppConfig98914110{
		Constructor: mtproto.CRC32_help_getAppConfig98914110,
	})
	if err != nil {
		t.Fatalf("help.getAppConfig (JSONValue): %v", err)
	}
	d := mtproto.NewDecodeBuf(raw)
	obj := d.Object()
	old, ok := obj.(*mtproto.TLJsonObject)
	if err := d.GetError(); err != nil || !ok {
		t.Fatalf("help.getAppConfig (JSONValue) returned %T (%v), want jsonObject", obj, err)
	}
	oldGot := jsonOf(t, old.To_JSONValue())
	if edgeWSURLs != "" {
		delete(oldGot.(map[string]any), "pluma_edge")
	}
	delete(oldGot.(map[string]any), "pluma_probe")
	delete(oldGot.(map[string]any), "pluma_mention_all_max_members")
	delete(oldGot.(map[string]any), "pluma_music_radio_credit")
	if m, _ := oldGot.(map[string]any); m["pluma_music"] != true {
		t.Errorf("pluma_music (JSONValue) %v, want true", m["pluma_music"])
	}
	delete(oldGot.(map[string]any), "pluma_music")
	if got := oldGot; !reflect.DeepEqual(got, any(want)) {
		t.Errorf("help.getAppConfig (JSONValue): %v, want app_config.json %v", got, want)
	}
}
