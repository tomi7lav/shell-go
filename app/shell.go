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

		command := tokens[0]
		args, redirectPath, err := splitRedirection(tokens[1:])
		if err != nil {
			fmt.Fprintln(s.err, err)
			continue
		}

		restoreOut := s.out
		var redirectFile *os.File
		if redirectPath != "" {
			redirectFile, err = os.Create(redirectPath)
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
			fmt.Fprintln(s.err, err)
		}

		if redirectFile != nil {
			_ = redirectFile.Close()
			s.out = restoreOut
		}
	}

	return scanner.Err()
}

func splitRedirection(args []string) ([]string, string, error) {
	cleanArgs := make([]string, 0, len(args))
	redirectPath := ""

	for i := 0; i < len(args); i++ {
		if args[i] != ">" {
			cleanArgs = append(cleanArgs, args[i])
			continue
		}

		if i+1 >= len(args) {
			return nil, "", errors.New("missing redirect file after >")
		}
		redirectPath = args[i+1]
		i++
	}

	return cleanArgs, redirectPath, nil
}

func (s *Shell) runExternal(command string, args []string) error {
	cmd := exec.Command(command, args...)
	cmd.Stdin = s.in
	cmd.Stdout = s.out
	cmd.Stderr = s.err
	return cmd.Run()
}
