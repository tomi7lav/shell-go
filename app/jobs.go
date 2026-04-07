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

type jobNotification struct {
	job    job
	marker rune
}

func (s *Shell) addBackgroundJob(cmd *exec.Cmd, command string) int {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	id := 1
	for {
		inUseByRunningJob := false
		for i := range s.jobs {
			if s.jobs[i].id == id && !s.jobs[i].done {
				inUseByRunningJob = true
				break
			}
		}
		if !inUseByRunningJob {
			break
		}
		id++
	}

	// Reclaim this id by removing finished jobs that still carry it.
	filtered := s.jobs[:0]
	for _, j := range s.jobs {
		if j.id == id && j.done {
			continue
		}
		filtered = append(filtered, j)
	}
	s.jobs = filtered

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
	for i := range s.jobs {
		j := s.jobs[i]
		display = append(display, j)
		if s.jobs[i].done {
			s.jobs[i].reported = true
		}
	}
	return display
}

func (s *Shell) reapJobs() {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	filtered := s.jobs[:0]
	for _, j := range s.jobs {
		if j.done && j.reported {
			continue
		}
		filtered = append(filtered, j)
	}
	s.jobs = filtered
}

func (s *Shell) doneJobsForNotification() []jobNotification {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	notifications := make([]jobNotification, 0)
	for i := range s.jobs {
		if !s.jobs[i].done || s.jobs[i].reported {
			continue
		}
		notifications = append(notifications, jobNotification{
			job:    s.jobs[i],
			marker: jobMarker(i, len(s.jobs)),
		})
		s.jobs[i].reported = true
	}
	return notifications
}

func jobMarker(i, total int) rune {
	marker := ' '
	if i == total-1 {
		marker = '+'
	} else if i == total-2 {
		marker = '-'
	}
	return marker
}

func makeJobCommand(command string, args []string) string {
	if len(args) == 0 {
		return command
	}
	return command + " " + strings.Join(args, " ")
}
