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
	"reflect"
	"strings"
	"testing"
)

// The cases of the matchers are tdlib's (test/message_entities.cpp at
// e894536b: mention, bot_command, hashtag, cashtag, bank_card_number,
// is_email_address).

func texts(text string, found [][2]int) []string {
	out := []string{}
	for _, f := range found {
		out = append(out, text[f[0]:f[1]])
	}
	return out
}

func checkMatcher(t *testing.T, name string, match func(string) [][2]int, text string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := texts(text, match(text)); !reflect.DeepEqual(got, want) {
		t.Errorf("%s(%q) = %q, want %q", name, text, got, want)
	}
}

func TestMentions(t *testing.T) {
	check := func(text string, want ...string) {
		t.Helper()
		checkMatcher(t, "mentions", findMentions, text, want...)
	}
	check("@mention", "@mention")
	check("@mention ", "@mention")
	check(" @mention", "@mention")
	check(" @mention ", "@mention")
	check("@abc @xyz @abc @xyz @xxx@yyy @ttt")
	check("@abcde @xyzxy @abcde @xyzxy @xxxxx@yyyyy @ttttt",
		"@abcde", "@xyzxy", "@abcde", "@xyzxy", "@xxxxx", "@ttttt")
	check("no@mention")
	check("@n")
	check("@abcdefghijklmnopqrstuvwxyz123456", "@abcdefghijklmnopqrstuvwxyz123456")
	check("@abcdefghijklmnopqrstuvwxyz1234567")
	check("нет@mention")
	check("@ya @gif @wiki @vid @bing @pic @bold @imdb @ImDb @coub @like @vote @giff @cap ya cap @y @yar @bingg @bin",
		"@gif", "@wiki", "@vid", "@bing", "@pic", "@bold", "@imdb", "@ImDb", "@coub", "@like", "@vote", "@giff", "@bingg")
	// Punctuation ends a name and is no part of it.
	check("hi @support, @admin.", "@support", "@admin")
	check(" @support", "@support")
}

func TestBotCommands(t *testing.T) {
	check := func(text string, want ...string) {
		t.Helper()
		checkMatcher(t, "bot commands", matchBotCommands, text, want...)
	}
	check("/abc", "/abc")
	check(" /abc", "/abc")
	check("/abc ", "/abc")
	check(" /abc ", "/abc")
	check("/a@abc", "/a@abc")
	check("/a@b")
	check("/@bfdsa")
	check("/test/")
}

func TestHashtags(t *testing.T) {
	check := func(text string, want ...string) {
		t.Helper()
		checkMatcher(t, "hashtags", matchHashtags, text, want...)
	}
	check("")
	check("#")
	check("##")
	check("###")
	check("#a", "#a")
	check(" #a", "#a")
	check("#a ", "#a")
	check(" #я ", "#я")
	check(" я#a ")
	check(" #a# ")
	check(" #123 ")
	check(" #123a ", "#123a")
	check(" #a123 ", "#a123")
	check(" #123a# ")
	check(" #" + strings.Repeat("1", 300))
	check(" #" + strings.Repeat("1", 256))
	check(" #" + strings.Repeat("1", 256) + "a ")
	check(" #"+strings.Repeat("1", 255)+"a", "#"+strings.Repeat("1", 255)+"a")
	check(" #"+strings.Repeat("1", 255)+"Я", "#"+strings.Repeat("1", 255)+"Я")
	check(" #" + strings.Repeat("1", 255) + "a" + strings.Repeat("b", 255) + "# ")
	check("#a#b #c #d", "#c", "#d")
	check("#test", "#test")
	check("#test@", "#test")
	check("#test@a", "#test")
	check("#test@ab", "#test")
	check("#test@abc", "#test@abc")
	check("#test@a-c", "#test")
	check("#test@abcdefghijabcdefghijabcdefghijab", "#test@abcdefghijabcdefghijabcdefghijab")
	check("#test@abcdefghijabcdefghijabcdefghijabc", "#test@abcdefghijabcdefghijabcdefghijab")
	check("#te·st", "#te·st")
	check("\U0001F604\U0001F604\U0001F604\U0001F604 \U0001F604\U0001F604\U0001F604#"+strings.Repeat("1", 200)+"ООО"+strings.Repeat("2", 200),
		"#"+strings.Repeat("1", 200)+"ООО"+strings.Repeat("2", 53))
	check("#a™", "#a")
	check("#a൹", "#a")
	check("#aඁං෴ก฿", "#aඁං෴ก")
	// Punctuation ends a hashtag and is no part of it.
	check("see #news.", "#news")
}

