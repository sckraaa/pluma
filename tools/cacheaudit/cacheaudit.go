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

// Package cacheaudit finds plain cache reads in the services whose keys box
// transactions delete after the commit (ADR 0021). Its test runs over the
// repository, so `go test ./tools/...` fails when one comes back.
//
// A load through CachedConn.QueryRow or QueryRows that read a row before a
// commit stores it after the writer deleted the key, and the entry stays
// wrong until it expires. The leased takes (QueryRowLeased,
// QueryRowsLeased) do not; and a plain take that meets a lease drops it and
// fills the key regardless, so every reader of such a key takes it leased.
//
// A read of a key nobody deletes is marked on the call's line, or on the
// line above it, with a comment
//
//	// cacheaudit:ok <reason>
//
// The reason is required.
package cacheaudit

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// Finding is a plain cache read.
type Finding struct {
	Pos  token.Position
	Call string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s:%d: %s: a plain cache read; use %sLeased", f.Pos.Filename, f.Pos.Line, f.Call, f.Call)
}

// plainReads are the takes of CachedConn without a lease.
var plainReads = map[string]bool{"QueryRow": true, "QueryRows": true}

const marker = "cacheaudit:ok"

// Check reports the plain reads through CachedConn in the Go files under
// dirs, relative to root; tests are skipped.
func Check(root string, dirs ...string) ([]Finding, error) {
	var findings []Finding
	fset := token.NewFileSet()
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			findings = append(findings, checkFile(fset, root, f)...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i].Pos, findings[j].Pos
		if a.Filename != b.Filename {
			return a.Filename < b.Filename
		}
		return a.Line < b.Line
	})
	return findings, nil
}

func checkFile(fset *token.FileSet, root string, f *ast.File) []Finding {
	// The first column of code on each line: a marker after code is about
	// its own line only, a marker alone on its line about the line below.
	code := map[int]int{}
	note := func(p token.Pos) {
		pos := fset.Position(p)
		if c, ok := code[pos.Line]; !ok || pos.Column < c {
			code[pos.Line] = pos.Column
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n.(type) {
		case nil, *ast.Comment, *ast.CommentGroup:
			return n != nil
		}
		note(n.Pos())
		note(n.End() - 1)
		return true
	})
	marked := map[int]bool{}
	for _, g := range f.Comments {
		for _, c := range g.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if reason, ok := strings.CutPrefix(text, marker); ok && strings.TrimSpace(reason) != "" {
				pos := fset.Position(c.Pos())
				marked[pos.Line] = true
				if col, ok := code[pos.Line]; !ok || col > pos.Column {
					marked[pos.Line+1] = true
				}
			}
		}
	}
	var findings []Finding
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || !plainReads[sel.Sel.Name] || !isCachedConn(sel.X) {
			return true
		}
		pos := fset.Position(call.Pos())
		if marked[pos.Line] {
			return true
		}
		if rel, err := filepath.Rel(root, pos.Filename); err == nil {
			pos.Filename = filepath.ToSlash(rel)
		}
		findings = append(findings, Finding{Pos: pos, Call: sel.Sel.Name})
		return true
	})
	return findings
}

// isCachedConn tells whether e names a CachedConn: the field or a variable
// of that name (d.CachedConn, c.svcCtx.Dao.CachedConn, CachedConn).
func isCachedConn(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == "CachedConn"
	case *ast.SelectorExpr:
		return x.Sel.Name == "CachedConn"
	}
	return false
}
