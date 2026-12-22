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

// Package musicswitch is the switch of the Music section (ADR 0077 §11):
// off, on for everyone, or on for some users only.
package musicswitch

import (
	"errors"
	"strconv"
	"strings"
)

// errValue does not carry the value: a line meant for another variable may
// have come here.
var errValue = errors.New("want on, off or the ids of users separated by commas")

// Switch tells whom the section is on for. The zero Switch is off.
type Switch struct {
	all   bool
	users map[int64]bool
}

// Everyone is the switch that is on for everyone.
func Everyone() Switch { return Switch{all: true} }

// Users is the switch that is on for the users of ids only.
func Users(ids ...int64) Switch {
	s := Switch{users: make(map[int64]bool, len(ids))}
	for _, id := range ids {
		s.users[id] = true
	}
	return s
}

// Parse reads MUSIC_ENABLED: "on", "off" or nothing (off), or the ids of the
// users it is on for, separated by commas. Anything else is an error: a
// section left off by a misspelling would not show why.
func Parse(value string) (Switch, error) {
	switch value {
	case "on":
		return Everyone(), nil
	case "off", "":
		return Switch{}, nil
	}
	var ids []int64
	for _, field := range strings.Split(value, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(field), 10, 64)
		if err != nil || id <= 0 {
			return Switch{}, errValue
		}
		ids = append(ids, id)
	}
	return Users(ids...), nil
}

// On reports whether the section is on for the user of userID; for 0, a
// client that is not signed in, only when it is on for everyone.
func (s Switch) On(userID int64) bool {
	return s.all || s.users[userID]
}