func TestCashtags(t *testing.T) {
	check := func(text string, want ...string) {
		t.Helper()
		checkMatcher(t, "cashtags", matchCashtags, text, want...)
	}
	for _, text := range []string{"", "$", "$$", "$$$", "$a", " $a", "$a ", " $я ", "$ab", "$abc", "$ABС", "$АBC", "$АВС",
		"$ABCDEFGHJ", "$ABCDEFGH1", " $$XYZ ", " $XYZ$ ", " $ABC1 ", " $1ABC ", " 1$ABC ", " А$ABC ",
		"$1INC", "$1inch", "$1INCHA", "$1INCHА", "$ABCඁ", "$ABCං", "$ABC෴", "$ABCก"} {
		check(text)
	}
	check("$A", "$A")
	check("$AB", "$AB")
	check("$ABC", "$ABC")
	check("$ABCD", "$ABCD")
	check("$ABCDE", "$ABCDE")
	check("$ABCDEF", "$ABCDEF")
	check("$ABCDEFG", "$ABCDEFG")
	check("$ABCDEFGH", "$ABCDEFGH")
	check(" $XYZ", "$XYZ")
	check("$XYZ ", "$XYZ")
	check(" $XYZ ", "$XYZ")
	check("$ABC$DEF $GHI $KLM", "$GHI", "$KLM")
	check("$TEST", "$TEST")
	check("$TEST@", "$TEST")
	check("$TEST@a", "$TEST")
	check("$TEST@ab", "$TEST")
	check("$TEST@abc", "$TEST@abc")
	check("$TEST@a-c", "$TEST")
	check("$TEST@abcdefghijabcdefghijabcdefghijab", "$TEST@abcdefghijabcdefghijabcdefghijab")
	check("$TEST@abcdefghijabcdefghijabcdefghijabc", "$TEST")
	check("$1INCH", "$1INCH")
	check("...$1INCH...", "$1INCH")
	check("$ABC™", "$ABC")
	check("™$ABC", "$ABC")
	check("™$ABC™", "$ABC")
	check("$ABC൹", "$ABC")
	check("$ABC฿", "$ABC")
}

func TestBankCards(t *testing.T) {
	check := func(text string, want ...string) {
		t.Helper()
		checkMatcher(t, "bank cards", findBankCards, text, want...)
	}
	for _, text := range []string{"", "123456789015", "1234567890120", "1234567890121", "1234567890122",
		"1234567890123", "1234567890124", "1234567890125", "1234567890126", "1234567890127", "1234567890129",
		"12345678901500910000", " - - - - 1 - -- 2 - - -- 34 - - - 56- - 7890150000  - - - -",
		"a1234567890128", "1234567890128a", "1234567890128а", "а1234567890128", "1234567890128_",
		"_1234567890128", "+1234567890128"} {
		check(text)
	}
	check("1234567890128", "1234567890128")
	check("12345678901500", "12345678901500")
	check("123456789012800", "123456789012800")
	check("1234567890151800", "1234567890151800")
	check("12345678901280000", "12345678901280000")
	check("123456789015009100", "123456789015009100")
	check("1234567890128000000", "1234567890128000000")
	check(" - - - - 1 - -- 234 - - 56- - 7890150000  - - - -", "1 - -- 234 - - 56- - 7890150000")
	check("4916-3385-0608-2832; 5280 9342 8317 1080 ;345936346788903",
		"4916-3385-0608-2832", "5280 9342 8317 1080", "345936346788903")
	check("4556728228023269, 4916141675244747020, 49161416752447470, 4556728228023269",
		"4556728228023269", "4916141675244747020", "4556728228023269")
	check("1234567890128/", "1234567890128")
	check("\"1234567890128", "1234567890128")
}

