package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func (s *Shell) executeLine(rawLine string) bool {
	line, _, _ := s.autocompleteBuiltins(rawLine)
	tokens := parseTokens(line)
	if len(tokens) == 0 {
		return false
	}

	command, err := analyzeCommandTokens(tokens)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return false
	}
	notifyDone := command.name != "jobs"
	defer func() {
		if notifyDone {
			s.printDoneJobNotifications()
		}
	}()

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
		if command.background {
			fmt.Fprintln(s.err, "background execution is not supported for builtins")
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
			notifyDone = false
			return true
		}
		if err != nil {
			fmt.Fprintln(s.err, err)
		}
		return false
	}

	var execErr error
	if command.background {
		execErr = s.runExternalBackground(command.name, command.args)
	} else {
		execErr = s.runExternal(command.name, command.args)
	}
	if execErr != nil {
		if redirectOutFile != nil {
			_ = redirectOutFile.Close()
			s.out = restoreOut
		}

		if redirectErrFile != nil {
			_ = redirectErrFile.Close()
			s.err = restoreErr
		}

		if errors.Is(execErr, exec.ErrNotFound) {
			fmt.Fprintf(s.err, "%s: command not found\n", command.name)
			return false
		}

		var exitErr *exec.ExitError
		if errors.As(execErr, &exitErr) {
			// External process already wrote stderr; don't print Go's "exit status N".
			return false
		}
		fmt.Fprintln(s.err, execErr)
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

func (s *Shell) printDoneJobNotifications() {
	notifications := s.doneJobsForNotification()
	for _, n := range notifications {
		fmt.Fprintf(s.out, "[%d]%c  %-24s %s\n", n.job.id, n.marker, "Done", n.job.command)
	}
}

func (s *Shell) runExternal(command string, args []string) error {
	cmd := exec.Command(command, args...)
	cmd.Stdin = s.in
	cmd.Stdout = s.out
	cmd.Stderr = s.err
	return cmd.Run()
}

func (s *Shell) runExternalBackground(command string, args []string) error {
	cmd := exec.Command(command, args...)
	cmd.Stdin = s.in
	cmd.Stdout = s.out
	cmd.Stderr = s.err
	if err := cmd.Start(); err != nil {
		return err
	}

	jobID := s.addBackgroundJob(cmd, makeJobCommand(command, args))
	fmt.Fprintf(s.out, "[%d] %d\n", jobID, cmd.Process.Pid)

	go func(id int, process *exec.Cmd) {
		_ = process.Wait()
		s.markBackgroundJobDone(id)
	}(jobID, cmd)

	return nil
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
