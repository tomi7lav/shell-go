package main

func parseTokens(line string) []string {
	tokens := []string{}
	current := []rune{}
	inSingleQuote := false
	inDoubleQuote := false
	escaped := false
	runes := []rune(line)

	flush := func() {
		if len(current) > 0 {
			tokens = append(tokens, string(current))
			current = current[:0]
		}
	}

	for i := 0; i < len(runes); i++ {
		ch := runes[i]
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
		case ch == '|' && !inSingleQuote && !inDoubleQuote:
			flush()
			tokens = append(tokens, "|")
		case ch == '>' && !inSingleQuote && !inDoubleQuote:
			flush()
			if i+1 < len(runes) && runes[i+1] == '>' {
				tokens = append(tokens, ">>")
				i++
			} else {
				tokens = append(tokens, ">")
			}
		case (ch == ' ' || ch == '\t') && !inSingleQuote && !inDoubleQuote:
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
