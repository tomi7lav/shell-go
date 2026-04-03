package main

import (
	"os"
	"sort"
	"strings"
)

func (s *Shell) autocompleteBuiltins(line string) (string, bool, []string) {
	tabIdx := strings.IndexRune(line, '\t')
	if tabIdx == -1 {
		return line, false, nil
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
		return fallback, false, nil
	}

	leftFields := strings.Fields(before[:tokenStart])
	shouldComplete := false
	if len(leftFields) == 0 {
		shouldComplete = true
	} else if len(leftFields) == 1 && leftFields[0] == "type" {
		shouldComplete = true
	}
	if !shouldComplete {
		return fallback, false, nil
	}

	candidates := s.matchCommandCandidates(prefix)
	if len(candidates) == 0 {
		return fallback, false, nil
	}
	if len(candidates) > 1 {
		// Ambiguous: keep input (without tab expansion).
		return fallback, false, candidates
	}
	match := candidates[0]

	cleanAfter := strings.ReplaceAll(after, "\t", "")
	separator := " "
	if strings.HasPrefix(cleanAfter, " ") {
		separator = ""
	}

	return before[:tokenStart] + match + separator + cleanAfter, true, nil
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
	sort.Strings(result)
	return result
}
