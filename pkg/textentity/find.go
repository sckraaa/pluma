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

// Package textentity finds the entities the server adds to the text of a
// message: mentions, hashtags, cashtags, bot commands, links, e-mail
// addresses, phone numbers and bank card numbers.
//
// The server makes them, not the clients: "the server will automatically
// generate entities for URLs, hashtags, emails, bot commands, etc."
// (core.telegram.org/api/entities). Clients show what the message carries.
// Android, Desktop and Web K draw a tel: link only from messageEntityPhone
// (DrKLO/Telegram 7be672ea MessageObject.java:8568-8573, its own phone
// search addPhoneLinks being commented out at 8156-8172; tdesktop 157f5cfc
// api/api_text_entities.cpp:200, lib_ui text_entity.cpp:1668 finding no
// phones; tweb aa74832e wrapRichText.ts:488-497, parseEntities.ts finding no
// phones), so a number the server leaves alone stays plain text there.
//
// The rules of every kind but phone numbers and links are those of tdlib
// (td/telegram/MessageEntity.cpp at e894536b: match_mentions, find_mentions,
// match_bot_commands, match_hashtags, match_cashtags,
// match_bank_card_numbers, is_valid_bank_card, is_email_address,
// find_entities, merge_new_entities), the open implementation of what the
// server does with an outgoing text. tdlib finds no phone numbers
// ("TODO find_phone_numbers", find_entities), and Telegram's own rules for
// them are not published: see phone.go. Links are found by xurls as
// before; only e-mail addresses among them are told apart now.
//
// Offsets and lengths are in UTF-16 code units, as the API counts them.
package textentity

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"mvdan.cc/xurls/v2"
)

// Kind is the kind of an entity found in a text.
type Kind int

// The kinds, in the order tdlib's find_entities adds them; a tie of two
// entities of the same range goes to the earlier kind.
const (
	Mention Kind = iota
	BotCommand
	Hashtag
	Cashtag
	Phone
	BankCard
	URL
	Email
)

// Entity is an entity found in a text.
type Entity struct {
	Kind Kind
	// Offset and Length are in UTF-16 code units.
	Offset int32
	Length int32
	// Text is the text of the entity, "@name" for a mention.
	Text string
}

// Options tell what to look for beyond what every text gets.
type Options struct {
	// BotCommands tells whether a text may hold bot commands: tdlib finds
	// them only in a chat with a bot (skip_bot_commands). It is asked
	// once, and only if the text has a command; nil means no commands.
	BotCommands func() bool
	// PhoneRegion is the ISO 3166 region whose national numbers the text
	// may hold, such as "RU": the sender's (see phone.go). It is asked
	// once, and only if the text has a number not in international
	// format; nil or "" means international numbers only.
	PhoneRegion func() string
}

// span is a found entity in byte offsets of the text.
type span struct {
	kind       Kind
	start, end int
}

// Find returns the entities of text, sorted by offset and not intersecting
// one another.
func Find(text string, opt Options) []Entity {
	var spans []span
	add := func(kind Kind, found [][2]int) {
		for _, f := range found {
			spans = append(spans, span{kind: kind, start: f[0], end: f[1]})
		}
	}
	add(Mention, findMentions(text))
	if commands := matchBotCommands(text); len(commands) > 0 && opt.BotCommands != nil && opt.BotCommands() {
		add(BotCommand, commands)
	}
	add(Hashtag, matchHashtags(text))
	add(Cashtag, matchCashtags(text))
	add(Phone, findPhones(text, once(opt.PhoneRegion)))
	add(BankCard, findBankCards(text))
	for _, u := range xurls.Relaxed().FindAllStringIndex(text, -1) {
		s := span{kind: URL, start: u[0], end: u[1]}
		switch link := text[u[0]:u[1]]; {
		case isEmailAddress(link):
			s.kind = Email
		case strings.HasPrefix(link, "mailto:") && isEmailAddress(link[len("mailto:"):]):
			s.kind, s.start = Email, s.start+len("mailto:")
		}
		spans = append(spans, s)
	}
	if len(spans) == 0 {
		return nil
	}

	// sort_entities and remove_intersecting_entities of tdlib: by offset,
	// the longer one first, then by kind; one that starts inside an
	// earlier one is dropped.
	sort.SliceStable(spans, func(i, j int) bool {
		a, b := spans[i], spans[j]
		if a.start != b.start {
			return a.start < b.start
		}
		if a.end != b.end {
			return a.end > b.end
		}
		return a.kind < b.kind
	})
	utf16At := utf16Offsets(text)
	entities := make([]Entity, 0, len(spans))
	last := 0
	for _, s := range spans {
		if s.start < last {
			continue
		}
		last = s.end
		entities = append(entities, Entity{
			Kind:   s.kind,
			Offset: int32(utf16At[s.start]),
			Length: int32(utf16At[s.end] - utf16At[s.start]),
			Text:   text[s.start:s.end],
		})
	}
	return entities
}

