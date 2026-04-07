package main

import "fmt"

type parsedCommand struct {
	name        string
	args        []string
	redirectOut string
	redirectErr string
	appendOut   bool
	appendErr   bool
	background  bool
}

func analyzeCommandTokens(tokens []string) (parsedCommand, error) {
	if len(tokens) == 0 {
		return parsedCommand{}, nil
	}

	command := parsedCommand{
		name: tokens[0],
		args: make([]string, 0, len(tokens)-1),
	}

	rawArgs := tokens[1:]
	if len(rawArgs) > 0 && rawArgs[len(rawArgs)-1] == "&" {
		command.background = true
		rawArgs = rawArgs[:len(rawArgs)-1]
	}

	for i := 0; i < len(rawArgs); i++ {
		tok := rawArgs[i]
		if tok == "&" {
			return parsedCommand{}, fmt.Errorf("misplaced &: only trailing background marker is supported")
		}
		if tok != ">" && tok != ">>" {
			command.args = append(command.args, tok)
			continue
		}

		if i+1 >= len(rawArgs) {
			return parsedCommand{}, fmt.Errorf("missing redirect file after %s", tok)
		}

		target := rawArgs[i+1]

		// Handle fd designators from forms like "1>file" and "2>file":
		// tokenizer emits these as ["1", ">", "file"] or ["2", ">", "file"].
		fd := "1"

		if len(command.args) > 0 {
			lastArg := command.args[len(command.args)-1]
			if lastArg == "1" || lastArg == "2" {
				fd = lastArg
				command.args = command.args[:len(command.args)-1]
			}
		}

		switch fd {
		case "1":
			if command.redirectOut != "" {
				return parsedCommand{}, fmt.Errorf("multiple stdout redirects not supported")
			}
			command.redirectOut = target
			command.appendOut = tok == ">>"
		case "2":
			if command.redirectErr != "" {
				return parsedCommand{}, fmt.Errorf("multiple stderr redirects not supported")
			}
			command.redirectErr = target
			command.appendErr = tok == ">>"
		}
		i++
	}

	return command, nil
}
