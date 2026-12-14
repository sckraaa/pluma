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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/clientmodels"
)

type memModels struct{ rows []clientmodels.Model }

func (m *memModels) List(_ context.Context, kind clientmodels.Kind) ([]clientmodels.Model, error) {
	var out []clientmodels.Model
	for _, x := range m.rows {
		if x.Kind == kind {
			out = append(out, x)
		}
	}
	return out, nil
}

func (m *memModels) Replace(_ context.Context, rows []clientmodels.Model) error {
	m.rows = rows
	return nil
}

type memDocuments struct{ docs []*mtproto.Document }

func (m *memDocuments) Import(_ context.Context, doc *mtproto.Document, _ []byte, _ map[string][]byte, _ int64) (*mtproto.Document, error) {
	doc.Id = int64(len(m.docs) + 1)
	m.docs = append(m.docs, doc)
	return doc, nil
}

// The files are fetched once, checked, and stored once; a file that is not
// the one of the manifest stops the import before the rows change.
func TestModels(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer srv.Close()
	file := func(kind clientmodels.Kind, name string) clientmodels.File {
		sum := sha256.Sum256([]byte("/" + name))
		return clientmodels.File{Kind: kind, Line: name, MinVersion: 1, URL: srv.URL + "/" + name, Name: name, Size: int64(len(name) + 1), SHA256: hex.EncodeToString(sum[:])}
	}
	files := []clientmodels.File{file(clientmodels.Speech, "a.gz"), file(clientmodels.Voip, "b.bin")}
	dir := t.TempDir()
	ctx := context.Background()
	for range 2 {
		if err := fetchModels(ctx, files, dir, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	if requests != 2 {
		t.Errorf("%d requests, want each file once", requests)
	}
	store, docs := &memModels{}, &memDocuments{}
	for range 2 {
		if err := importModels(ctx, files, dir, store, docs, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	if len(docs.docs) != 2 || docs.docs[0].GetMimeType() != "application/gzip" || len(store.rows) != 2 || store.rows[1].DocumentID != 2 {
		t.Errorf("documents %v, rows %+v", docs.docs, store.rows)
	}
	bad := files[0]
	bad.SHA256 = files[1].SHA256
	if err := fetchModels(ctx, []clientmodels.File{bad}, t.TempDir(), io.Discard); err == nil {
		t.Error("a file with another sum is taken")
	}
}
