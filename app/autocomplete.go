package main

import (
	"os"
	"strings"
)

func (s *Shell) autocompleteBuiltins(line string) (string, bool) {
	tabIdx := strings.IndexRune(line, '\t')
	if tabIdx == -1 {
		return line, false
	}

	// Remove tabs if completion is not applicable.
	fallback := strings.ReplaceAll(line, "\t", "")

	before := line[:tabIdx]
	after := line[tabIdx+1:]

	// Complete the current token. Supported contexts:
	// 1) first token (command position), e.g. "ec<TAB>"
	// 2) argument to `type`, e.g. "type ec<TAB>"
	tokenStart := strings.LastIndexAny(before, " \t") + 1
	prefix := before[tokenStart:]
	if prefix == "" {
		return fallback, false
	}

	leftFields := strings.Fields(before[:tokenStart])
	shouldComplete := false
	if len(leftFields) == 0 {
		shouldComplete = true
	} else if len(leftFields) == 1 && leftFields[0] == "type" {
		shouldComplete = true
	}
	if !shouldComplete {
		return fallback, false
	}

	match := ""
	for _, name := range s.matchCommandCandidates(prefix) {
		if match != "" {
			// Ambiguous: keep input (without tab expansion).
			return fallback, false
		}
		match = name
	}
	if match == "" {
		return fallback, false
	}

	cleanAfter := strings.ReplaceAll(after, "\t", "")
	separator := " "
	if strings.HasPrefix(cleanAfter, " ") {
		separator = ""
	}

	return before[:tokenStart] + match + separator + cleanAfter, true
}

func (s *Shell) matchCommandCandidates(prefix string) []string {
	matches := map[string]struct{}{}

	for name := range s.builtins {
		if strings.HasPrefix(name, prefix) {
			matches[name] = struct{}{}
		}
	}

	pathValue := os.Getenv("PATH")
	for _, dir := range strings.Split(pathValue, string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			info, err := entry.Info()
			if err != nil || info.IsDir() {
				continue
			}
			if info.Mode()&0111 == 0 {
				continue
			}
			matches[name] = struct{}{}
		}
	}

	result := make([]string, 0, len(matches))
	for name := range matches {
		result = append(result, name)
	}
	return result
}
