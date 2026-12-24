package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"mining-agent/internal/instance"
	"mining-agent/internal/miner"
	"mining-agent/internal/thermal"
)

// The test binary supplies the miner's informational probes and a child that
// waits for shutdown. No pool connections or production sensor changes.
func TestMain(m *testing.M) {
	if os.Getenv("MINING_AGENT_TEST_CHILD") == "1" && len(os.Args) > 1 {
		switch {
		case os.Args[1] == "--version":
			fmt.Println("cpuminer-opt fixture")
		case os.Args[1] == "--fixture-sensor":
			data, err := os.ReadFile(os.Args[2])
			if err != nil {
				os.Exit(1)
			}
			fmt.Print(string(data))
		case os.Args[1] == "--algo=sha256d" && os.Args[2] == "--help":
			fmt.Println("  sha256d  Double SHA-256")
		case os.Args[1] == "--algo=sha256d":
			ctx, done := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
			defer done()
			fmt.Println("Stratum connection established")
			fmt.Println("Total: 1.5 Gh/s")
			<-ctx.Done()
		default:
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestAgentLifecycle(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skip("loopback unavailable in this test environment")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("MINING_AGENT_TEST_CHILD", "1")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	sensor := filepath.Join(dir, "reading.json")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	writeTemperature := func(temp int) {
		t.Helper()
		if err := os.WriteFile(sensor, []byte(fmt.Sprintf(`{"cpuTemperatureC":%d}`, temp)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeTemperature(65)
	original := fmt.Sprintf("payout_address: %s\nmining_executable: '%s'\nsensor_command: ['%s', '--fixture-sensor', '%s']\napi:\n  port: %d\n",
		testAddress, executable, executable, sensor, listener.Addr().(*net.TCPAddr).Port)
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := func(args ...string) options {
		t.Helper()
		o, err := parse(append(args, "--config", path))
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	start := command("start", "--headless", "--worker", "temporary")
	if err := execute(ctx, start); err == nil || !strings.Contains(err.Error(), "free --port") {
		t.Fatalf("should reject an occupied port: %v", err)
	}
	listener.Close()
	launch := func(o options) <-chan error {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- execute(ctx, o) }()
		for ctx.Err() == nil {
			select {
			case err := <-done:
				t.Fatalf("unexpected exit: %v", err)
			default:
			}
			if s, err := instance.Status(dir); err == nil && s.Live.Miner.State == miner.Running && s.Live.Miner.Hashrate != nil {
				return done
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("agent did not start")
		return nil
	}
	done := launch(start)
	if err := execute(ctx, start); !errors.Is(err, instance.ErrRunning) {
		t.Fatalf("duplicate start: %v", err)
	}
	if err := instance.Stop(dir, path+".other"); err == nil {
		t.Fatal("stopped a different configuration")
	}
	if current, _ := os.ReadFile(path); string(current) != original {
		t.Fatal("session override changed YAML")
	}
	if err := execute(ctx, command("stop")); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	done = launch(command("start", "--headless", "--worker", "saved", "--save"))
	if current, _ := os.ReadFile(path); !strings.Contains(string(current), "worker_name: saved") {
		t.Fatal("save did not persist worker name")
	}
	writeTemperature(75)
	if err := <-done; !errors.Is(err, thermal.ErrCutoff) {
		t.Fatalf("expected cutoff, got %v", err)
	}
	writeTemperature(65)
	for _, name := range []string{"start", "restart"} {
		if err := execute(ctx, command(name)); err == nil || !strings.Contains(err.Error(), "reset-thermal") {
			t.Fatalf("%s bypassed the latch: %v", name, err)
		}
	}
	if err := execute(ctx, command("reset-thermal")); err != nil {
		t.Fatal(err)
	}
	if _, err := instance.Status(dir); !errors.Is(err, instance.ErrStopped) {
		t.Fatal("reset should not start an agent")
	}
}
