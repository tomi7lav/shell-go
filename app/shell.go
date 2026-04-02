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

		command, err := analyzeCommandTokens(tokens)
		if err != nil {
			fmt.Fprintln(s.err, err)
			continue
		}

		restoreOut := s.out
		restoreErr := s.err

		var redirectOutFile *os.File
		var redirectErrFile *os.File

		if command.redirectOut != "" {
			redirectOutFile, err = openRedirectFile(command.redirectOut, command.appendOut)
			if err != nil {
				fmt.Fprintln(s.err, err)
				continue
			}
			s.out = redirectOutFile
		}

		if command.redirectErr != "" {
			redirectErrFile, err = openRedirectFile(command.redirectErr, command.appendErr)
			if err != nil {
				if redirectOutFile != nil {
					_ = redirectOutFile.Close()
					s.out = restoreOut
				}
				fmt.Fprintln(s.err, err)
				continue
			}
			s.err = redirectErrFile
		}

		if handler, ok := s.builtins[command.name]; ok {
			err := handler(command.args)
			if redirectOutFile != nil {
				_ = redirectOutFile.Close()
				s.out = restoreOut
			}
			if redirectErrFile != nil {
				_ = redirectErrFile.Close()
				s.err = restoreErr
			}
			if errors.Is(err, errExitShell) {
				return nil
			}
			if err != nil {
				fmt.Fprintln(s.err, err)
			}
			continue
		}

		if err := s.runExternal(command.name, command.args); err != nil {
			if redirectOutFile != nil {
				_ = redirectOutFile.Close()
				s.out = restoreOut
			}

			if redirectErrFile != nil {
				_ = redirectErrFile.Close()
				s.err = restoreErr
			}

			if errors.Is(err, exec.ErrNotFound) {
				fmt.Fprintf(s.err, "%s: command not found\n", command.name)
				continue
			}

			var exitErr *exec.ExitError

			if errors.As(err, &exitErr) {
				// External process already wrote stderr; don't print Go's "exit status N".
				continue
			}
			fmt.Fprintln(s.err, err)
		}

		if redirectOutFile != nil {
			_ = redirectOutFile.Close()
			s.out = restoreOut
		}

		if redirectErrFile != nil {
			_ = redirectErrFile.Close()
			s.err = restoreErr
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

func openRedirectFile(path string, appendMode bool) (*os.File, error) {
	flags := os.O_CREATE | os.O_WRONLY
	if appendMode {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	return os.OpenFile(path, flags, 0644)
}