// once returns f that asks f only on the first call; nil for nil.
func once(f func() string) func() string {
	if f == nil {
		return nil
	}
	var (
		asked bool
		v     string
	)
	return func() string {
		if !asked {
			asked, v = true, f()
		}
		return v
	}
}

// utf16Offsets returns the UTF-16 offset of every byte offset of text that
// starts a character, and of its end.
func utf16Offsets(text string) []int {
	at := make([]int, len(text)+1)
	n := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		for k := 0; k < size; k++ {
			at[i+k] = n
		}
		i += size
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	at[len(text)] = n
	return at
}

// runeBefore returns the character that ends text[:i], 0 at the start.
func runeBefore(text string, i int) rune {
	if i == 0 {
		return 0
	}
	r, _ := utf8.DecodeLastRuneInString(text[:i])
	return r
}

// runeAt returns the character at text[i:], 0 at the end.
func runeAt(text string, i int) rune {
	if i >= len(text) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(text[i:])
	return r
}

// The categories of tdlib's get_unicode_simple_category (tdutils
// unicode.cpp): Letter is L*, DecimalNumber is Nd, Number is Nl and No.
func isLetter(r rune) bool        { return unicode.IsLetter(r) }
func isDecimalNumber(r rune) bool { return unicode.Is(unicode.Nd, r) }
func isNumber(r rune) bool        { return unicode.Is(unicode.Nl, r) || unicode.Is(unicode.No, r) }

