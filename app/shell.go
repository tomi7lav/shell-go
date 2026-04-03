package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"golang.org/x/term"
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
	if inFile, ok := s.in.(*os.File); ok && term.IsTerminal(int(inFile.Fd())) {
		return s.runInteractive(inFile)
	}

	scanner := bufio.NewScanner(s.in)
	for {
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
			completed := s.autocompleteBuiltins(string(lineRunes) + "\t")
			completed = strings.ReplaceAll(completed, "\t", "")
			lineRunes = []rune(completed)
			fmt.Fprintf(s.out, "\r\033[K$ %s", completed)
		case 127, '\b':
			if len(lineRunes) == 0 {
				continue
			}
			lineRunes = lineRunes[:len(lineRunes)-1]
			fmt.Fprint(s.out, "\b \b")
		default:
			lineRunes = append(lineRunes, r)
			fmt.Fprint(s.out, string(r))
		}
	}
}

func (s *Shell) executeLine(rawLine string) bool {
	line := s.autocompleteBuiltins(rawLine)
	tokens := parseTokens(line)
	if len(tokens) == 0 {
		return false
	}

	command, err := analyzeCommandTokens(tokens)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return false
	}

	restoreOut := s.out
	restoreErr := s.err

	var redirectOutFile *os.File
	var redirectErrFile *os.File

	if command.redirectOut != "" {
		redirectOutFile, err = openRedirectFile(command.redirectOut, command.appendOut)
		if err != nil {
			fmt.Fprintln(s.err, err)
			return false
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
			return false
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
			return true
		}
		if err != nil {
			fmt.Fprintln(s.err, err)
		}
		return false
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
			return false
		}

		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// External process already wrote stderr; don't print Go's "exit status N".
			return false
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

	return false
}

func (s *Shell) runExternal(command string, args []string) error {
	cmd := exec.Command(command, args...)
	cmd.Stdin = s.in
	cmd.Stdout = s.out
	cmd.Stderr = s.err
	return cmd.Run()
}

func (s *Shell) autocompleteBuiltins(line string) string {
	tabIdx := strings.IndexRune(line, '\t')
	if tabIdx == -1 {
		return line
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
		return fallback
	}

	leftFields := strings.Fields(before[:tokenStart])
	shouldComplete := false
	if len(leftFields) == 0 {
		shouldComplete = true
	} else if len(leftFields) == 1 && leftFields[0] == "type" {
		shouldComplete = true
	}
	if !shouldComplete {
		return fallback
	}

	match := ""
	for name := range s.builtins {
		if strings.HasPrefix(name, prefix) {
			if match != "" {
				// Ambiguous: keep input (without tab expansion).
				return fallback
			}
			match = name
		}
	}
	if match == "" {
		return fallback
	}

	cleanAfter := strings.ReplaceAll(after, "\t", "")
	separator := " "
	if strings.HasPrefix(cleanAfter, " ") {
		separator = ""
	}

	return before[:tokenStart] + match + separator + cleanAfter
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
