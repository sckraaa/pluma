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

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	oldOwn = `{
  "android": {
    "PlumaMusic": {
      "en": "Music",
      "ru": "Музыка"
    }
  },
  "ios": {
    "Pluma.Music.RadioSource": {
      "en": "Radio data: %@"
    },
    "Pluma.Music.Title": {
      "en": "Music",
      "ru": "Музыка"
    }
  },
  "macos": {
    "Pluma.Music.Title": {
      "en": "Music",
      "ru": "Музыка"
    }
  }
}
`
	oldPatch = `{"android": ["PlumaMusic"], "ios": ["Pluma.Music.RadioSource", "Pluma.Music.Title"], "macos": ["Pluma.Music.Title"]}`
)

// keysOf are the keys of a string in every pack.
func keysOf(name string) map[string]string {
	low := "lng_pluma_music_" + strings.ToLower(name)
	return map[string]string{"android": "PlumaMusic" + name, "ios": "Pluma.Music." + name, "macos": "Pluma.Music." + name, "webk": "Pluma.Music." + name, "tdesktop": low}
}

func title(en, ru string) row {
	r := row{Keys: keysOf("Title"), Text: texts{"en": en, "ru": ru}}
	r.Keys["android"] = "PlumaMusic"
	return r
}

type files struct {
	t                *testing.T
	dir, table, more string
}

func newFiles(t *testing.T, rows ...row) *files {
	t.Helper()
	d := t.TempDir()
	f := &files{t: t, dir: d, table: filepath.Join(d, "strings.json"), more: filepath.Join(d, "more.json")}
	f.write("own.json", []byte(oldOwn))
	f.write("patchkeys.json", []byte(oldPatch))
	f.write("strings.json", marshal(map[string]any{"strings": rows}))
	return f
}

func (f *files) write(name string, data []byte) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), data, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *files) read(name string, v any) []byte {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, name))
	if err != nil {
		f.t.Fatal(err)
	}
	if v != nil {
		if err := json.Unmarshal(data, v); err != nil {
			f.t.Fatal(err)
		}
	}
	return data
}

// everywhere is v in every language but those the table has.
func everywhere(v string) texts {
	out := texts{}
	for _, l := range allLanguages() {
		if l != "en" && l != "ru" {
			out[l] = v
		}
	}
	return out
}

// A new string is reported with the languages it lacks, written to -todo for
// the translator, and goes into every pack once they are given; then there is
// nothing left to do.
func TestNewString(t *testing.T) {
	f := newFiles(t, title("Music", "Музыка"), row{Keys: keysOf("Retry"), Text: texts{"en": "Try <again>", "ru": "Повторить"}})
	todo := filepath.Join(f.dir, "todo.json")
	var out bytes.Buffer
	done, err := run(&out, f.table, f.dir, "", todo, false)
	if err != nil || done {
		t.Fatalf("done %v, %v", done, err)
	}
	for _, want := range []string{"new      Pluma.Music.Retry: Try <again>\n", "missing  Pluma.Music.Retry: af ar az", "not in the table  Pluma.Music.RadioSource\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
	var asked strs
	f.read("todo.json", &asked)
	if v, ok := asked["Pluma.Music.Retry"]["de"]; !ok || v != "" || asked["Pluma.Music.Retry"]["en"] != "Try <again>" {
		t.Errorf("asked %v", asked)
	}
	if _, ok := asked["Pluma.Music.Retry"]["ru"]; ok {
		t.Error("Russian is asked for, the table has it")
	}

	// Nothing is written while a translation is missing.
	if _, err := run(&out, f.table, f.dir, "", "", true); err == nil {
		t.Error("written without the translations")
	}
	if got := f.read("own.json", nil); string(got) != oldOwn {
		t.Errorf("own.json is changed:\n%s", got)
	}

	f.write("more.json", marshal(strs{"Pluma.Music.Retry": everywhere("again"), "Pluma.Music.Title": everywhere("music")}))
	if done, err = run(&out, f.table, f.dir, f.more, "", true); err != nil || !done {
		t.Fatalf("done %v, %v", done, err)
	}
	var own map[string]strs
	var patch map[string][]string
	data := f.read("own.json", &own)
	f.read("patchkeys.json", &patch)
	if !bytes.Contains(data, []byte("Try <again>")) || !bytes.HasPrefix(data, []byte("{\n  \"android\": {\n    \"PlumaMusic\": {\n      \"af\": \"music\",\n")) {
		t.Errorf("own.json:\n%.300s", data)
	}
	for pack, key := range keysOf("Retry") {
		if got := own[pack][key]; got["ru"] != "Повторить" || got["de"] != "again" || len(got) != len(allLanguages()) {
			t.Errorf("%s/%s: %v", pack, key, got)
		}
		if !strings.Contains(strings.Join(patch[pack], " "), key) {
			t.Errorf("patchkeys.json of %s has no %s: %v", pack, key, patch[pack])
		}
	}
	if own["ios"]["Pluma.Music.RadioSource"]["en"] != "Radio data: %@" {
		t.Error("a string the table does not have is gone")
	}
	out.Reset()
	if done, err = run(&out, f.table, f.dir, "", "", false); err != nil || !done {
		t.Errorf("again: done %v, %v\n%s", done, err, out.String())
	}
}

// A string whose English changed needs its other languages again; one whose
// translation changed takes the table's and keeps the rest.
func TestChangedString(t *testing.T) {
	f := newFiles(t, title("Music", "Музыка"))
	f.write("more.json", marshal(strs{"Pluma.Music.Title": everywhere("music")}))
	var out bytes.Buffer
	if _, err := run(&out, f.table, f.dir, f.more, "", true); err != nil {
		t.Fatal(err)
	}

	f.write("strings.json", marshal(map[string]any{"strings": []row{title("Music", "Песни")}}))
	out.Reset()
	if done, err := run(&out, f.table, f.dir, "", "", false); err != nil || done || !strings.Contains(out.String(), "changed  Pluma.Music.Title: ru\n") || strings.Contains(out.String(), "missing  ") {
		t.Errorf("another Russian: %v, %v\n%s", done, err, out.String())
	}
	if done, err := run(&out, f.table, f.dir, "", "", true); err != nil || !done {
		t.Fatalf("%v, %v", done, err)
	}
	var own map[string]strs
	f.read("own.json", &own)
	if got := own["webk"]["Pluma.Music.Title"]; got["ru"] != "Песни" || got["de"] != "music" {
		t.Errorf("%v", got)
	}

	f.write("strings.json", marshal(map[string]any{"strings": []row{title("Songs", "Песни")}}))
	out.Reset()
	if done, err := run(&out, f.table, f.dir, "", "", false); err != nil || done || !strings.Contains(out.String(), "missing  Pluma.Music.Title: af ar") {
		t.Errorf("another English: %v, %v\n%s", done, err, out.String())
	}
}

func TestRejects(t *testing.T) {
	good := title("Music", "Музыка")
	noKey := title("Music", "Музыка")
	delete(noKey.Keys, "macos")
	badLanguage := title("Music", "Музыка")
	badLanguage.Text["xx"] = "?"
	for name, rows := range map[string][]row{
		"no strings": {}, "a pack without a key": {noKey}, "no English": {title("", "Музыка")}, "a key twice": {good, good}, "a language of no pack": {badLanguage},
	} {
		if err := check(rows, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := check([]row{good}, strs{"Pluma.Music.Other": {"de": "?"}}); err == nil {
		t.Error("a translation of no string: accepted")
	}
}
