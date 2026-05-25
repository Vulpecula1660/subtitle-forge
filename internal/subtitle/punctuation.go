package subtitle

// PunctPriority represents punctuation split priority.
type PunctPriority int

const (
	PunctHigh   PunctPriority = 0 // sentence-ending: . ! ? 。 ！ ？
	PunctMedium PunctPriority = 1 // clause-ending: ; : ) ] } ； ： 》 」 】 ）
	PunctLow    PunctPriority = 2 // phrase-separating: , ( [ { ... – ， 、 《 「 【 （
	PunctNone   PunctPriority = 3 // not punctuation
)

// highPunct is sentence-ending punctuation.
var highPunct = map[rune]bool{
	'.': true, '!': true, '?': true,
	'。': true, '！': true, '？': true,
}

// mediumPunct is clause-ending punctuation.
var mediumPunct = map[rune]bool{
	';': true, ':': true, ')': true, ']': true, '}': true,
	'；': true, '：': true, '》': true, '」': true, '】': true, '）': true,
}

// lowPunct is phrase-separating punctuation.
var lowPunct = map[rune]bool{
	',': true, '(': true, '[': true, '{': true, '–': true,
	'，': true, '、': true, '《': true, '「': true, '【': true, '（': true,
}

// ClassifyPunctuation returns the priority of the last rune in a string.
func ClassifyPunctuation(text string) PunctPriority {
	runes := []rune(text)
	if len(runes) == 0 {
		return PunctNone
	}
	last := runes[len(runes)-1]
	if highPunct[last] {
		return PunctHigh
	}
	if mediumPunct[last] {
		return PunctMedium
	}
	if lowPunct[last] {
		return PunctLow
	}
	return PunctNone
}

// EndsWithPunctuation returns true if text ends with any recognized punctuation.
func EndsWithPunctuation(text string) bool {
	return ClassifyPunctuation(text) != PunctNone
}
