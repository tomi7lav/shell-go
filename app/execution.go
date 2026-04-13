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

	pipeline, err := analyzePipelineTokens(tokens)
	if err != nil {
		fmt.Fprintln(s.err, err)
		return false
	}
	if len(pipeline.commands) == 0 {
		return false
	}

	notifyDone := pipeline.commands[0].name != "jobs"
	defer func() {
		if notifyDone {
			s.printDoneJobNotifications()
		}
	}()

	if len(pipeline.commands) > 1 {
		if err := s.runPipeline(pipeline.commands); err != nil {
			s.printExternalCommandError(err, pipeline.commands[len(pipeline.commands)-1].name)
		}
		return false
	}

	command := pipeline.commands[0]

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

		s.printExternalCommandError(execErr, command.name)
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

func (s *Shell) printExternalCommandError(err error, fallbackCommand string) {
	commandName := fallbackCommand
	var cmdErr commandExecError
	if errors.As(err, &cmdErr) {
		commandName = cmdErr.command
	}

	if errors.Is(err, exec.ErrNotFound) {
		fmt.Fprintf(s.err, "%s: command not found\n", commandName)
		return
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		// External process already wrote stderr; don't print Go's "exit status N".
		return
	}

	fmt.Fprintln(s.err, err)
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

type commandExecError struct {
	command string
	err     error
}

func (e commandExecError) Error() string {
	return e.err.Error()
}

func (e commandExecError) Unwrap() error {
	return e.err
}

func (s *Shell) runPipeline(commands []parsedCommand) error {
	cmds := make([]*exec.Cmd, 0, len(commands))
	var previousReader *os.File

	for i, command := range commands {
		if command.background {
			return fmt.Errorf("background execution with pipelines is not supported")
		}
		if command.redirectOut != "" || command.redirectErr != "" {
			return fmt.Errorf("redirects within pipelines are not supported")
		}

		cmd := exec.Command(command.name, command.args...)
		if i == 0 {
			cmd.Stdin = s.in
		} else {
			cmd.Stdin = previousReader
		}
		cmd.Stderr = s.err

		var nextReader *os.File
		if i == len(commands)-1 {
			cmd.Stdout = s.out
		} else {
			pipeReader, pipeWriter, err := os.Pipe()
			if err != nil {
				return err
			}
			cmd.Stdout = pipeWriter
			nextReader = pipeReader
		}

		if err := cmd.Start(); err != nil {
			if previousReader != nil {
				_ = previousReader.Close()
			}
			for _, startedCmd := range cmds {
				_ = startedCmd.Wait()
			}
			return commandExecError{command: command.name, err: err}
		}

		if previousReader != nil {
			_ = previousReader.Close()
		}
		if pipeWriter, ok := cmd.Stdout.(*os.File); ok && i < len(commands)-1 {
			_ = pipeWriter.Close()
		}

		previousReader = nextReader
		cmds = append(cmds, cmd)
	}

	var firstErr error
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil && firstErr == nil {
			firstErr = commandExecError{command: commands[i].name, err: err}
		}
	}
	return firstErr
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
