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

package appreleases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/teamgram-server/pkg/appreleases"
	"github.com/teamgram/teamgram-server/pkg/testinfra"
)

const macosMigration = "migrate-20261209-macos-releases.sql"

// TestMacOSReleasesMigration: the migration marks Pluma Desktop's macOS
// releases superseded, the rows without a feed, and no other; withdrawn rows
// stay withdrawn; Desktop's release stays current until the native app's
// first, which may take a build number Desktop had. It can run again.
func TestMacOSReleasesMigration(t *testing.T) {
	ctx := context.Background()
	files, err := testinfra.SchemaFilesBefore(macosMigration)
	if err != nil {
		t.Fatal(err)
	}
	old, err := testinfra.StartMySQL(ctx, testinfra.WithSchemaFiles(files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = old.Terminate(ctx) })
	conf := old.Config()
	db := sqlx.NewMySQL(&conf)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	const desktopFiles = `[{"name": "Pluma-7.0.9.00012-macos-universal.dmg", "kind": "installer", "arch": "universal", "size": 1, "sha256": ""}, {"name": "tmacupd12", "kind": "update", "arch": "universal", "size": 1, "sha256": ""}]`
	exec(`INSERT INTO app_releases (platform, version, build, files, notes_en, notes_ru, withdrawn, created_at) VALUES
		('macos', '7.0.9.00012', 12, ?, '', '', 0, 1),
		('macos', '7.0.9.00013', 13, ?, '', '', 1, 2),
		('linux', '7.0.9.00012', 12, '[{"name": "Pluma.tar.xz", "kind": "installer", "size": 1, "sha256": ""}]', '', '', 0, 1)`,
		desktopFiles, desktopFiles)

	path, err := testinfra.SchemaFile(macosMigration)
	if err != nil {
		t.Fatal(err)
	}
	for run := range 2 {
		if err = old.ApplySQLFile(ctx, path); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		var rows []struct {
			Platform   string `db:"platform"`
			Build      int32  `db:"build"`
			Withdrawn  bool   `db:"withdrawn"`
			Superseded bool   `db:"superseded"`
		}
		if err = db.QueryRowsPartial(ctx, &rows, "SELECT platform, build, withdrawn, superseded FROM app_releases ORDER BY platform, build, superseded"); err != nil {
			t.Fatal(err)
		}
		want := []struct {
			platform              string
			build                 int32
			withdrawn, superseded bool
		}{{"linux", 12, false, false}, {"macos", 12, false, true}, {"macos", 13, true, true}}
		if run == 1 {
			// The native release inserted after the first run.
			want = slices.Insert(want, 1, want[0])
			want[1].platform = "macos"
		}
		if len(rows) != len(want) {
			t.Fatalf("run %d: rows %+v", run, rows)
		}
		for i, w := range want {
			if r := rows[i]; r.Platform != w.platform || r.Build != w.build || r.Withdrawn != w.withdrawn || r.Superseded != w.superseded {
				t.Errorf("run %d: row %+v, want %+v", run, r, w)
			}
		}
		if run == 0 {
			if rel, err := appreleases.Current(ctx, db, appreleases.MacOS); err != nil || rel == nil || rel.Build != 12 || !rel.Superseded {
				t.Fatalf("Desktop's release is not current: %+v, %v", rel, err)
			}
			// The native app's first release, under Desktop's number 12.
			native := &appreleases.Release{Platform: appreleases.MacOS, Version: "13.4.0.00012", Build: 12, CreatedAt: 3,
				Files: []appreleases.File{{Name: "Pluma-13.4.0.00012.dmg", Kind: appreleases.KindInstaller},
					{Name: "Pluma-13.4.0.00012.zip", Kind: appreleases.KindUpdate}, {Name: appreleases.FeedName, Kind: appreleases.KindFeed}}}
			if err = appreleases.Insert(ctx, db, native); err != nil {
				t.Fatalf("the native release: %v", err)
			}
			again := *native
			if err = appreleases.Insert(ctx, db, &again); !errors.Is(err, appreleases.ErrExists) {
				t.Errorf("the native build again: %v", err)
			}
			if rel, err := appreleases.Current(ctx, db, appreleases.MacOS); err != nil || rel == nil || rel.Version != native.Version {
				t.Fatalf("the native release is not current: %+v, %v", rel, err)
			}
			// The second run must leave the native row alone.
			exec("DELETE FROM app_releases WHERE version = ?", native.Version)
			if err = appreleases.Insert(ctx, db, native); err != nil {
				t.Fatal(err)
			}
		}
	}
	if rel, err := appreleases.ByBuild(ctx, db, appreleases.MacOS, 12); err != nil || rel == nil || rel.Superseded || rel.Version != "13.4.0.00012" {
		t.Errorf("the native release after the second run: %+v, %v", rel, err)
	}
}