func TestIsEmailAddress(t *testing.T) {
	for text, want := range map[string]bool{
		"telegram.org": false, "security@telegram.org": true, "security.telegram.org": false, "": false, "@": false,
		"A@a.a.a.ab": true, "A@a.ab": true, "Test@aa.aa.aa.aa": true, "Test@test.abd": true, "a@a.a.a.ab": true,
		"test@test.abd": true, "test@test.com": true, "test.abd": false, "a.ab": false, "a.bc@d.ef": true,
	} {
		if got := isEmailAddress(text); got != want {
			t.Errorf("isEmailAddress(%q) = %v, want %v", text, got, want)
		}
	}

	badUsers := []string{"", "a.a.a.a.a.a.a.a.a.a.a.a", "+.+.+.+.+.+", "*.a.a", "a.*.a", "a.a.*", "a.a.",
		"a.a.abcdefghijklmnopqrstuvwxyz0123456789", "a.abcdefghijklmnopqrstuvwxyz0.a", "abcdefghijklmnopqrstuvwxyz0.a.a"}
	goodUsers := []string{"a.a.a.a.a.a.a.a.a.a.a", "a+a+a+a+a+a+a+a+a+a+a", "+.+.+.+.+._",
		"aozAQZ0-5-9_+-aozAQZ0-5-9_.aozAQZ0-5-9_.-._.+-", "a.a.a", "a.a.abcdefghijklmnopqrstuvwxyz012345678",
		"a.abcdefghijklmnopqrstuvwxyz.a", "a..a", "abcdefghijklmnopqrstuvwxyz.a.a", ".a.a"}
	badDomains := []string{"", ".", "abc", "localhost", "a.a.a.a.a.a.a.ab", ".......", "a.a.a.a.a.a+ab",
		"a+a.a.a.a.a.ab", "a.a.a.a.a.a.a", "a.a.a.a.a.a.abcdefghi", "a.a.a.a.a.a.ab0yz", "a.a.a.a.a.a.ab9yz",
		"a.a.a.a.a.a.ab-yz", "a.a.a.a.a.a.ab_yz", "a.a.a.a.a.a.ab*yz", ".ab", ".a.ab", "a..ab", "a.a.a..a.ab",
		".a.a.a.a.ab", "abcdefghijklmnopqrstuvwxyz01234.ab", "ab0cd.abd.aA*sd.0.9.0-9.ABOYZ",
		"ab*cd.abd.aAasd.0.9.0-9.ABOYZ", "ab0cd.abd.aAasd.0.9.0*9.ABOYZ", "*b0cd.ab_d.aA-sd.0.9.0-9.ABOYZ",
		"ab0c*.ab_d.aA-sd.0.9.0-9.ABOYZ", "ab0cd.ab_d.aA-sd.0.9.0-*.ABOYZ", "ab0cd.ab_d.aA-sd.0.9.*-9.ABOYZ",
		"-b0cd.ab_d.aA-sd.0.9.0-9.ABOYZ", "ab0c-.ab_d.aA-sd.0.9.0-9.ABOYZ", "ab0cd.ab_d.aA-sd.-.9.0-9.ABOYZ",
		"ab0cd.ab_d.aA-sd.0.9.--9.ABOYZ", "ab0cd.ab_d.aA-sd.0.9.0--.ABOYZ", "_b0cd.ab_d.aA-sd.0.9.0-9.ABOYZ",
		"ab0c_.ab_d.aA-sd.0.9.0-9.ABOYZ", "ab0cd.ab_d.aA-sd._.9.0-9.ABOYZ", "ab0cd.ab_d.aA-sd.0.9._-9.ABOYZ",
		"ab0cd.ab_d.aA-sd.0.9.0-_.ABOYZ", "-.ab_d.aA-sd.0.9.0-9.ABOYZ", "ab0cd.ab_d.-.0.9.0-9.ABOYZ",
		"ab0cd.ab_d.aA-sd.0.9.-.ABOYZ", "_.ab_d.aA-sd.0.9.0-9.ABOYZ", "ab0cd.ab_d._.0.9.0-9.ABOYZ",
		"ab0cd.ab_d.aA-sd.0.9._.ABOYZ"}
	goodDomains := []string{"a.a.a.a.a.a.ab", "a.a.a.a.a.a.abcdef", "a.a.a.a.a.a.aboyz", "a.a.a.a.a.a.ABOYZ",
		"a.a.a.a.a.a.AbOyZ", "abcdefghijklmnopqrstuvwxyz0123.ab", "ab0cd.ab_d.aA-sd.0.9.0-9.ABOYZ",
		"A.Z.aA-sd.a.z.0-9.ABOYZ"}
	check := func(text string, want bool) {
		t.Helper()
		if got := isEmailAddress(text); got != want {
			t.Errorf("isEmailAddress(%q) = %v, want %v", text, got, want)
		}
	}
	for _, users := range []struct {
		list []string
		good bool
	}{{badUsers, false}, {goodUsers, true}} {
		for _, user := range users.list {
			for _, domain := range badDomains {
				check(user+"@"+domain, false)
				check(user+domain, false)
			}
			for _, domain := range goodDomains {
				check(user+"@"+domain, users.good)
				check(user+domain, false)
			}
		}
	}
}

