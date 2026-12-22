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

// Command musicstrings carries the texts of the Music section from the
// clients' table, music/strings.json, one file for the five clients, to the
// server's packs (pkg/langpack/own.json and patchkeys.json). The table has
// each string in the languages some client bundles; the packs need it in all
// languages of Telegram's packs, or the clients show it in English.
//
// Usage (from the repo root):
//
//	go run ./tools/musicstrings ../pluma-web/music/strings.json
//	go run ./tools/musicstrings -todo todo.json <table>
//	go run ./tools/musicstrings -more more.json -write <table>
//
// The first tells what the server lacks and fails when it lacks anything:
// new strings, texts the table says otherwise, languages without a
// translation. A string whose English changed needs its other languages
// again: the old translations say something else. -todo writes those texts to
// a file, empty, {name: {language: ""}} with the English for the
// translator; filled in, it is what -more reads. -write puts the table and
// -more into the two files; it changes nothing while a translation is
// missing. The tests of pkg/langpack then check the arguments of the texts.
//
// Music keys of the server that the table does not have are listed and stay:
// the credit of the radio's data is one.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/teamgram/teamgram-server/pkg/langpack"
)

// nameOf is the pack whose key names a string in the report, -todo and
// -more.
const nameOf = "ios"

// texts is {language: text}, strs {key: texts}.
type (
	texts map[string]string
	strs  map[string]texts
)

// row is a string of the table: its key in each pack and its texts.
type row struct {
	Keys map[string]string `json:"keys"`
	Text texts             `json:"text"`
}

func (r *row) name() string { return r.Keys[nameOf] }

func main() {
	dir := flag.String("dir", filepath.Join("pkg", "langpack"), "the directory of own.json and patchkeys.json")
	more := flag.String("more", "", "the file of the translations the table does not have")
	todo := flag.String("todo", "", "write the missing translations to this file, empty, to be filled in")
	write := flag.Bool("write", false, "write own.json and patchkeys.json")
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	done, err := run(os.Stdout, flag.Arg(0), *dir, *more, *todo, *write)
	if err != nil {
		fmt.Fprintln(os.Stderr, "musicstrings:", err)
		os.Exit(1)
	}
	if !done {
		os.Exit(1)
	}
}

// run reports on the table and does what the flags ask; it returns whether
// the server's files have everything.
func run(out io.Writer, table, dir, more, todo string, write bool) (bool, error) {
	var (
		t     struct{ Strings []row }
		extra strs
		own   map[string]strs
		patch map[string][]string
	)
	if err := read(table, &t); err != nil {
		return false, err
	}
	if more != "" {
		if err := read(more, &extra); err != nil {
			return false, err
		}
	}
	ownFile, patchFile := filepath.Join(dir, "own.json"), filepath.Join(dir, "patchkeys.json")
	if err := read(ownFile, &own); err != nil {
		return false, err
	}
	if err := read(patchFile, &patch); err != nil {
		return false, err
	}
	if err := check(t.Strings, extra); err != nil {
		return false, fmt.Errorf("%s: %w", table, err)
	}

	languages := allLanguages()
	missing := strs{}
	count, added, changed := 0, 0, 0
	inTable := map[string]bool{}
	for i := range t.Strings {
		r := &t.Strings[i]
		merged, isNew, differs := merge(r, own, extra[r.name()], languages)
		switch {
		case isNew:
			added++
			fmt.Fprintf(out, "new      %s: %s\n", r.name(), r.Text["en"])
		case len(differs) != 0:
			changed++
			fmt.Fprintf(out, "changed  %s: %s\n", r.name(), strings.Join(differs, " "))
		}
		var lack []string
		for _, l := range languages {
			if merged[l] == "" {
				lack = append(lack, l)
			}
		}
		if len(lack) != 0 {
			fmt.Fprintf(out, "missing  %s: %s\n", r.name(), strings.Join(lack, " "))
			ask := texts{"en": r.Text["en"]}
			for _, l := range lack {
				ask[l] = ""
			}
			missing[r.name()] = ask
			count += len(lack)
		}
		for pack, key := range r.Keys {
			inTable[pack+"/"+key] = true
			if own[pack] == nil {
				own[pack] = strs{}
			}
			own[pack][key] = merged
			if !slices.Contains(patch[pack], key) {
				patch[pack] = append(patch[pack], key)
			}
		}
	}
	for _, key := range sortedKeys(own[nameOf]) {
		if strings.HasPrefix(key, "Pluma.Music.") && !inTable[nameOf+"/"+key] {
			fmt.Fprintf(out, "not in the table  %s\n", key)
		}
	}
	fmt.Fprintf(out, "%d strings: %d new, %d changed, %d translations missing\n", len(t.Strings), added, changed, count)

	if todo != "" {
		if err := os.WriteFile(todo, marshal(missing), 0o600); err != nil {
			return false, err
		}
	}
	if !write {
		return added == 0 && changed == 0 && count == 0, nil
	}
	if count != 0 {
		return false, errors.New("translations are missing, nothing is written")
	}
	for pack := range patch {
		sort.Strings(patch[pack])
	}
	if err := os.WriteFile(ownFile, marshalPacks(own), 0o644); err != nil { //nolint:gosec // a file of the repository
		return false, err
	}
	return true, os.WriteFile(patchFile, marshalPacks(patch), 0o644) //nolint:gosec // as above
}

