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

	// Complete the current token in one of these contexts:
	// 1) command position: "ec<TAB>" -> command candidates
	// 2) `type` argument: "type ec<TAB>" -> command candidates
	// 3) all other argument positions: file candidates from current directory
	tokenStart := strings.LastIndexAny(before, " \t") + 1
	prefix := before[tokenStart:]
	if prefix == "" {
		return fallback, false, nil
	}

	leftFields := strings.Fields(before[:tokenStart])
	var candidates []string
	if len(leftFields) == 0 {
		candidates = s.matchCommandCandidates(prefix)
	} else if len(leftFields) == 1 && leftFields[0] == "cd" {
		candidates = s.matchDirectoryCandidates(prefix)
	} else if len(leftFields) == 1 && leftFields[0] == "type" {
		candidates = s.matchCommandCandidates(prefix)
	} else {
		candidates = s.matchFileCandidates(prefix)
	}

	if len(candidates) == 0 {
		return fallback, false, nil
	}
	if len(candidates) > 1 {
		lcp := longestCommonPrefix(candidates)
		if len(lcp) > len(prefix) {
			// Partial completion using shared prefix across matches.
			cleanAfter := strings.ReplaceAll(after, "\t", "")
			return before[:tokenStart] + lcp + cleanAfter, true, nil
		}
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

func longestCommonPrefix(items []string) string {
	if len(items) == 0 {
		return ""
	}
	prefix := items[0]
	for _, item := range items[1:] {
		for !strings.HasPrefix(item, prefix) && prefix != "" {
			prefix = prefix[:len(prefix)-1]
		}
		if prefix == "" {
			return ""
		}
	}
	return prefix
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

func (s *Shell) matchFileCandidates(prefix string) []string {
	searchDir := "."
	namePrefix := prefix
	pathPrefix := ""

	if slash := strings.LastIndex(prefix, "/"); slash >= 0 {
		searchDir = prefix[:slash]
		if searchDir == "" {
			searchDir = "."
		}
		namePrefix = prefix[slash+1:]
		pathPrefix = prefix[:slash+1]
	}

	entries, err := os.ReadDir(searchDir)
	if err != nil {
		return nil
	}

	matches := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, namePrefix) {
			continue
		}

		candidate := pathPrefix + name
		if entry.IsDir() {
			candidate += "/"
		}
		matches = append(matches, candidate)
	}

	sort.Strings(matches)
	return matches
}

func (s *Shell) matchDirectoryCandidates(prefix string) []string {
	searchDir := "."
	namePrefix := prefix
	pathPrefix := ""

	if slash := strings.LastIndex(prefix, "/"); slash >= 0 {
		searchDir = prefix[:slash]
		if searchDir == "" {
			searchDir = "."
		}
		namePrefix = prefix[slash+1:]
		pathPrefix = prefix[:slash+1]
	}

	entries, err := os.ReadDir(searchDir)
	if err != nil {
		return nil
	}

	matches := make([]string, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, namePrefix) {
			continue
		}
		matches = append(matches, pathPrefix+name+"/")
	}

	sort.Strings(matches)
	return matches
}
