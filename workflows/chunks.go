package workflows

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var extraNewlines = regexp.MustCompile(`\n{3,}`)

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	s = strings.Join(lines, "\n")

	s = extraNewlines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func splitIntoChunks(s string, limit int) []string {
	if limit < 1 {
		panic("workflows: chunk limit must be at least 1")
	}
	if s == "" {
		return nil
	}

	var chunks []string
	var current string
	var currentRunes int

	flush := func() {
		if current != "" {
			chunks = append(chunks, current)
			current = ""
			currentRunes = 0
		}
	}

	for _, para := range strings.Split(s, "\n\n") {
		if para == "" {
			continue
		}

		paraRunes := utf8.RuneCountInString(para)
		if paraRunes > limit {
			flush()
			// Convert to []rune (Unicode code points) so cuts never split a multi-byte UTF-8 character.
			runes := []rune(para)
			for start := 0; start < len(runes); start += limit {
				end := min(start+limit, len(runes))
				chunks = append(chunks, string(runes[start:end]))
			}
			continue
		}

		if current == "" {
			current = para
			currentRunes = paraRunes
			continue
		}

		if currentRunes+2+paraRunes <= limit {
			current += "\n\n" + para
			currentRunes += 2 + paraRunes
			continue
		}

		flush()
		current = para
		currentRunes = paraRunes
	}

	flush()
	if len(chunks) == 0 {
		return nil
	}
	return chunks
}
