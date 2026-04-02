package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

var errExitShell = errors.New("exit shell")

type builtinHandler func([]string) error

type Shell struct {
	in  io.Reader
	out io.Writer
	err io.Writer

	builtins map[string]builtinHandler
}

func NewShell(in io.Reader, out io.Writer, err io.Writer) *Shell {
	s := &Shell{
		in:  in,
		out: out,
		err: err,
	}

	s.builtins = map[string]builtinHandler{
		"echo": s.handleEcho,
		"type": s.handleType,
		"exit": s.handleExit,
		"pwd":  s.handlePwd,
		"cd":   s.handleCd,
	}

	return s
}

func (s *Shell) lexicallyAnalyze(tokens []string) (string, []string, string, error) {
	if len(tokens) == 0 {
		return "", nil, "", nil
	}

	command := tokens[0]
	rawArgs := tokens[1:]
	cleanArgs := make([]string, 0, len(rawArgs))
	redirectOut := ""

	for i := 0; i < len(rawArgs); i++ {
		tok := rawArgs[i]
		if tok != ">" {
			cleanArgs = append(cleanArgs, tok)
			continue
		}

		// Handle stdout designator from forms like "1>file":
		// tokenizer emits this as ["1", ">", "file"].
		if len(cleanArgs) > 0 && cleanArgs[len(cleanArgs)-1] == "1" {
			cleanArgs = cleanArgs[:len(cleanArgs)-1]
		}

		if i+1 >= len(rawArgs) {
			return "", nil, "", fmt.Errorf("missing redirect file after >")
		}
		if redirectOut != "" {
			return "", nil, "", fmt.Errorf("multiple output redirects not supported")
		}

		redirectOut = rawArgs[i+1]
		i++
	}

	return command, cleanArgs, redirectOut, nil
}

func (s *Shell) Run() error {
	scanner := bufio.NewScanner(s.in)

	for {
		fmt.Fprint(s.out, "$ ")
		if !scanner.Scan() {
			break
		}

		tokens := parseTokens(scanner.Text())
		if len(tokens) == 0 {
			continue
		}

		command, args, redirectOut, err := s.lexicallyAnalyze(tokens)
		if err != nil {
			fmt.Fprintln(s.err, err)
			continue
		}

		restoreOut := s.out
		var redirectFile *os.File
		if redirectOut != "" {
			redirectFile, err = os.Create(redirectOut)
			if err != nil {
				fmt.Fprintln(s.err, err)
				continue
			}
			s.out = redirectFile
		}

		if handler, ok := s.builtins[command]; ok {
			err := handler(args)
			if redirectFile != nil {
				_ = redirectFile.Close()
				s.out = restoreOut
			}
			if errors.Is(err, errExitShell) {
				return nil
			}
			if err != nil {
				fmt.Fprintln(s.err, err)
			}
			continue
		}

		if err := s.runExternal(command, args); err != nil {
			if redirectFile != nil {
				_ = redirectFile.Close()
				s.out = restoreOut
			}
			if errors.Is(err, exec.ErrNotFound) {
				fmt.Fprintf(s.out, "%s: command not found\n", command)
				continue
			}
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				// External process already wrote stderr; don't print Go's "exit status N".
				continue
			}
			fmt.Fprintln(s.err, err)
		}

		if redirectFile != nil {
			_ = redirectFile.Close()
			s.out = restoreOut
		}
	}

	return scanner.Err()
}

func (s *Shell) runExternal(command string, args []string) error {
	cmd := exec.Command(command, args...)
	cmd.Stdin = s.in
	cmd.Stdout = s.out
	cmd.Stderr = s.err
	return cmd.Run()
}
