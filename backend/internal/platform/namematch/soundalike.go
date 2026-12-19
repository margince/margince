// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package namematch

import "strings"

// soundAlikeMinKeyLen is the shortest consonant key one edit may bridge. Under it
// a single edit is a different word, not a different hearing of the same word.
const soundAlikeMinKeyLen = 4

// SoundKey reduces one word to the consonant classes a speaker hears, in the
// manner of Kölner Phonetik. Vowels drop, doubled classes collapse, and letters
// that sound alike share a digit. Speech-to-text swaps vowels and doubles
// consonants, so this key is stable where the spelling is not.
func SoundKey(word string) string {
	var key []byte
	runes := []rune(Fold(Digraphs(word)))
	for i, r := range runes {
		next := rune(0)
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		class := soundClass(r, next)
		if class == 0 || (len(key) > 0 && key[len(key)-1] == class) {
			continue
		}
		key = append(key, class)
	}
	return string(key)
}

// soundClasses is the digit of each letter whose sound does not depend on its
// neighbour. A vowel has no entry, so it is not heard.
var soundClasses = map[rune]byte{
	'b': '1', 'f': '3', 'v': '3', 'w': '3', 'g': '4', 'k': '4', 'q': '4', 'x': '4',
	'l': '5', 'm': '6', 'n': '6', 'r': '7', 's': '8', 'z': '8', 'ß': '8', 'j': '0', 'y': '0',
}

// soundClass is the digit of one letter, or 0 for a vowel or a mark that is not heard.
func soundClass(r, next rune) byte {
	switch r {
	case 'p':
		if next == 'h' {
			return '3'
		}
		return '1'
	case 'c':
		if strings.ContainsRune("ahkloqrux", next) {
			return '4'
		}
		return '8'
	case 'd', 't':
		if strings.ContainsRune("csz", next) {
			return '8'
		}
		return '2'
	}
	return soundClasses[r]
}

// SoundAlike says two words are one word heard twice. Their sound keys are
// equal, or one edit apart when both are long enough to mean a mishearing.
func SoundAlike(a, b string) bool {
	ka, kb := SoundKey(a), SoundKey(b)
	if ka == "" || kb == "" {
		return false
	}
	if ka == kb {
		return true
	}
	if min(len(ka), len(kb)) < soundAlikeMinKeyLen {
		return false
	}
	return oneEditApart(ka, kb)
}

// oneEditApart is edit distance of one over two ASCII keys.
func oneEditApart(a, b string) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a)-len(b) > 1 {
		return false
	}
	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return a[i+1:] == b[i+1:]
	}
	return a[i+1:] == b[i:]
}
