package miner

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Command struct {
	Path string
	Args []string
}

var sha256d = regexp.MustCompile(`(?im)^[\t ]*sha256d([\t ]|\r?$)`)

func Resolve(ctx context.Context, configured, configDir string, fallbackDirs ...string) (string, error) {
	candidates := []string{configured}
	if configured == "" {
		candidates = nil
		for _, dir := range append([]string{configDir}, fallbackDirs...) {
			local := filepath.Join(dir, "bin", "cpuminer-opt")
			if runtime.GOOS == "windows" {
				local = filepath.Join(local, "cpuminer-opt.exe")
			}
			local, err := filepath.Abs(local)
			if err != nil {
				return "", err
			}
			if len(candidates) == 0 || local != candidates[0] {
				candidates = append(candidates, local)
			}
		}
		candidates = append(candidates, "cpuminer-opt", "cpuminer")
	}
	var failures []string
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", candidate, err))
			continue
		}
		path, err = filepath.Abs(path)
		if err != nil {
			return "", err
		}
		if err := probe(ctx, path); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", path, err))
		} else {
			return path, nil
		}
	}
	return "", fmt.Errorf("no compatible cpuminer-opt binary for %s/%s; set mining_executable (see README): %s", runtime.GOOS, runtime.GOARCH, strings.Join(failures, "; "))
}

func probe(ctx context.Context, path string) error {
	run := func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.WaitDelay = time.Second
		output, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return output, err
	}
	version, err := run("--version")
	if err != nil {
		return fmt.Errorf("--version failed: %w", err)
	}
	if !strings.Contains(strings.ToLower(string(version)), "cpuminer-opt") {
		return fmt.Errorf("did not identify itself as cpuminer-opt")
	}
	// The upstream CLI parses the algorithm before exiting through --help.
	help, err := run("--algo=sha256d", "--help")
	if err != nil {
		return fmt.Errorf("SHA-256d probe failed: %w", err)
	}
	if !sha256d.Match(help) {
		return fmt.Errorf("help does not list SHA-256d (sha256d)")
	}
	return nil
}

func Arguments(endpoint, user string, threads int, extra []string) ([]string, error) {
	args := []string{"--algo=sha256d", "--url=" + endpoint, "--user=" + user, "--pass=x",
		"--threads=" + strconv.Itoa(threads), "--no-color", "--hash-meter", "--scantime=5"}
	// Keep the child in the foreground and preserve the pool, telemetry and thread settings.
	switches := map[string]bool{
		"--no-redirect": false, "--no-extranonce": false, "--debug": false,
		"--protocol-dump": false, "--cpu-affinity": true, "--cpu-priority": true,
		"--retry-pause": true, "--retries": true, "--timeout": true, "--scantime": true,
	}
	for i := 0; i < len(extra); i++ {
		arg := extra[i]
		name, value, joined := strings.Cut(arg, "=")
		needsValue, allowed := switches[name]
		if !allowed || (joined && (!needsValue || value == "")) {
			return nil, fmt.Errorf("unsupported mining argument %q", name)
		}
		args = append(args, arg)
		if needsValue && !joined {
			i++
			if i == len(extra) || extra[i] == "" || strings.HasPrefix(extra[i], "--") {
				return nil, fmt.Errorf("missing value for %s", name)
			}
			args = append(args, extra[i])
		}
	}
	return args, nil
}
