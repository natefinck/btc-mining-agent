package instance

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
)

func TestLockAndStaleRecord(t *testing.T) {
	dir := t.TempDir()
	lock, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if other, err := Acquire(dir); !errors.Is(err, ErrRunning) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("duplicate lock: %v", err)
	}
	if err := os.WriteFile(statePath(dir), []byte(`{"Port":1,"Token":"stale"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Stop(dir, ""); err == nil {
		t.Fatal("accepted invalid record")
	}
	lock.Close()
	if err := Stop(dir, ""); !errors.Is(err, ErrStopped) {
		t.Fatalf("stale files should not indicate a running agent: %v", err)
	}
}

func TestControlAuthentication(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, key := range []string{"incorrect", token} {
		client, server := net.Pipe()
		done := make(chan bool, 1)
		go func() {
			stopped := false
			handle(server, token, nil, func() { stopped = true })
			done <- stopped
		}()
		if err := json.NewEncoder(client).Encode(request{key, "stop"}); err != nil {
			t.Fatal(err)
		}
		var ack bool
		_ = json.NewDecoder(client).Decode(&ack)
		client.Close()
		if stopped := <-done; stopped != (key == token) || ack != stopped {
			t.Fatalf("bad authentication: %t, %t", stopped, ack)
		}
	}
}
