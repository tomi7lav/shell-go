package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func (s *Shell) handleEcho(args []string) error {
	fmt.Fprintln(s.out, strings.Join(args, " "))
	return nil
}

func (s *Shell) handleType(args []string) error {
	if len(args) == 0 {
		fmt.Fprintln(s.out, "type: missing operand")
		return nil
	}

	target := args[0]
	if _, ok := s.builtins[target]; ok {
		fmt.Fprintf(s.out, "%s is a shell builtin\n", target)
		return nil
	}

	fullPath, err := exec.LookPath(target)
	if err != nil {
		fmt.Fprintf(s.out, "%s: not found\n", target)
		return nil
	}

	fmt.Fprintf(s.out, "%s is %s\n", target, fullPath)
	return nil
}

func (s *Shell) handleExit(args []string) error {
	return errExitShell
}

func (s *Shell) handlePwd(args []string) error {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(s.out, "pwd: error getting current directory")
		return nil
	}

	fmt.Fprintln(s.out, dir)
	return nil
}

func (s *Shell) handleCd(args []string) error {
	if len(args) == 0 {
		fmt.Fprintln(s.out, "cd: missing operand")
		return nil
	}

	dir := args[0]
	if dir == "~" {
		dir = os.Getenv("HOME")
	}

	if _, err := os.Stat(dir); err != nil {
		fmt.Fprintf(s.out, "cd: %s: No such file or directory\n", dir)
		return nil
	}

	if err := os.Chdir(dir); err != nil {
		fmt.Fprintln(s.out, "cd: error changing directory")
	}
	return nil
}

func (s *Shell) handleJobs(args []string) error {
	jobs := s.jobsForDisplay()
	for i, j := range jobs {
		marker := jobMarker(i, len(jobs))
		status := "Running"
		suffix := " &"
		if j.done {
			status = "Done"
			suffix = ""
		}
		fmt.Fprintf(s.out, "[%d]%c  %-24s %s%s\n", j.id, marker, status, j.command, suffix)
	}
	return nil
}

func (s *Shell) handleHistory(args []string) error {
	if len(args) > 0 && args[0] == "-r" {
		path, ok := s.resolveHistoryPath(args[1:])
		if !ok {
			fmt.Fprintln(s.out, "history: -r: requires a file path or HISTFILE")
			return nil
		}
		return s.readHistoryFromFile(path)
	}
	if len(args) > 0 && args[0] == "-w" {
		path, ok := s.resolveHistoryPath(args[1:])
		if !ok {
			fmt.Fprintln(s.out, "history: -w: requires a file path or HISTFILE")
			return nil
		}
		return s.writeHistoryToFile(path)
	}
	if len(args) > 0 && args[0] == "-a" {
		path, ok := s.resolveHistoryPath(args[1:])
		if !ok {
			fmt.Fprintln(s.out, "history: -a: requires a file path or HISTFILE")
			return nil
		}
		return s.appendHistoryToFile(path)
	}

	if len(args) > 1 {
		fmt.Fprintln(s.out, "history: too many arguments")
		return nil
	}

	start := 0
	if len(args) == 1 {
		limit, err := strconv.Atoi(args[0])
		if err != nil || limit < 0 {
			fmt.Fprintf(s.out, "history: %s: numeric argument required\n", args[0])
			return nil
		}
		if limit < len(s.history) {
			start = len(s.history) - limit
		}
	}

	for i := start; i < len(s.history); i++ {
		entry := s.history[i]
		fmt.Fprintf(s.out, "%d %s\n", i+1, entry)
	}
	return nil
}

func (s *Shell) resolveHistoryPath(args []string) (string, bool) {
	if len(args) > 1 {
		return "", false
	}
	if len(args) == 1 {
		return args[0], true
	}
	path := os.Getenv("HISTFILE")
	if path == "" {
		return "", false
	}
	return path, true
}

func (s *Shell) readHistoryFromFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(s.out, "history: %s\n", err)
		return nil
	}
	defer func() {
		_ = file.Close()
	}()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		s.history = append(s.history, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(s.out, "history: %s\n", err)
	}
	s.historyWrittenUntil = len(s.history)

	return nil
}

func (s *Shell) writeHistoryToFile(path string) error {
	file, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(s.out, "history: %s\n", err)
		return nil
	}
	defer func() {
		_ = file.Close()
	}()

	writer := bufio.NewWriter(file)
	for _, entry := range s.history {
		if _, err := fmt.Fprintln(writer, entry); err != nil {
			fmt.Fprintf(s.out, "history: %s\n", err)
			return nil
		}
	}

	if err := writer.Flush(); err != nil {
		fmt.Fprintf(s.out, "history: %s\n", err)
	}
	s.historyWrittenUntil = len(s.history)
	return nil
}

func (s *Shell) appendHistoryToFile(path string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fmt.Fprintf(s.out, "history: %s\n", err)
		return nil
	}
	defer func() {
		_ = file.Close()
	}()

	writer := bufio.NewWriter(file)
	start := s.historyWrittenUntil
	if start < 0 || start > len(s.history) {
		start = len(s.history)
	}
	for _, entry := range s.history[start:] {
		if _, err := fmt.Fprintln(writer, entry); err != nil {
			fmt.Fprintf(s.out, "history: %s\n", err)
			return nil
		}
	}

	if err := writer.Flush(); err != nil {
		fmt.Fprintf(s.out, "history: %s\n", err)
		return nil
	}
	s.historyWrittenUntil = len(s.history)
	return nil
}
