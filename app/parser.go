package main

func parseTokens(line string) []string {
	tokens := []string{}
	current := []rune{}
	inSingleQuote := false
	inDoubleQuote := false
	escaped := false

	flush := func() {
		if len(current) > 0 {
			tokens = append(tokens, string(current))
			current = current[:0]
		}
	}

	for _, ch := range line {
		if escaped {
			current = append(current, ch)
			escaped = false
			continue
		}

		switch {
		case ch == '\\' && !inSingleQuote:
			escaped = true
		case ch == '\'' && !inDoubleQuote:
			inSingleQuote = !inSingleQuote
		case ch == '"' && !inSingleQuote:
			inDoubleQuote = !inDoubleQuote
		case ch == '>' && !inSingleQuote && !inDoubleQuote:
			flush()
			tokens = append(tokens, ">")
		case ch == ' ' && !inSingleQuote && !inDoubleQuote:
			flush()
		default:
			current = append(current, ch)
		}
	}

	if escaped {
		current = append(current, '\\')
	}

	flush()
	return tokens
}
