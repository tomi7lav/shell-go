package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

func (s *Shell) runInteractive(inFile *os.File) error {
	fd := int(inFile.Fd())
	baseState, err := term.GetState(fd)
	if err != nil {
		return err
	}
	if _, err := term.MakeRaw(fd); err != nil {
		return err
	}
	defer func() {
		_ = term.Restore(fd, baseState)
	}()

	reader := bufio.NewReader(s.in)
	for {
		s.reapJobs()
		fmt.Fprint(s.out, "$ ")
		line, shouldExit, err := s.readInteractiveLine(reader)
		if err != nil {
			return err
		}
		if shouldExit {
			return nil
		}

		// Switch back to cooked mode while executing commands so output formatting
		// and subprocess stdio behave normally.
		if err := term.Restore(fd, baseState); err != nil {
			return err
		}
		if shouldExit := s.executeLine(line); shouldExit {
			return nil
		}
		if _, err := term.MakeRaw(fd); err != nil {
			return err
		}
	}
}

func (s *Shell) readInteractiveLine(reader *bufio.Reader) (string, bool, error) {
	lineRunes := make([]rune, 0, 64)
	lastTabInput := ""
	for {
		r, _, err := reader.ReadRune()
		if err == io.EOF {
			if len(lineRunes) == 0 {
				fmt.Fprint(s.out, "\r\n")
				return "", true, nil
			}
			fmt.Fprint(s.out, "\r\n")
			return string(lineRunes), false, nil
		}
		if err != nil {
			return "", false, err
		}

		switch r {
		case '\r', '\n':
			fmt.Fprint(s.out, "\r\n")
			return string(lineRunes), false, nil
		case '\t':
			currentInput := string(lineRunes)
			completed, ok, candidates := s.autocompleteBuiltins(currentInput + "\t")
			completed = strings.ReplaceAll(completed, "\t", "")
			if !ok {
				if len(candidates) > 1 && lastTabInput == currentInput {
					fmt.Fprint(s.out, "\r\n")
					fmt.Fprintf(s.out, "%s\r\n", strings.Join(candidates, "  "))
					fmt.Fprintf(s.out, "$ %s", currentInput)
					lastTabInput = ""
					continue
				}
				fmt.Fprint(s.out, "\a")
				lastTabInput = currentInput
				continue
			}
			lineRunes = []rune(completed)
			fmt.Fprintf(s.out, "\r\033[K$ %s", completed)
			lastTabInput = ""
		case 127, '\b':
			if len(lineRunes) == 0 {
				continue
			}
			lineRunes = lineRunes[:len(lineRunes)-1]
			fmt.Fprint(s.out, "\b \b")
			lastTabInput = ""
		default:
			lineRunes = append(lineRunes, r)
			fmt.Fprint(s.out, string(r))
			lastTabInput = ""
		}
	}
}
