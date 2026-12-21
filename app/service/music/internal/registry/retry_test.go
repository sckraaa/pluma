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

package registry

import (
	"errors"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// TestRetrying: a deadlock or a duplicate key is tried again, up to
// maxAttempts in all; any other error is returned at once.
func TestRetrying(t *testing.T) {
	for _, c := range []struct {
		name  string
		err   error
		calls int
	}{
		{"deadlock", &mysql.MySQLError{Number: 1213}, maxAttempts},
		{"lock wait", &mysql.MySQLError{Number: 1205}, maxAttempts},
		{"duplicate", &mysql.MySQLError{Number: 1062}, maxAttempts},
		{"other", errors.New("connection refused"), 1},
	} {
		calls := 0
		_, err := retrying(func() (int64, error) {
			calls++
			return 0, c.err
		})
		if !errors.Is(err, c.err) || calls != c.calls {
			t.Errorf("%s: %v after %d calls, want %d", c.name, err, calls, c.calls)
		}
	}
	calls := 0
	id, err := retrying(func() (int64, error) {
		calls++
		if calls == 1 {
			return 0, &mysql.MySQLError{Number: 1213}
		}
		return 7, nil
	})
	if id != 7 || err != nil || calls != 2 {
		t.Errorf("after a deadlock: %d, %v, %d calls", id, err, calls)
	}
}
