package miner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"

	"mining-agent/internal/mininglog"
	"mining-agent/internal/thermal"
)

type State string

const (
	Starting State = "starting"
	Running  State = "running"
	Backoff  State = "retrying"
	Paused   State = "thermal_paused"
	Stopped  State = "stopped"
)

type Snapshot struct {
	mininglog.Stats
	State     State
	Uptime    uint64
	Restarts  uint64
	LastError string
}

type Supervisor struct {
	Command Command
	Threads int
	Log     *slog.Logger
	OnLine  func(string)
	// OnStart acknowledges the first child launch to the CLI.
	OnStart func(error)

	mu        sync.Mutex
	state     State
	start     time.Time
	parser    *mininglog.Parser
	restarts  uint64
	lastError string
	paused    bool
	changed   chan struct{}
}

func New(command Command, threads int, log *slog.Logger) *Supervisor {
	return &Supervisor{Command: command, Threads: threads, Log: log, state: Starting, changed: make(chan struct{}, 1)}
}

func (s *Supervisor) Snapshot(now time.Time) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := Snapshot{State: s.state, Restarts: s.restarts, LastError: s.lastError}
	if s.parser != nil {
		v.Stats = s.parser.Snapshot(now)
	}
	if s.state != Running {
		v.Pool, v.Hashrate, v.Average = mininglog.Disconnected, nil, nil
	} else {
		v.Uptime = uint64(max(0, now.Sub(s.start)/time.Second))
	}
	return v
}

func (s *Supervisor) SetPaused(paused bool) {
	s.mu.Lock()
	if s.paused != paused {
		s.paused = paused
		select {
		case s.changed <- struct{}{}:
		default:
		}
	}
	s.mu.Unlock()
}

func (s *Supervisor) isPaused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

func (s *Supervisor) setState(state State) {
	s.mu.Lock()
	s.state = state
	s.mu.Unlock()
}

func (s *Supervisor) Run(ctx context.Context) {
	defer s.setState(Stopped)
	delay := time.Second
	for ctx.Err() == nil {
		if s.isPaused() {
			s.setState(Paused)
			select {
			case <-ctx.Done():
			case <-s.changed:
			}
			delay = time.Second
			continue
		}
		started := time.Now()
		err := s.runChild(ctx)
		if s.OnStart != nil {
			s.OnStart(err)
			return
		}
		if ctx.Err() != nil {
			return
		}
		if err == nil || s.isPaused() {
			continue
		}
		if time.Since(started) >= time.Minute {
			delay = time.Second
		}
		s.mu.Lock()
		s.state = Backoff
		s.restarts++
		s.lastError = fmt.Sprint(err)
		s.mu.Unlock()
		s.Log.Warn("miner exited; scheduling restart", "error", err, "delay", delay.String())
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
		case <-s.changed:
		case <-timer.C:
		}
		timer.Stop()
		delay = min(delay*2, 60*time.Second)
	}
}

func (s *Supervisor) runChild(ctx context.Context) error {
	s.setState(Starting)
	cmd := exec.Command(s.Command.Path, s.Command.Args...)
	cmd.WaitDelay = 2 * time.Second
	configureProcess(cmd)
	consume := func(line string) {
		s.mu.Lock()
		s.parser.Line(line, time.Now())
		s.mu.Unlock()
		if s.OnLine != nil {
			s.OnLine(line)
		}
	}
	out, stderr := &lineWriter{emit: consume}, &lineWriter{emit: consume}
	cmd.Stdout, cmd.Stderr = out, stderr
	s.mu.Lock()
	if s.paused || ctx.Err() != nil {
		s.mu.Unlock()
		return nil
	}
	s.parser = mininglog.New(s.Threads)
	s.mu.Unlock()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start miner: %w", err)
	}
	child, err := trackProcess(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	defer child.close()
	s.mu.Lock()
	s.state, s.start, s.lastError = Running, time.Now(), ""
	s.mu.Unlock()
	s.Log.Info("miner started", "pid", cmd.Process.Pid)
	if s.OnStart != nil {
		s.OnStart(nil)
		s.OnStart = nil
	}
	wait := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		out.flush()
		stderr.flush()
		wait <- err
	}()
	for {
		paused := s.isPaused()
		if ctx.Err() != nil || paused {
			if paused || errors.Is(context.Cause(ctx), thermal.ErrCutoff) {
				child.kill()
				<-wait
			} else {
				child.stop(wait)
			}
			s.Log.Info("miner stopped")
			return nil
		}
		select {
		case <-ctx.Done():
		case <-s.changed:
		case err := <-wait:
			if err == nil {
				return fmt.Errorf("miner exited unexpectedly with status 0")
			}
			return err
		}
	}
}

// Keep draining output even if a child writes an unusually long line.
type lineWriter struct {
	emit      func(string)
	line      []byte
	truncated bool
}

func (w *lineWriter) Write(p []byte) (int, error) {
	for _, b := range p {
		if b == '\n' {
			w.flush()
		} else if len(w.line) < 16384 {
			w.line = append(w.line, b)
		} else {
			w.truncated = true
		}
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	if len(w.line) == 0 {
		return
	}
	line := strings.TrimRight(string(w.line), "\r")
	if w.truncated {
		line += " [truncated]"
	}
	w.emit(line)
	w.line = w.line[:0]
	w.truncated = false
}
