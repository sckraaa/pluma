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

package textentity

import (
	"strings"

	"github.com/nyaruka/phonenumbers"
)

// Phone numbers.
//
// Telegram's server marks them (messageEntityPhone, "phone_number" among the
// entities a bot receives, core.telegram.org/bots/api#messageentity, with
// "+1-212-555-0123" as the example), but neither its rules nor a client's
// copy of them are public: tdlib leaves them out ("TODO
// find_phone_numbers"). These rules are ours, made to link what a person
// writes as a phone number and nothing else:
//
//   - a number is digits with separators between them (a space, a hyphen
//     or parentheses, at most three in a row), 7 to 15 digits (E.164),
//     optionally after a "+"; not dots, which dates are written with;
//   - it does not follow a letter, a digit or one of + - _ . , / \ @ # $ %
//     & = (so neither a word, a decimal fraction nor a path), nor is it
//     followed by a letter, a digit, one of _ - + / @, or a sign and a
//     digit (a time, a fraction);
//   - libphonenumber must hold it valid: a number with "+" for its country,
//     one without for the sender's region (Options.PhoneRegion), as the
//     sender writes the numbers of his country;
//   - of a run of digit groups the longest valid number from its start is
//     taken, so that two numbers apart by a space are two.

const (
	minPhoneDigits = 7
	maxPhoneDigits = 15
	maxSeparators  = 3
)

func isPhoneSeparator(c byte) bool {
	return c == ' ' || c == '-' || c == '(' || c == ')'
}

// findPhones returns the phone numbers of text; region is asked for the
// region of numbers without "+", nil for none.
func findPhones(text string, region func() string) [][2]int {
	var found [][2]int
	for p := 0; p < len(text); {
		c := text[p]
		if !isDigit(c) && c != '+' && c != '(' {
			p++
			continue
		}
		if prev := runeBefore(text, p); isWordCharacter(prev) || strings.ContainsRune("+-_.,/\\@#$%&=", prev) {
			p = skipGroup(text, p)
			continue
		}
		begin, end, ok := phoneAt(text, p, region)
		if !ok {
			p = skipGroup(text, p)
			continue
		}
		found = append(found, [2]int{begin, end})
		p = end
	}
	return found
}

// skipGroup returns the end of the digit group at text[p], past a leading
// "+" or "(": the next group may start a number of its own.
func skipGroup(text string, p int) int {
	if !isDigit(text[p]) {
		p++
	}
	for p < len(text) && isDigit(text[p]) {
		p++
	}
	return p
}

// phoneAt returns the phone number that starts at text[p], which is a
// digit, a "+" or a "(".
func phoneAt(text string, p int, region func() string) (int, int, bool) {
	begin := p
	international := text[p] == '+'
	if international {
		p++
	}
	// The run of digits and separators, and the ends of its digit groups
	// before a space: the places a number may end at.
	var ends []int
	last, digits, separators, overflow := 0, 0, 0, false
	for ; p < len(text); p++ {
		c := text[p]
		if isDigit(c) {
			if digits == maxPhoneDigits {
				overflow = true
				break
			}
			digits++
			separators = 0
			last = p + 1
			if last < len(text) && text[last] == ' ' {
				ends = append(ends, last)
			}
			continue
		}
		if !isPhoneSeparator(c) || international && digits == 0 && c != ' ' && c != '(' {
			break
		}
		separators++
		if separators > maxSeparators {
			break
		}
	}
	if last == 0 {
		return 0, 0, false
	}
	if !overflow {
		// The run's last digit must end the number cleanly; a number
		// glued to a word is no number, nor is any part of it.
		if !endsNumber(text, last) {
			return 0, 0, false
		}
		if len(ends) == 0 || ends[len(ends)-1] != last {
			ends = append(ends, last)
		}
	}
	for i := len(ends) - 1; i >= 0; i-- {
		if start, ok := balanced(text, begin, ends[i]); ok && validPhone(text[start:ends[i]], international, region) {
			return start, ends[i], true
		}
	}
	return 0, 0, false
}

// endsNumber tells whether a number may end at text[end]: not before a
// letter, a digit or one of _ - + / @, nor before a sign and a digit (a
// time, a decimal fraction).
func endsNumber(text string, end int) bool {
	next := runeAt(text, end)
	if next == 0 {
		return true
	}
	if isWordCharacter(next) || strings.ContainsRune("_-+/@", next) {
		return false
	}
	return isPhoneSeparator(text[end]) || end+1 == len(text) || !isDigit(text[end+1])
}

// balanced returns the start of text[start:end] without a "(" that has no
// pair, and whether its parentheses are balanced then.
func balanced(text string, start, end int) (int, bool) {
	open := 0
	for i := start; i < end; i++ {
		switch text[i] {
		case '(':
			open++
		case ')':
			open--
			if open < 0 {
				return 0, false
			}
		}
	}
	if open == 1 && text[start] == '(' {
		start++
		open = 0
	}
	return start, open == 0
}

// validPhone tells whether number is a valid phone number: with "+" for
// its country, without for region.
func validPhone(number string, international bool, region func() string) bool {
	digits := 0
	for i := 0; i < len(number); i++ {
		if isDigit(number[i]) {
			digits++
		}
	}
	if digits < minPhoneDigits || digits > maxPhoneDigits {
		return false
	}
	if international {
		n, err := phonenumbers.Parse(number, "")
		return err == nil && phonenumbers.IsValidNumber(n)
	}
	if region == nil {
		return false
	}
	r := region()
	if r == "" {
		return false
	}
	n, err := phonenumbers.Parse(number, r)
	return err == nil && phonenumbers.IsValidNumberForRegion(n, r)
}
