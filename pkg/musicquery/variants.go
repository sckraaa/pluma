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

package musicquery

import (
	"strings"
)

// MaxVariants is the most variants of one query the engine is asked
// (ADR 0077 §5): the query as typed, the other layout, a transliteration.
const MaxVariants = 3

// VariantKind says how a variant was made from the query.
type VariantKind int

const (
	// VariantTyped is the query as typed, spaces collapsed.
	VariantTyped VariantKind = iota
	// VariantLayout is the query retyped in the other keyboard layout
	// (WrongLayout).
	VariantLayout
	// VariantTranslit is the cleaned query transliterated into the other
	// script: Cyrillic for a Latin query, Latin for a Cyrillic or a mixed one.
	VariantTranslit
)

func (k VariantKind) String() string {
	switch k {
	case VariantTyped:
		return "typed"
	case VariantLayout:
		return "layout"
	case VariantTranslit:
		return "translit"
	}
	return "unknown"
}

// Variant is one text the engine is asked for a query.
type Variant struct {
	Kind VariantKind
	Text string
}

// Variants returns the texts to ask the engine for q, in the order they are
// tried; Search stops at the first that answers confidently. The query as
// typed always comes first, so a name that only looks odd ("ddt",
// "ssshhhiiittt!") costs nothing extra when it is found. The other layout
// follows when WrongLayout recognizes one, then the transliteration of the
// query into the other script. Variants equal to an earlier one after
// Normalize are dropped. A query without letters or digits has no variants.
func Variants(q string) []Variant {
	typed := strings.Join(strings.Fields(truncate(q)), " ")
	if Normalize(typed) == "" {
		return nil
	}
	out := make([]Variant, 0, MaxVariants)
	seen := make(map[string]bool, MaxVariants)
	add := func(kind VariantKind, text string) {
		n := Normalize(text)
		if n == "" || seen[n] || len(out) == MaxVariants {
			return
		}
		seen[n] = true
		out = append(out, Variant{Kind: kind, Text: text})
	}
	add(VariantTyped, typed)
	if fixed, ok := WrongLayout(typed); ok {
		add(VariantLayout, Clean(fixed))
	}
	cleaned := Clean(typed)
	switch ScriptOf(cleaned) {
	case ScriptLatin:
		add(VariantTranslit, ToCyrillic(cleaned))
	case ScriptCyrillic, ScriptMixed:
		add(VariantTranslit, ToLatin(cleaned))
	}
	return out
}

// Intent is what a query asks for beyond its words.
type Intent int

const (
	// IntentAny is a query that does not say what it looks for.
	IntentAny Intent = iota
	// IntentAlbum is a query that names a word for an album ("альбом",
	// "album", "lp", "full album").
	IntentAlbum
)

func (i Intent) String() string {
	if i == IntentAlbum {
		return "album"
	}
	return "any"
}

// albumWords are the normalized words by which a query asks for an album.
// They are optional in matching: "Гранатовый альбом" is a name that has the
// word, "земфира альбом вендетта" a query that adds it.
var albumWords = map[string]bool{
	"альбом": true, "альбома": true, "альбомы": true, "альбомом": true,
	"пластинка": true, "пластинку": true,
	"album": true, "albums": true, "lp": true,
}

// DetectIntent returns the intent of q.
func DetectIntent(q string) Intent {
	for _, w := range Tokens(q) {
		if albumWords[w] {
			return IntentAlbum
		}
	}
	return IntentAny
}
