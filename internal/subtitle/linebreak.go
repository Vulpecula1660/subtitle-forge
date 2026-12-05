package subtitle

import (
	"math"
	"strings"
	"unicode"
)

// Break costs between two adjacent runes. Lower is better. Used both for
// wrapping a subtitle into two lines and for choosing where to split a
// sentence that is too long for one subtitle.
const (
	costAfterSentenceEnd = 0.0  // 。！？.!?
	costAfterClause      = 0.5  // 、，,;: and closing quotes
	costAtSpace          = 2.0  // word boundary in spaced text (punctuation is preferred)
	costBeforeOpenQuote  = 1.0  // …|「
	costPhraseBoundary   = 1.5  // hiragana → kanji/katakana/Latin (approx. bunsetsu boundary)
	costScriptChange     = 3.0  // kanji ↔ katakana, CJK ↔ Latin/digits
	costWeak             = 5.0  // inside a hiragana or kanji run
	costInsideWord       = 50.0 // inside a katakana/Latin word or a number
	costKinsoku          = 80.0 // line would start with 、。」ー or a small kana, or end with 「

	// balanceWeight is the cost per character of difference between the two
	// halves. Kept low so a punctuation break a few characters off-center
	// wins over a weaker break in the middle.
	balanceWeight = 0.25
)

type runeClass int

const (
	clsOther runeClass = iota
	clsSpace
	clsHiragana
	clsKatakana
	clsHan
	clsLatin
	clsDigit
	clsPunct
)

func classify(r rune) runeClass {
	switch {
	case r == ' ' || r == '　':
		return clsSpace
	case r == 'ー' || r == '・' || unicode.Is(unicode.Katakana, r):
		return clsKatakana
	case unicode.Is(unicode.Hiragana, r):
		return clsHiragana
	case unicode.Is(unicode.Han, r) || r == '々':
		return clsHan
	case unicode.IsDigit(r):
		return clsDigit
	case unicode.IsLetter(r):
		return clsLatin
	case unicode.IsPunct(r) || unicode.IsSymbol(r):
		return clsPunct
	}
	return clsOther
}

// noLineStart are characters that must not begin a line (Japanese kinsoku).
var noLineStart = map[rune]bool{
	'、': true, '。': true, '，': true, '．': true, '！': true, '？': true, '：': true, '；': true,
	'」': true, '』': true, '）': true, '】': true, '》': true, '〉': true, '”': true, '’': true,
	'…': true, '‥': true, 'ー': true, '・': true, '々': true,
	'ぁ': true, 'ぃ': true, 'ぅ': true, 'ぇ': true, 'ぉ': true, 'っ': true, 'ゃ': true, 'ゅ': true, 'ょ': true, 'ゎ': true,
	'ァ': true, 'ィ': true, 'ゥ': true, 'ェ': true, 'ォ': true, 'ッ': true, 'ャ': true, 'ュ': true, 'ョ': true, 'ヮ': true,
	',': true, '.': true, '!': true, '?': true, ';': true, ':': true, ')': true, ']': true, '}': true,
}

// noLineEnd are characters that must not end a line.
var noLineEnd = map[rune]bool{
	'「': true, '『': true, '（': true, '【': true, '《': true, '〈': true, '“': true, '‘': true,
	'(': true, '[': true, '{': true,
}

// particles commonly closing a phrase (bunsetsu) in Japanese.
var particles = map[rune]bool{
	'は': true, 'が': true, 'を': true, 'に': true, 'で': true, 'と': true, 'も': true,
	'へ': true, 'や': true, 'の': true, 'て': true, 'ば': true, 'か': true, 'ね': true,
	'よ': true, 'ど': true, 'ら': true,
}

var sentenceEnd = map[rune]bool{'。': true, '！': true, '？': true, '!': true, '?': true, '.': true, '…': true}

// breakCost returns the cost of breaking between runes[i-1] and runes[i].
// A break next to a space removes the space.
func breakCost(runes []rune, i int) float64 {
	if i <= 0 || i >= len(runes) {
		return math.Inf(1)
	}
	a, b := runes[i-1], runes[i]
	ca, cb := classify(a), classify(b)

	if cb == clsSpace {
		return math.Inf(1) // break after the space instead
	}
	if ca == clsSpace {
		if i >= 2 && classify(runes[i-2]) == clsPunct && !noLineEnd[runes[i-2]] {
			return 0 // "word, | next"
		}
		return costAtSpace
	}
	if noLineStart[b] || noLineEnd[a] {
		return costKinsoku
	}
	// "3.5", "1,000"
	if (a == '.' || a == ',') && cb == clsDigit && i >= 2 && classify(runes[i-2]) == clsDigit {
		return costInsideWord
	}
	if sentenceEnd[a] {
		return costAfterSentenceEnd
	}
	if ca == clsPunct {
		return costAfterClause
	}
	if cb == clsPunct {
		return costBeforeOpenQuote
	}
	switch {
	case ca == cb && (ca == clsKatakana || ca == clsLatin || ca == clsDigit):
		return costInsideWord
	case (ca == clsLatin || ca == clsDigit) && (cb == clsLatin || cb == clsDigit):
		return costInsideWord // "10th", "MP3"
	case ca == clsHiragana && cb != clsHiragana:
		// honorific prefix before kanji: お話, ご連絡, お姉さん
		if (a == 'お' || a == 'ご') && cb == clsHan {
			return costWeak
		}
		// demonstrative + noun: この下, その時
		if a == 'の' && i >= 2 && strings.ContainsRune("こそあど", runes[i-2]) {
			return costWeak
		}
		if particles[a] {
			return costPhraseBoundary
		}
		return costPhraseBoundary + 1 // e.g. after a verb/adjective ending
	case ca != cb:
		if ca == clsHan && cb == clsHiragana {
			return costWeak // kanji stem + okurigana/particle
		}
		return costScriptChange
	}
	return costWeak
}

// bestLineBreak picks the rune index at which to split text into two lines.
// Both lines must fit within cpl when possible; within that, it balances
// line lengths against break quality. Returns -1 when no split is possible.
func bestLineBreak(runes []rune, cpl int) int {
	n := len(runes)
	if n < 2 {
		return -1
	}
	best, bestScore := -1, math.Inf(1)
	for i := 1; i < n; i++ {
		c := breakCost(runes, i)
		if math.IsInf(c, 1) {
			continue
		}
		l1, l2 := trimmedLen(runes[:i]), trimmedLen(runes[i:])
		if l1 == 0 || l2 == 0 {
			continue
		}
		score := 2*c + balanceWeight*math.Abs(float64(l1-l2))
		if cpl > 0 {
			over := max(l1-cpl, 0) + max(l2-cpl, 0)
			score += 1000 * float64(over)
		}
		if score < bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

func trimmedLen(r []rune) int {
	s, e := 0, len(r)
	for s < e && classify(r[s]) == clsSpace {
		s++
	}
	for e > s && classify(r[e-1]) == clsSpace {
		e--
	}
	return e - s
}
