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

package langpack

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Every text of the round video bot is in each of the languages of the
// packs, within the limit of a bot's description.
func TestRoundBotTextsHaveEveryLanguage(t *testing.T) {
	langs := allLanguages()
	for _, key := range []string{RoundBotHelp, RoundBotFailed, RoundBotQueue} {
		if n := len(roundBotTexts[key]); n != len(langs) {
			t.Errorf("%s has %d languages, want %d", key, n, len(langs))
		}
		for _, lang := range langs {
			v := roundBotTexts[key][lang]
			if strings.TrimSpace(v) == "" || utf8.RuneCountInString(v) > 512 { // botstore.MaxDescription
				t.Errorf("%s %s: %q", key, lang, v)
			}
		}
	}
	if got, want := RoundBotText(RoundBotHelp, "ru-RU"), roundBotTexts[RoundBotHelp]["ru"]; got != want {
		t.Errorf("ru-RU: %q", got)
	}
	if got, want := RoundBotText(RoundBotHelp, ""), roundBotTexts[RoundBotHelp]["en"]; got != want {
		t.Errorf("no language: %q", got)
	}
}
