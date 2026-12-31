package llm

import (
	"strings"
	"unicode"
)

// Splitter accumulates LLM text deltas and flushes speakable clauses/sentences.
type Splitter struct {
	buf  []rune
	sent int
}

func isStrongEnd(r rune) bool {
	return strings.ContainsRune("。！？!?\n；;", r)
}

func isPeriodEnd(runes []rune, idx int) bool {
	if runes[idx] != '.' {
		return false
	}
	// Do not split decimal numbers like 3.14 or version numbers like 1.5.
	if idx > 0 && idx+1 < len(runes) && unicode.IsDigit(runes[idx-1]) && unicode.IsDigit(runes[idx+1]) {
		return false
	}
	return true
}

func isClausePause(runes []rune, idx int) bool {
	r := runes[idx]
	if r == ':' || r == '：' {
		if idx > 0 && idx+1 < len(runes) && unicode.IsDigit(runes[idx-1]) && unicode.IsDigit(runes[idx+1]) {
			return false
		}
		return true
	}
	return r == '，' || r == ','
}

func hasSpeakableContent(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func (sp *Splitter) Push(delta string) []string {
	if delta == "" {
		return nil
	}
	sp.buf = append(sp.buf, []rune(delta)...)
	var out []string

	for {
		minLen := 22
		maxLen := 65
		allowClause := false
		if sp.sent == 0 {
			minLen = 12
			maxLen = 38
			allowClause = true
		}

		cut := -1
		for i := 0; i < min(len(sp.buf), maxLen); i++ {
			if isStrongEnd(sp.buf[i]) || isPeriodEnd(sp.buf, i) {
				if i+1 >= minLen {
					cut = i + 1
					break
				}
			}
			if allowClause && i+1 >= 14 && isClausePause(sp.buf, i) {
				cut = i + 1
				break
			}
		}

		if cut < 0 && len(sp.buf) >= maxLen {
			for i := maxLen; i > maxLen/2; i-- {
				if isClausePause(sp.buf, i-1) || unicode.IsSpace(sp.buf[i-1]) {
					cut = i
					break
				}
			}
			if cut < 0 {
				cut = maxLen
			}
		}

		if cut < 0 {
			break
		}

		part := strings.TrimSpace(string(sp.buf[:cut]))
		sp.buf = sp.buf[cut:]
		if hasSpeakableContent(part) {
			out = append(out, part)
			sp.sent++
		}
	}
	return out
}

func (sp *Splitter) Flush() []string {
	if len(sp.buf) == 0 {
		return nil
	}
	part := strings.TrimSpace(string(sp.buf))
	sp.buf = nil
	if !hasSpeakableContent(part) {
		return nil
	}
	sp.sent++
	return []string{part}
}
