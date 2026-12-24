package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"mining-agent/internal/config"
)

const testAddress = "1BoatSLRHtKNngkdXEeobR76b53LETtpyT"

func TestCommandParsing(t *testing.T) {
	for _, cmd := range []string{"start", "stop", "restart", "check", "status", "config", "devices", "help", "version", "reset-thermal"} {
		o, err := parse([]string{cmd})
		if err != nil || o.command != cmd {
			t.Errorf("%s: %+v, %v", cmd, o, err)
		}
	}
	for _, args := range [][]string{
		{"start", "--local", "--lan"}, {"start", "--bind", "127.0.0.1", "--local"},
		{"start", "--lan", "--bind", "0.0.0.0"}, {"start", "--threads", "0"},
		{"start", "--threads", "-1"}, {"start", "--threads", "1.5"}, {"start", "--threads"},
		{"start", "--temp-limit", "0"}, {"start", "--temp-limit", "NaN"}, {"start", "--temp-limit", "75.01"},
		{"start", "--temp-limit", "Inf"}, {"start", "--port", "0"}, {"start", "--worker", ""},
		{"start", "--unknown"}, {"start", "extra"}, {"stop", "--save"}, {"status", "--threads", "1"},
		{"check", "--background"}, {"config", "--save"}, {"--check-miner", ""}, {"--version", "--check"},
		{"--configured-miner", "--save"}, {"start", "--config", "--lan"}, {"version", "extra"},
		{"start", "--threads", "1", "--threads", "2"}, {"start", "--lan", "--lan"},
	} {
		if _, err := parse(args); err == nil {
			t.Errorf("accepted invalid arguments %q", args)
		}
	}
	o, err := parse([]string{"--config", "mine.yaml", "--check", "--verbose", "--headless"})
	if err != nil || o.command != "check" || !o.verbose || !o.headless || filepath.Base(o.path) != "mine.yaml" {
		t.Fatalf("legacy flags: %+v, %v", o, err)
	}
}

func TestOverridesAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	original := "# Payout\npayout_address: '" + testAddress + "'\nworker_name: original # Keep this\npool:\n  url: stratum+tcp://old.example\n  port: 5432\napi:\n  port: 4028 # API port\nmining_executable: bin/cpuminer\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parse([]string{"start", "--config", path, "--worker", "new", "--threads", "1", "--port", "4029", "--lan",
		"--no-discovery", "--pool", "stratum+tcp://new.example:3334", "--temp-limit", "70.5", "--background", "--verbose"})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Read(path, o.changes)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, _, _, _ := doc.PoolEndpoint()
	if endpoint != "stratum+tcp://new.example:3334" || doc.API.Bind != "0.0.0.0" || doc.API.Port != 4029 ||
		doc.Discovery.Enabled || doc.TemperatureLimit != 70.5 || doc.WorkerName != "new" {
		t.Fatalf("incorrect effective config: %+v", doc)
	}
	unchanged, _ := os.ReadFile(path)
	if string(unchanged) != original {
		t.Fatal("read modified the YAML")
	}
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(path)
	for _, want := range []string{"# Payout", "# Keep this", "# API port", "mining_executable: bin/cpuminer", "worker_name: new"} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("lost %q in %s", want, saved)
		}
	}
	if strings.Contains(string(saved), "background") || strings.Contains(string(saved), "verbose") {
		t.Error("persisted runtime flags")
	}
	for _, pair := range [][]string{
		{"--threads", strconv.Itoa(runtime.NumCPU() + 1)}, {"--port", "65536"},
		{"--bind", "bad-ip"}, {"--address", testAddress[:len(testAddress)-1] + "X"},
		{"--worker", "bad name"}, {"--pool", "https://pool.example"}, {"--pool", "stratum+tcp://host:99/path"},
	} {
		o, err := parse(append([]string{"start"}, pair...))
		if err == nil {
			_, err = config.Read(path, o.changes)
		}
		if err == nil {
			t.Errorf("accepted %v", pair)
		}
	}
	if err := os.WriteFile(path, []byte(original+"# New edit\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := doc.Save(); err == nil {
		t.Error("overwrote a concurrent edit")
	}
}
