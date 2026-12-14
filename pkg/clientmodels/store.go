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

package clientmodels

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Kind is what a model is for.
type Kind string

const (
	Speech Kind = "speech" // messages.getTranscriptionModels
	Voip   Kind = "voip"   // messages.getVoipModels
)

// Model is a stored file of a line.
type Model struct {
	Kind       Kind
	Line       string // what the file replaces and is replaced by
	MinVersion int32  // the first version of the client's library that reads it
	Position   int    // the place of the line in the answer
	FileName   string
	Languages  []string
	SHA256     string
	DocumentID int64
}

// Select returns what a client with the library of version takes: of every
// line the newest file it reads, in the order of the lines.
func Select(all []Model, version int32) []Model {
	var out []Model
	at := map[string]int{}
	for _, m := range all {
		if m.MinVersion > version {
			continue
		}
		i, ok := at[m.Line]
		switch {
		case !ok:
			at[m.Line] = len(out)
			out = append(out, m)
		case m.MinVersion > out[i].MinVersion:
			out[i] = m
		}
	}
	return out
}

// Store keeps the models in MySQL (migrate-20261204-client-models.sql).
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// List returns the models of kind in the order of the lines.
func (s *Store) List(ctx context.Context, kind Kind) ([]Model, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT kind, line, min_version, position, file_name, languages, sha256, document_id FROM client_models WHERE kind = ? ORDER BY position, line, min_version", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Model
	for rows.Next() {
		var (
			m    Model
			lang []byte
		)
		if err = rows.Scan(&m.Kind, &m.Line, &m.MinVersion, &m.Position, &m.FileName, &lang, &m.SHA256, &m.DocumentID); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(lang, &m.Languages); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Replace puts models in place of all stored ones.
func (s *Store) Replace(ctx context.Context, models []Model) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "DELETE FROM client_models"); err != nil {
		return err
	}
	for _, m := range models {
		lang, err := json.Marshal(append([]string{}, m.Languages...))
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx,
			"INSERT INTO client_models (kind, line, min_version, position, file_name, languages, sha256, document_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			m.Kind, m.Line, m.MinVersion, m.Position, m.FileName, lang, m.SHA256, m.DocumentID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