func isWordCharacter(r rune) bool {
	return isLetter(r) || isDecimalNumber(r) || isNumber(r) || r == '_'
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isAlphaDigit(c byte) bool {
	return isDigit(c) || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

func isAlphaDigitOrUnderscore(c byte) bool { return isAlphaDigit(c) || c == '_' }

func isAlphaDigitOrUnderscoreOrMinus(c byte) bool { return isAlphaDigitOrUnderscore(c) || c == '-' }

func isHashtagLetter(r rune) bool {
	if r == '_' || r == 0x200c || r == 0xb7 || (0xd80 <= r && r <= 0xdff) {
		return true
	}
	return isLetter(r) || isDecimalNumber(r)
}

// validShortUsernames are the names under four characters a mention may
// have (get_valid_short_usernames).
var validShortUsernames = map[string]bool{"gif": true, "vid": true, "pic": true}

// findMentions is find_mentions: /(?<=\B)@([a-zA-Z0-9_]{2,32})(?=\b)/u,
// and names under four characters only of the short ones.
func findMentions(text string) [][2]int {
	var found [][2]int
	for p := 0; ; {
		k := strings.IndexByte(text[p:], '@')
		if k < 0 {
			break
		}
		p += k
		if isWordCharacter(runeBefore(text, p)) {
			p++
			continue
		}
		p++
		begin := p
		for p < len(text) && isAlphaDigitOrUnderscore(text[p]) {
			p++
		}
		if size := p - begin; size < 2 || size > 32 {
			continue
		}
		if isWordCharacter(runeAt(text, p)) {
			continue
		}
		if name := text[begin:p]; len(name) < 4 && !validShortUsernames[strings.ToLower(name)] {
			continue
		}
		found = append(found, [2]int{begin - 1, p})
	}
	return found
}

// matchBotCommands is match_bot_commands:
// /(?<!\b|[\/<>])\/([a-zA-Z0-9_]{1,64})(?:@([a-zA-Z0-9_]{3,32}))?(?!\B|[\/<>])/u.
func matchBotCommands(text string) [][2]int {
	notAround := func(r rune) bool { return isWordCharacter(r) || r == '/' || r == '<' || r == '>' }
	var found [][2]int
	for p := 0; ; {
		k := strings.IndexByte(text[p:], '/')
		if k < 0 {
			break
		}
		p += k
		if notAround(runeBefore(text, p)) {
			p++
			continue
		}
		p++
		begin := p
		for p < len(text) && isAlphaDigitOrUnderscore(text[p]) {
			p++
		}
		end := p
		if size := end - begin; size < 1 || size > 64 {
			continue
		}
		if p < len(text) && text[p] == '@' {
			p++
			name := p
			for p < len(text) && isAlphaDigitOrUnderscore(text[p]) {
				p++
			}
			if size := p - name; size < 3 || size > 32 {
				continue
			}
			end = p
		}
		if notAround(runeAt(text, p)) {
			continue
		}
		found = append(found, [2]int{begin - 1, end})
	}
	return found
}

// matchHashtags is match_hashtags:
// /(?<=^|[^hashtag_letter])#([hashtag_letter]{1,256})(?:@([a-zA-Z0-9_]{3,32}))?(?![hashtag_letter]*#)/u
// with at least one letter.
func matchHashtags(text string) [][2]int {
	var found [][2]int
	for p := 0; ; {
		k := strings.IndexByte(text[p:], '#')
		if k < 0 {
			break
		}
		p += k
		if isHashtagLetter(runeBefore(text, p)) {
			p++
			continue
		}
		p++
		begin := p
		size, end, wasLetter := 0, -1, false
		for p < len(text) {
			r, n := utf8.DecodeRuneInString(text[p:])
			if !isHashtagLetter(r) {
				break
			}
			p += n
			if size == 255 {
				end = p
			}
			if size != 256 {
				wasLetter = wasLetter || isLetter(r)
				size++
			}
		}
		if end < 0 {
			end = p
		}
		if size < 1 {
			continue
		}
		if end == p && p < len(text) && text[p] == '@' {
			name := p + 1
			for name < len(text) && name-p < 33 && isAlphaDigitOrUnderscore(text[name]) {
				name++
			}
			if name-p-1 >= 3 {
				p, end = name, name
			}
		}
		if p < len(text) && text[p] == '#' {
			continue
		}
		if !wasLetter {
			continue
		}
		found = append(found, [2]int{begin - 1, end})
	}
	return found
}

// matchCashtags is match_cashtags:
// /(?<=^|[^$hashtag_letter])\$(1INCH|[A-Z]{1,8})(?:@([a-zA-Z0-9_]{3,32}))?(?![$hashtag_letter])/u.
func matchCashtags(text string) [][2]int {
	var found [][2]int
	for p := 0; ; {
		k := strings.IndexByte(text[p:], '$')
		if k < 0 {
			break
		}
		p += k
		if prev := runeBefore(text, p); isHashtagLetter(prev) || prev == '$' {
			p++
			continue
		}
		p++
		begin := p
		if strings.HasPrefix(text[p:], "1INCH") {
			p += len("1INCH")
		} else {
			for p < len(text) && 'A' <= text[p] && text[p] <= 'Z' {
				p++
			}
		}
		end := p
		if size := end - begin; size < 1 || size > 8 {
			continue
		}
		if p < len(text) && text[p] == '@' {
			name := p + 1
			for name < len(text) && isAlphaDigitOrUnderscore(text[name]) {
				name++
			}
			if size := name - p - 1; size >= 3 && size <= 32 {
				p, end = name, name
			}
		}
		if end != len(text) {
			if next := runeAt(text, p); isHashtagLetter(next) || next == '$' {
				continue
			}
		}
		found = append(found, [2]int{begin - 1, end})
	}
	return found
}

// findBankCards is find_bank_card_numbers:
// /(?<=^|[^+_\pL\d-.,])[\d -]{13,}([^_\pL\d-]|$)/ with the checks of
// is_valid_bank_card.
func findBankCards(text string) [][2]int {
	inNumber := func(c byte) bool { return isDigit(c) || c == ' ' || c == '-' }
	var found [][2]int
	for p := 0; ; {
		for p < len(text) && !isDigit(text[p]) {
			p++
		}
		if p == len(text) {
			break
		}
		if prev := runeBefore(text, p); prev == '.' || prev == ',' || prev == '+' || prev == '-' || prev == '_' || isLetter(prev) {
			for p < len(text) && inNumber(text[p]) {
				p++
			}
			continue
		}
		begin := p
		digits := 0
		for p < len(text) && inNumber(text[p]) {
			if text[p] == ' ' && digits >= 16 && digits <= 19 && digits == p-begin {
				// a continuous card number
				break
			}
			if isDigit(text[p]) {
				digits++
			}
			p++
		}
		if digits < 13 || digits > 19 {
			continue
		}
		end := p
		for !isDigit(text[end-1]) {
			end--
		}
		if end-begin > 2*digits-1 {
			continue
		}
		if end != len(text) {
			if next := runeAt(text, end); next == '-' || next == '_' || isLetter(next) {
				continue
			}
		}
		if isValidBankCard(text[begin:end]) {
			found = append(found, [2]int{begin, end})
		}
	}
	return found
}

// isValidBankCard is is_valid_bank_card: the Luhn checksum and the length
// of the card's network.
func isValidBankCard(number string) bool {
	digits := make([]int, 0, 19)
	for i := 0; i < len(number); i++ {
		if isDigit(number[i]) {
			digits = append(digits, int(number[i]-'0'))
		}
	}
	n := len(digits)
	sum := 0
	for i := n; i > 0; i-- {
		d := digits[i-1]
		if (n-i)%2 == 0 {
			sum += d
		} else if d < 5 {
			sum += 2 * d
		} else {
			sum += 2*d - 9
		}
	}
	if sum%10 != 0 {
		return false
	}
	prefix1 := digits[0]
	prefix2 := prefix1*10 + digits[1]
	prefix4 := (prefix2*10+digits[2])*10 + digits[3]
	switch {
	case prefix1 == 4: // Visa
		return n == 13 || n == 16 || n == 18 || n == 19
	case (51 <= prefix2 && prefix2 <= 55) || (2221 <= prefix4 && prefix4 <= 2720): // Mastercard
		return n == 16
	case prefix2 == 34 || prefix2 == 37: // American Express
		return n == 15
	case prefix2 == 62 || prefix2 == 81: // UnionPay
		return n >= 16
	case 2200 <= prefix4 && prefix4 <= 2204: // MIR
		return n == 16
	}
	return true
}

// isEmailAddress is is_email_address:
// /^([a-z0-9_-]{0,26}[.+]){0,10}[a-z0-9_-]{1,35}@(([a-z0-9][a-z0-9_-]{0,28})?[a-z0-9][.]){1,6}[a-z]{2,8}$/i.
func isEmailAddress(s string) bool {
	at := strings.IndexByte(s, '@')
	if at < 0 {
		return false
	}
	user, domain := s[:at], s[at+1:]
	if domain == "" {
		return false
	}

	prev, parts := 0, 0
	for i := 0; i < len(user); i++ {
		if user[i] == '.' || user[i] == '+' {
			if i-prev >= 27 {
				return false
			}
			parts++
			prev = i + 1
		} else if !isAlphaDigitOrUnderscoreOrMinus(user[i]) {
			return false
		}
	}
	parts++
	if parts >= 12 {
		return false
	}
	if last := len(user) - prev; last == 0 || last >= 36 {
		return false
	}

	labels := strings.Split(domain, ".")
	if len(labels) <= 1 || len(labels) > 7 {
		return false
	}
	tld := labels[len(labels)-1]
	if len(tld) <= 1 || len(tld) >= 9 {
		return false
	}
	for i := 0; i < len(tld); i++ {
		if c := tld[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	for _, label := range labels[:len(labels)-1] {
		if label == "" || len(label) >= 31 {
			return false
		}
		for i := 0; i < len(label); i++ {
			if !isAlphaDigitOrUnderscoreOrMinus(label[i]) {
				return false
			}
		}
		if !isAlphaDigit(label[0]) || !isAlphaDigit(label[len(label)-1]) {
			return false
		}
	}
	return true
}
