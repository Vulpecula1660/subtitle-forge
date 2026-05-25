package util

import "unicode"

// CJK Unicode ranges for Chinese, Japanese, Korean characters.
var cjkRanges = []*unicode.RangeTable{
	unicode.Han,               // CJK Unified Ideographs (Chinese, Kanji)
	unicode.Hangul,            // Korean
	unicode.Hiragana,          // Japanese
	unicode.Katakana,          // Japanese
}

// IsCJK returns true if the rune is a CJK character.
func IsCJK(r rune) bool {
	for _, rt := range cjkRanges {
		if unicode.Is(rt, r) {
			return true
		}
	}
	return false
}

// IsCJKLanguage returns true if the language code represents a CJK language.
func IsCJKLanguage(langCode string) bool {
	switch langCode {
	case "zh", "zho", "ja", "jpn", "ko", "kor":
		return true
	}
	return false
}

// IsCJKPunctuation returns true if the rune is CJK punctuation.
func IsCJKPunctuation(r rune) bool {
	switch r {
	case '\u3002', '\uff01', '\uff1f', '\uff0c', '\u3001', '\uff1b', '\uff1a', '\u201c', '\u201d', '\u2018', '\u2019',
		'\uff08', '\uff09', '\u3010', '\u3011', '\u300a', '\u300b', '\u300c', '\u300d', '\u300e', '\u300f',
		'\u2014', '\u2026', '\u00b7':
		return true
	}
	return false
}

// CharCount returns the display character count for CJK-aware text.
// CJK characters count as 1 each (no spaces between them).
// Latin characters count as 1 each.
func CharCount(text string) int {
	count := 0
	for _, r := range text {
		if r == '\n' || r == '\r' {
			continue
		}
		count++
	}
	return count
}

// DisplayWidth returns approximate display width.
// CJK characters are "wide" (count as 2 columns in terminal),
// but for subtitle purposes we count chars, not columns.
func DisplayWidth(text string) int {
	return CharCount(text)
}

// IsCJKText returns true if the text is predominantly CJK.
func IsCJKText(text string) bool {
	cjk, total := 0, 0
	for _, r := range text {
		if unicode.IsLetter(r) || IsCJK(r) {
			total++
			if IsCJK(r) {
				cjk++
			}
		}
	}
	if total == 0 {
		return false
	}
	return float64(cjk)/float64(total) > 0.3
}
