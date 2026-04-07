package main

import (
	"os/exec"
	"strings"
)

type job struct {
	id       int
	pid      int
	command  string
	done     bool
	reported bool
}

func (s *Shell) addBackgroundJob(cmd *exec.Cmd, command string) int {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	s.nextJobID++
	id := s.nextJobID
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	s.jobs = append(s.jobs, job{
		id:      id,
		pid:     pid,
		command: command,
	})
	return id
}

func (s *Shell) markBackgroundJobDone(id int) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	for i := range s.jobs {
		if s.jobs[i].id == id {
			s.jobs[i].done = true
			return
		}
	}
}

func (s *Shell) jobsForDisplay() []job {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	display := make([]job, 0, len(s.jobs))
	filtered := s.jobs[:0]
	for _, j := range s.jobs {
		if j.done && j.reported {
			continue
		}
		display = append(display, j)
		if j.done {
			j.reported = true
		}
		filtered = append(filtered, j)
	}
	s.jobs = filtered
	return display
}

func makeJobCommand(command string, args []string) string {
	if len(args) == 0 {
		return command
	}
	return command + " " + strings.Join(args, " ")
}
