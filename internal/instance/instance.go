package instance

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"mining-agent/internal/api"
	"mining-agent/internal/config"
)

var (
	ErrRunning = errors.New("an agent already owns this installation, use ./mine status or ./mine stop")
	ErrStopped = errors.New("no agent is running, use ./mine start")
)

// The kernel releases the lock when the owner exits, including after a crash.
// Keep the lock file in place so contenders always lock the same file.
func Acquire(dir string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(dir, ".mining-agent.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := lock(file); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

type record struct {
	Port  int
	Token string
}

type request struct {
	Token   string
	Command string
}

type Snapshot struct {
	Device  api.Device
	Live    api.Live
	Address string
	Config  config.Config
	Path    string
}

func statePath(dir string) string {
	return filepath.Join(dir, ".mining-agent-session")
}

// Serve runs a dedicated local control channel while the caller holds the lock.
// Its random per-run capability is never sent to the public telemetry server.
func Serve(dir string, snapshot func() Snapshot, stop func()) (func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("open local control channel: %w", err)
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		listener.Close()
		return nil, err
	}
	state := record{listener.Addr().(*net.TCPAddr).Port, hex.EncodeToString(secret[:])}
	file, err := os.CreateTemp(dir, ".mining-agent-session-*")
	if err != nil {
		listener.Close()
		return nil, err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(state)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), statePath(dir))
	}
	if err != nil {
		listener.Close()
		return nil, fmt.Errorf("publish agent session: %w", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			handle(conn, state.Token, snapshot, stop)
		}
	}()
	return func() {
		listener.Close()
		<-done
		_ = os.Remove(statePath(dir))
	}, nil
}

func handle(conn net.Conn, token string, snapshot func() Snapshot, stop func()) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	var req request
	if json.NewDecoder(io.LimitReader(conn, 1024)).Decode(&req) != nil ||
		subtle.ConstantTimeCompare([]byte(req.Token), []byte(token)) != 1 {
		return
	}
	switch req.Command {
	case "status":
		_ = json.NewEncoder(conn).Encode(snapshot())
	case "stop":
		_ = json.NewEncoder(conn).Encode(true)
		stop()
	}
}

func current(dir string) (record, error) {
	var rec record
	file, err := Acquire(dir)
	if err == nil {
		file.Close()
		return rec, ErrStopped
	}
	if !errors.Is(err, ErrRunning) {
		return rec, err
	}
	data, err := os.ReadFile(statePath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return rec, errors.New("agent is starting or stopping, retry shortly")
	}
	if err != nil {
		return rec, err
	}
	if json.Unmarshal(data, &rec) != nil || rec.Port < 1 || rec.Port > 65535 || len(rec.Token) != 64 {
		return rec, errors.New("invalid session record, check the running agent")
	}
	return rec, nil
}

func requestAgent(rec record, command string, result any) error {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(rec.Port))
	conn, err := net.DialTimeout("tcp4", address, 2*time.Second)
	if err != nil {
		return fmt.Errorf("connect to local agent: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := json.NewEncoder(conn).Encode(request{rec.Token, command}); err != nil {
		return err
	}
	if err := json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(result); err != nil {
		return fmt.Errorf("agent did not confirm %s: %w", command, err)
	}
	return nil
}

func Status(dir string) (Snapshot, error) {
	var result Snapshot
	rec, err := current(dir)
	if err != nil {
		return result, err
	}
	err = requestAgent(rec, "status", &result)
	return result, err
}

func Stop(dir, expectedPath string) error {
	rec, err := current(dir)
	if err != nil {
		return err
	}
	if expectedPath != "" {
		var active Snapshot
		if err := requestAgent(rec, "status", &active); err != nil {
			return err
		}
		if active.Path != expectedPath {
			return fmt.Errorf("the running agent uses %s, check --config before stopping", active.Path)
		}
	}
	var ack bool
	if err := requestAgent(rec, "stop", &ack); err != nil {
		return err
	}
	if !ack {
		return errors.New("agent declined shutdown")
	}
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		file, err := Acquire(dir)
		if err == nil {
			file.Close()
			return nil
		}
		if !errors.Is(err, ErrRunning) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("agent is still shutting down, check mining-agent.log")
}
