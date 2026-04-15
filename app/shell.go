package main

import (
	"bufio"
	"errors"
	"fmt"
	"golang.org/x/term"
	"io"
	"os"
	"sync"
)

var errExitShell = errors.New("exit shell")

type builtinHandler func([]string) error

type Shell struct {
	in  io.Reader
	out io.Writer
	err io.Writer

	builtins            map[string]builtinHandler
	history             []string
	historyWrittenUntil int
	jobsMu              sync.Mutex
	jobs                []job
	nextJobID           int
}

func NewShell(in io.Reader, out io.Writer, err io.Writer) *Shell {
	s := &Shell{
		in:  in,
		out: out,
		err: err,
	}

	s.builtins = map[string]builtinHandler{
		"echo":    s.handleEcho,
		"type":    s.handleType,
		"exit":    s.handleExit,
		"pwd":     s.handlePwd,
		"cd":      s.handleCd,
		"jobs":    s.handleJobs,
		"history": s.handleHistory,
	}

	return s
}

func (s *Shell) Run() error {
	if historyPath := os.Getenv("HISTFILE"); historyPath != "" {
		if _, err := os.Stat(historyPath); err == nil {
			if err := s.readHistoryFromFile(historyPath); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		defer func() {
			_ = s.appendHistoryToFile(historyPath)
		}()
	}

	if inFile, ok := s.in.(*os.File); ok && term.IsTerminal(int(inFile.Fd())) {
		return s.runInteractive(inFile)
	}

	scanner := bufio.NewScanner(s.in)
	for {
		s.reapJobs()
		fmt.Fprint(s.out, "$ ")
		if !scanner.Scan() {
			break
		}
		if shouldExit := s.executeLine(scanner.Text()); shouldExit {
			return nil
		}
	}

	return scanner.Err()
}
