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

// latinOf writes each Cyrillic letter in the scheme Russian names are most
// often written in Latin by catalogs and by people: "zh", "kh", "ts", "ch",
// "sh", "shch", "yu", "ya", "y" for both "й" and "ы", nothing for the soft and
// hard signs ("Земфира" is "zemfira", "Что такое осень" is "chto takoe
// osen", "Молчат Дома Этажи" is "molchat doma etazhi"). Letters of the other
// Cyrillic alphabets a listener here may type (Ukrainian, Belarusian,
// Kazakh) get their nearest Latin letters.
var latinOf = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
	'і': "i", 'ї': "yi", 'є': "ye", 'ґ': "g", 'ў': "u",
	'ә': "a", 'ғ': "g", 'қ': "k", 'ң': "n", 'ө': "o", 'ұ': "u", 'ү': "u", 'һ': "h",
}

// ToLatin transliterates the Cyrillic letters of a cleaned text (see Clean)
// into Latin by latinOf and leaves every other rune as it is.
func ToLatin(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if l, ok := latinOf[r]; ok {
			b.WriteString(l)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ToCyrillic reads the Latin words of a cleaned text as transliterated
// Russian and writes them in Cyrillic; Cyrillic letters, digits and spaces
// stay. See toCyrillic for the schemes it reads.
func ToCyrillic(s string) string {
	words := strings.Split(s, " ")
	for i, w := range words {
		words[i] = toCyrillic(w)
	}
	return strings.Join(words, " ")
}

// latinDigraphs are the letter groups read before single letters, longest
// first. They cover the schemes in use at once, because a reader cannot know
// which one the person had in mind: "shch" is "щ" ("sch" is read as "сч",
// "schastye"); "zh"; "kh"; "ts" and "tz" are "ц"; "ch"; "sh"; "yo" and "jo"
// are "ё"; "yu" and "ju" are "ю"; "ya" and "ja" are "я"; "ck" is "к". "ia"
// is read in toCyrillic: "ariya", "arija" and "aria" are all "ария".
var latinDigraphs = []struct {
	latin    string
	cyrillic string
}{
	{"shch", "щ"},
	{"zh", "ж"}, {"kh", "х"}, {"ts", "ц"}, {"tz", "ц"}, {"ch", "ч"}, {"sh", "ш"},
	{"yo", "ё"}, {"jo", "ё"}, {"yu", "ю"}, {"ju", "ю"}, {"ya", "я"}, {"ja", "я"},
	{"ck", "к"},
}

// cyrillicOf reads single Latin letters. "c" is "ц" ("coy" is "цой"), "h"
// is "х" ("haski", "hadn dadn"), "j" is "й", "q" is "к", "w" is "в", "x" is
// "кс". "y" depends on its neighbours and is read in toCyrillic.
var cyrillicOf = map[byte]string{
	'a': "а", 'b': "б", 'c': "ц", 'd': "д", 'e': "е", 'f': "ф", 'g': "г",
	'h': "х", 'i': "и", 'j': "й", 'k': "к", 'l': "л", 'm': "м", 'n': "н",
	'o': "о", 'p': "п", 'q': "к", 'r': "р", 's': "с", 't': "т", 'u': "у",
	'v': "в", 'w': "в", 'x': "кс", 'z': "з",
}

func isLatinVowel(c byte) bool {
	switch c {
	case 'a', 'e', 'i', 'o', 'u', 'y':
		return true
	}
	return false
}

// toCyrillic reads one word. Runes other than the Latin letters a-z are kept
// as they are, so a Cyrillic word passes unchanged and "би2" stays "би2".
// Besides latinDigraphs and cyrillicOf:
//   - "y" after a vowel is "й" ("tsoy", "mumiy"), elsewhere "ы" ("my",
//     "nochnye"), but "ye" at the start of a word or after a vowel is "е"
//     ("yegor", "moye");
//   - "ia" after a consonant is "ия" ("aria", "mariya"); "iu" stays "иу",
//     the Latin ending of "Nautilus Pompilius";
//   - a final "i" after a vowel is "й" ("tsoi", "moi").
func toCyrillic(w string) string {
	var b strings.Builder
	b.Grow(len(w) * 2)
	prevVowel := false // the previous Latin letter was a vowel
	start := true      // no Latin letter has been read in this word yet
	for i := 0; i < len(w); {
		c := w[i]
		if c < 'a' || c > 'z' {
			// A non-Latin rune: copy it whole.
			j := i + 1
			for j < len(w) && w[j] >= 0x80 && w[j] < 0xc0 {
				j++
			}
			b.WriteString(w[i:j])
			i = j
			prevVowel, start = false, true
			continue
		}
		rest := w[i:]
		if strings.HasPrefix(rest, "ye") && (start || prevVowel) {
			b.WriteString("е")
			i += 2
			prevVowel, start = true, false
			continue
		}
		if !start && !prevVowel && strings.HasPrefix(rest, "ia") {
			b.WriteString("ия")
			i += 2
			prevVowel, start = true, false
			continue
		}
		matched := false
		for _, d := range latinDigraphs {
			if strings.HasPrefix(rest, d.latin) {
				b.WriteString(d.cyrillic)
				i += len(d.latin)
				prevVowel = d.cyrillic == "ё" || d.cyrillic == "ю" || d.cyrillic == "я"
				start = false
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		switch {
		case c == 'y':
			if prevVowel {
				b.WriteString("й")
				prevVowel = false
			} else {
				b.WriteString("ы")
				prevVowel = true
			}
		case c == 'i' && prevVowel && i == len(w)-1:
			b.WriteString("й")
			prevVowel = false
		default:
			b.WriteString(cyrillicOf[c])
			prevVowel = isLatinVowel(c)
		}
		start = false
		i++
	}
	return b.String()
}

// keyLatinOf is the scheme of SearchKey. It is latinOf with the differences
// people do not hear folded away: "е", "ё" and "э" are "e", "и", "й" and "і"
// are "i", "ы" is "y", soft and hard signs are nothing.
var keyLatinOf = func() map[rune]string {
	m := make(map[rune]string, len(latinOf))
	for r, l := range latinOf {
		m[r] = l
	}
	m['ё'] = "e"
	m['й'] = "i"
	m['ї'] = "i"
	m['є'] = "e"
	m['һ'] = "kh"
	return m
}()

// keyLatin writes a Cyrillic word in the scheme of SearchKey; other runes
// stay.
func keyLatin(w string) string {
	var b strings.Builder
	b.Grow(len(w))
	for _, r := range w {
		if l, ok := keyLatinOf[r]; ok {
			b.WriteString(l)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
