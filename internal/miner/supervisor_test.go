package miner

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"testing"
	"time"

	"mining-agent/internal/mininglog"
)

func TestMinerChild(t *testing.T) {
	if !slices.Contains(os.Args, "--") {
		return
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	fmt.Println("Stratum connection established")
	fmt.Println("Thread 0, CPU 0: 15 Mh/s")
	if os.Args[len(os.Args)-1] == "crash" {
		time.Sleep(300 * time.Millisecond)
		os.Exit(7)
	}
	<-signals
	os.Exit(0)
}

func TestRestartAfterExit(t *testing.T) {
	s, stop := runTestMiner(t, "crash")
	defer stop()
	waitSnapshot(t, s, func(v Snapshot) bool { return v.State == Backoff && v.Restarts == 1 && v.LastError != "" })
	waitSnapshot(t, s, func(v Snapshot) bool { return v.State == Running && v.Restarts == 1 })
}

func TestPauseResumeAndShutdown(t *testing.T) {
	s, stop := runTestMiner(t, "wait")
	defer stop()
	active := func(v Snapshot) bool { return v.State == Running && v.Pool == mininglog.Connected && v.Hashrate != nil }
	waitSnapshot(t, s, active)
	s.SetPaused(true)
	waitSnapshot(t, s, func(v Snapshot) bool {
		return v.State == Paused && v.Pool == mininglog.Disconnected && v.Hashrate == nil
	})
	s.SetPaused(false)
	waitSnapshot(t, s, active)
	stop()
	if v := s.Snapshot(time.Now()); v.State != Stopped || v.Hashrate != nil || v.Restarts != 0 {
		t.Fatalf("incorrect final state: %+v", v)
	}
}

func runTestMiner(t *testing.T, mode string) (*Supervisor, func()) {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := New(Command{Path: path, Args: []string{"-test.run=^TestMinerChild$", "--", mode}}, 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	return s, func() {
		t.Helper()
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("supervisor did not finish reaping child")
		}
	}
}

func waitSnapshot(t *testing.T, s *Supervisor, condition func(Snapshot) bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if condition(s.Snapshot(time.Now())) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected process state did not arrive: %+v", s.Snapshot(time.Now()))
}
