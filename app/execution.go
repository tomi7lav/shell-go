package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

func (s *Shell) executeLine(rawLine string) bool {
	line, _, _ := s.autocompleteBuiltins(rawLine)
	tokens := parseTokens(line)
	if len(tokens) == 0 {
		return false
	}
	s.history = append(s.history, line)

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
	type pipelineStage struct {
		wait func() error
	}
	stages := make([]pipelineStage, 0, len(commands))
	currentIn := io.Reader(s.in)

	for i, command := range commands {
		if command.background {
			return fmt.Errorf("background execution with pipelines is not supported")
		}
		if command.redirectOut != "" || command.redirectErr != "" {
			return fmt.Errorf("redirects within pipelines are not supported")
		}

		stageOut := io.Writer(s.out)
		var stageOutCloser io.Closer
		if i < len(commands)-1 {
			pipeReader, pipeWriter := io.Pipe()
			stageOut = pipeWriter
			stageOutCloser = pipeWriter
			if _, isBuiltin := s.builtins[command.name]; isBuiltin {
				stage := s.startBuiltinPipelineStage(command, currentIn, stageOut, stageOutCloser, i > 0)
				stages = append(stages, stage)
			} else {
				stage, err := s.startExternalPipelineStage(command, currentIn, stageOut, stageOutCloser)
				if err != nil {
					_ = pipeReader.Close()
					return err
				}
				stages = append(stages, stage)
			}
			currentIn = pipeReader
			continue
		}

		if _, isBuiltin := s.builtins[command.name]; isBuiltin {
			stage := s.startBuiltinPipelineStage(command, currentIn, stageOut, stageOutCloser, i > 0)
			stages = append(stages, stage)
			continue
		}

		stage, err := s.startExternalPipelineStage(command, currentIn, stageOut, stageOutCloser)
		if err != nil {
			return err
		}
		stages = append(stages, stage)
	}

	var firstErr error
	for _, stage := range stages {
		if err := stage.wait(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Shell) startExternalPipelineStage(command parsedCommand, in io.Reader, out io.Writer, outCloser io.Closer) (struct{ wait func() error }, error) {
	cmd := exec.Command(command.name, command.args...)
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = s.err
	if err := cmd.Start(); err != nil {
		if outCloser != nil {
			_ = outCloser.Close()
		}
		return struct{ wait func() error }{}, commandExecError{command: command.name, err: err}
	}

	return struct{ wait func() error }{
		wait: func() error {
			err := cmd.Wait()
			if outCloser != nil {
				_ = outCloser.Close()
			}
			if err != nil {
				return commandExecError{command: command.name, err: err}
			}
			return nil
		},
	}, nil
}

func (s *Shell) startBuiltinPipelineStage(command parsedCommand, in io.Reader, out io.Writer, outCloser io.Closer, consumeInput bool) struct{ wait func() error } {
	errCh := make(chan error, 1)
	go func() {
		var drainDone chan struct{}
		if consumeInput {
			drainDone = make(chan struct{})
			go func() {
				_, _ = io.Copy(io.Discard, in)
				close(drainDone)
			}()
		}

		err := s.runBuiltinInPipeline(command, in, out, s.err)
		if drainDone != nil {
			<-drainDone
		}
		if outCloser != nil {
			_ = outCloser.Close()
		}
		errCh <- err
	}()

	return struct{ wait func() error }{
		wait: func() error {
			return <-errCh
		},
	}
}

func (s *Shell) runBuiltinInPipeline(command parsedCommand, in io.Reader, out io.Writer, errOut io.Writer) error {
	if command.name == "exit" || command.name == "cd" || command.name == "jobs" {
		return fmt.Errorf("%s: cannot be used in pipelines", command.name)
	}

	pipelineShell := &Shell{
		in:  in,
		out: out,
		err: errOut,
	}
	pipelineShell.builtins = map[string]builtinHandler{
		"echo":    pipelineShell.handleEcho,
		"type":    pipelineShell.handleType,
		"exit":    pipelineShell.handleExit,
		"pwd":     pipelineShell.handlePwd,
		"cd":      pipelineShell.handleCd,
		"jobs":    pipelineShell.handleJobs,
		"history": pipelineShell.handleHistory,
	}

	handler, ok := pipelineShell.builtins[command.name]
	if !ok {
		return commandExecError{command: command.name, err: exec.ErrNotFound}
	}

	if err := handler(command.args); err != nil {
		if errors.Is(err, errExitShell) {
			return fmt.Errorf("exit: cannot be used in pipelines")
		}
		return err
	}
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