// region is the sender's region of the phone cases.
func region(r string) func() string { return func() string { return r } }

func TestPhones(t *testing.T) {
	for _, tc := range []struct {
		text   string
		region string
		want   []string
	}{
		{text: "+1-212-555-0123", want: []string{"+1-212-555-0123"}},
		{text: "call +7 999 123-45-67 now", want: []string{"+7 999 123-45-67"}},
		{text: "+7 (999) 123-45-67.", want: []string{"+7 (999) 123-45-67"}},
		{text: "(+7 999 123 45 67)", want: []string{"+7 999 123 45 67"}},
		{text: "тел.: +79991234567, спасибо", want: []string{"+79991234567"}},
		{text: "+44 20 7946 0958", want: []string{"+44 20 7946 0958"}},
		// Without "+": a number of the sender's region only.
		{text: "8 999 123-45-67", region: "RU", want: []string{"8 999 123-45-67"}},
		{text: "89991234567", region: "RU", want: []string{"89991234567"}},
		{text: "(495) 123-45-67", region: "RU", want: []string{"(495) 123-45-67"}},
		{text: "8 (495) 123-45-67", region: "RU", want: []string{"8 (495) 123-45-67"}},
		{text: "(89991234567)", region: "RU", want: []string{"89991234567"}},
		{text: "89991234567"},
		{text: "(212) 736-5000", region: "RU"},
		{text: "(212) 736-5000", region: "US", want: []string{"(212) 736-5000"}},
		// Two numbers, a number after a word's digits, numbers apart by a
		// space.
		{text: "+7 999 123 45 67 +7 999 765 43 21", want: []string{"+7 999 123 45 67", "+7 999 765 43 21"}},
		{text: "89991234567 89997654321", region: "RU", want: []string{"89991234567", "89997654321"}},
		{text: "№12 89991234567", region: "RU", want: []string{"89991234567"}},
		// A number and what follows it: a time, a date, an amount.
		{text: "+7 999 123-45-67 18:30", want: []string{"+7 999 123-45-67"}},
		{text: "89991234567 10.12", region: "RU", want: []string{"89991234567"}},
		{text: "+79991234567 2шт", want: []string{"+79991234567"}},
		// No-break separators.
		{text: "звони +7\u00a0999\u00a0123\u201145\u201167!", want: []string{"+7\u00a0999\u00a0123\u201145\u201167"}},
		{text: "601 123 456", region: "CZ", want: []string{"601 123 456"}},
		// Amounts.
		{text: "90 000 - 95 000 руб", region: "RU"},
		{text: "80 000-90 000", region: "RU"},
		{text: "9 500 000 000", region: "RU"},
		// No numbers.
		{text: "+7 999 123 45 6", want: nil},
		{text: "+1234", want: nil},
		{text: "12345", region: "RU"},
		{text: "123-45-67", region: "RU"},
		{text: "21.11.2026 15:00", region: "RU"},
		{text: "30.12.2025 14:00", region: "RU"},
		{text: "в 3012202514:30", region: "RU"},
		{text: "8.800.555.35.35", region: "RU"},
		{text: "2026-11-21", region: "RU"},
		{text: "id89991234567", region: "RU"},
		{text: "89991234567abc", region: "RU"},
		{text: "89991234567_", region: "RU"},
		{text: "1+79991234567"},
		{text: "a+79991234567"},
		{text: "0.89991234567", region: "RU"},
		{text: "/89991234567", region: "RU"},
		{text: "+79991234567-1"},
		{text: "+79991234567123456789"},
		{text: "4556728228023269", region: "RU"},
	} {
		var r func() string
		if tc.region != "" {
			r = region(tc.region)
		}
		want := tc.want
		if want == nil {
			want = []string{}
		}
		if got := texts(tc.text, findPhones(tc.text, r)); !reflect.DeepEqual(got, want) {
			t.Errorf("phones(%q, %q) = %q, want %q", tc.text, tc.region, got, want)
		}
	}
}

