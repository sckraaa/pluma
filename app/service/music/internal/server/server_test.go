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

package server

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/teamgram/teamgram-server/app/service/music/internal/engine"
	"github.com/teamgram/teamgram-server/app/service/music/internal/registry"
	"github.com/teamgram/teamgram-server/app/service/music/internal/renditions"
	"github.com/teamgram/teamgram-server/app/service/music/internal/svc"
	"github.com/teamgram/teamgram-server/app/service/music/internal/watch"
	"github.com/teamgram/teamgram-server/pkg/musiclibrary"

	_ "github.com/go-sql-driver/mysql"
)

type noIds struct{}

func (noIds) NextId(context.Context) (int64, error) { return 1, nil }

// TestDestroy: the work beside the requests runs with the database away, and
// Destroy ends all of it.
func TestDestroy(t *testing.T) {
	db, err := sql.Open("mysql", "nobody@tcp(127.0.0.1:1)/none")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e, err := engine.New(engine.Config{URL: "http://127.0.0.1:1", User: "pluma", Password: "0123456789abcdef", Slots: 1, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	reg := registry.New(db, e, nil)
	files, err := renditions.New(renditions.Config{Dir: t.TempDir(), MaxBytes: 1 << 20, MaxFileBytes: 1 << 20, Wait: time.Second}, db, e, reg, noIds{})
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	s.svcCtx = &svc.ServiceContext{Engine: e, Registry: reg, Files: files, Watch: watch.New(watch.Canary{Query: "song", Every: time.Hour}, e, map[string]watch.Backend{"engine": e}), Library: musiclibrary.New(db)}
	s.startBackground()
	done := make(chan struct{})
	go func() {
		s.Destroy()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Destroy does not end")
	}
}