// merge is the string of r in every language there is a text for: the
// table's, then -more's, then the server's own, which stand only while the
// English is the same. differs are the languages the server has another text
// of the table in, isNew a string some pack does not have.
func merge(r *row, own map[string]strs, extra texts, languages []string) (merged texts, isNew bool, differs []string) {
	merged = texts{}
	differ := map[string]bool{}
	for pack, key := range r.Keys {
		have := own[pack][key]
		if have == nil {
			isNew = true
			continue
		}
		for l, v := range r.Text {
			differ[l] = differ[l] || have[l] != v
		}
		if have["en"] != r.Text["en"] {
			continue
		}
		for l, v := range have {
			merged[l] = v
		}
	}
	for l, d := range differ {
		if d {
			differs = append(differs, l)
		}
	}
	sort.Strings(differs)
	for _, from := range []texts{extra, r.Text} {
		for _, l := range languages {
			if from[l] != "" {
				merged[l] = from[l]
			}
		}
	}
	return merged, isNew, differs
}

// check fails for a table that cannot be carried over: a string without a
// key for some pack or without English, a key twice, a language no pack has,
// a translation of no string.
func check(rows []row, extra strs) error {
	if len(rows) == 0 {
		return errors.New("no strings")
	}
	languages := allLanguages()
	seen, names := map[string]bool{}, map[string]bool{}
	for i := range rows {
		r := &rows[i]
		for _, pack := range langpack.Packs {
			key := r.Keys[pack]
			if key == "" {
				return fmt.Errorf("string %d (%s) has no key of %s", i, r.name(), pack)
			}
			if seen[pack+"/"+key] {
				return fmt.Errorf("%s has the key %s twice", pack, key)
			}
			seen[pack+"/"+key] = true
		}
		if len(r.Keys) != len(langpack.Packs) {
			return fmt.Errorf("%s has the key of a pack there is not", r.name())
		}
		if r.Text["en"] == "" {
			return fmt.Errorf("%s has no English", r.name())
		}
		for l := range r.Text {
			if !slices.Contains(languages, l) {
				return fmt.Errorf("%s has a text in %q, a language of no pack", r.name(), l)
			}
		}
		names[r.name()] = true
	}
	for name, t := range extra {
		if !names[name] {
			return fmt.Errorf("a translation of %s, which the table does not have", name)
		}
		for l := range t {
			if !slices.Contains(languages, l) {
				return fmt.Errorf("a translation of %s into %q, a language of no pack", name, l)
			}
		}
	}
	return nil
}

// allLanguages are the languages of Telegram's packs.
func allLanguages() []string {
	var all []string
	for _, langs := range langpack.PackLanguages() {
		all = append(all, langs...)
	}
	sort.Strings(all)
	return slices.Compact(all)
}

func read(file string, v any) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// marshal is v as the files of pkg/langpack are written.
func marshal(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err) // maps of strings always encode
	}
	return b.Bytes()
}

// marshalPacks is marshal with the packs in the order of the files.
func marshalPacks[V any](packs map[string]V) []byte {
	order := []string{"android", "ios", "tdesktop", "webk", "macos"}
	var b bytes.Buffer
	b.WriteString("{")
	sep := "\n"
	for _, pack := range order {
		v, ok := packs[pack]
		if !ok {
			continue
		}
		body := strings.TrimSuffix(string(marshal(v)), "\n")
		b.WriteString(sep + `  "` + pack + `": ` + strings.ReplaceAll(body, "\n", "\n  "))
		sep = ",\n"
	}
	b.WriteString("\n}\n")
	return b.Bytes()
}