// The region of the sender is asked once, and not for a text with no
// number without "+".
func TestPhoneRegionAsked(t *testing.T) {
	asked := 0
	r := func() string { asked++; return "RU" }
	Find("hello +7 999 123-45-67", Options{PhoneRegion: r})
	if asked != 0 {
		t.Errorf("asked %d times for international numbers only", asked)
	}
	Find("89991234567 и 89997654321, 12", Options{PhoneRegion: r})
	if asked != 1 {
		t.Errorf("asked %d times, want once", asked)
	}
}

func TestFind(t *testing.T) {
	type e struct {
		kind           Kind
		offset, length int32
		text           string
	}
	commands := func() bool { return true }
	for _, tc := range []struct {
		text     string
		commands func() bool
		want     []e
	}{
		{text: "plain text"},
		// UTF-16 offsets: a character outside the BMP counts two.
		{text: "\U0001F600 тел +7 999 123-45-67", want: []e{{Phone, 7, 16, "+7 999 123-45-67"}}},
		{text: "write to a.b@pluma.chat or mailto:x@ya.ru, see https://pluma.chat/x",
			want: []e{{Email, 9, 14, "a.b@pluma.chat"}, {Email, 34, 7, "x@ya.ru"}, {URL, 47, 20, "https://pluma.chat/x"}}},
		{text: "@support #news $USD 4556728228023269", want: []e{
			{Mention, 0, 8, "@support"}, {Hashtag, 9, 5, "#news"}, {Cashtag, 15, 4, "$USD"}, {BankCard, 20, 16, "4556728228023269"}}},
		// Bot commands only in a chat with a bot.
		{text: "/start@pluma_bot now", want: nil},
		{text: "/start@pluma_bot now", commands: commands, want: []e{{BotCommand, 0, 16, "/start@pluma_bot"}}},
		// Entities inside a link are the link's.
		{text: "https://example.com/#news/@support", want: []e{{URL, 0, 34, "https://example.com/#news/@support"}}},
	} {
		got := []e{}
		for _, f := range Find(tc.text, Options{BotCommands: tc.commands, PhoneRegion: region("RU")}) {
			got = append(got, e{f.Kind, f.Offset, f.Length, f.Text})
		}
		want := tc.want
		if want == nil {
			want = []e{}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Find(%q) = %v, want %v", tc.text, got, want)
		}
	}
}
