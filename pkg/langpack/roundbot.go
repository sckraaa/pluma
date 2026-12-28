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
	_ "embed"
	"fmt"
)

// What the round video bot (servicebots.Round) says, in the language of the
// user, and its description. The texts are in every language of own.json
// (the test holds them to it).
//
// roundbot.json has mail.json's shape: {key: {lang_code: value}}.
//
//go:embed roundbot.json
var roundBotJSON []byte

var roundBotTexts = mustLoadTexts("roundbot.json", roundBotJSON)

// The keys of roundbot.json.
const (
	RoundBotHelp   = "PlumaRoundBotHelp"
	RoundBotFailed = "PlumaRoundBotFailed"
	RoundBotQueue  = "PlumaRoundBotQueue"
)

// RoundBotText returns the text of key in lang, with MailText's fallbacks.
// It panics on a key roundbot.json does not have: the keys are constants of
// the code.
func RoundBotText(key, lang string) string {
	texts, ok := roundBotTexts[key]
	if !ok {
		panic(fmt.Sprintf("langpack: no round bot text %q", key))
	}
	return pick(texts, lang)
}
