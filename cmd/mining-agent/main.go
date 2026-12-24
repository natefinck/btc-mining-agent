package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"mining-agent/internal/api"
	"mining-agent/internal/config"
	"mining-agent/internal/discovery"
	"mining-agent/internal/hardware"
	"mining-agent/internal/instance"
	"mining-agent/internal/logfile"
	"mining-agent/internal/miner"
	"mining-agent/internal/terminal"
	"mining-agent/internal/thermal"
)

var version = "0.1.0"

const sensorInterval = 2 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	o, err := parse(os.Args[1:])
	child := o.background && os.Getenv(backgroundEnv) == "1"
	if err == nil {
		if o.background && !child {
			err = launchBackground()
		} else {
			err = execute(ctx, o)
		}
	}
	if err != nil {
		if child {
			_ = json.NewEncoder(os.Stdout).Encode(launchResult{Error: err.Error()})
		} else if o.headless {
			slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("agent failed", "error", err)
		} else {
			fmt.Fprintln(os.Stderr, "mining-agent:", err)
		}
		os.Exit(1)
	}
}

func run(parent context.Context, o options, doc config.Document, dir string) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	c, path := doc.Config, o.path
	sampledAt := time.Now()
	p, err := prepare(ctx, c, path, dir)
	if err != nil {
		if errors.Is(err, thermal.ErrCutoff) {
			return errors.Join(fmt.Errorf("%w. After cooling, run ./mine reset-thermal", err), thermal.Record(dir, *p.initial.Temperature, c.TemperatureLimit))
		}
		return err
	}
	executable, endpoint, monitor := p.executable, p.endpoint, p.monitor
	initial := p.initial
	id, err := config.DeviceID(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("device identity: %w", err)
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "mining-agent"
	}
	worker := c.Worker(hostname, id)
	user := c.PayoutAddress + "." + worker
	args, err := miner.Arguments(endpoint, user, c.Threads, c.Args)
	if err != nil {
		return err
	}
	logs, err := logfile.Open(filepath.Join(filepath.Dir(path), "mining-agent.log"))
	if err != nil {
		return fmt.Errorf("open log: %w", err)
	}
	defer logs.Close()
	logOutput := io.Writer(logs)
	if o.headless && !o.background {
		logOutput = io.MultiWriter(os.Stderr, logs)
	}
	log := slog.New(slog.NewJSONHandler(logOutput, nil))
	rawLog := slog.New(slog.NewJSONHandler(logs, nil))
	device := api.Device{Hostname: hostname, ID: id, Version: version, Host: monitor.Host(), Threads: c.Threads,
		TemperatureLimit: c.TemperatureLimit, ConfigPath: path, PoolHost: p.poolHost, PoolPort: p.poolPort, PoolURL: endpoint, Worker: worker, StratumUser: user, Started: time.Now()}

	listener, err := listenAPI(c)
	if err != nil {
		return err
	}
	defer listener.Close()
	bind := listener.Addr().(*net.TCPAddr)
	address := bind.String()
	discoveryStatus := "disabled"
	if c.Discovery.Enabled && bind.IP.IsLoopback() {
		discoveryStatus = "localhost-only"
	}
	if c.Discovery.Enabled && !bind.IP.IsLoopback() {
		closeDiscovery, err := discovery.Advertise(bind, id, hostname, version)
		if err != nil {
			discoveryStatus = "unavailable"
			log.Warn("mDNS unavailable", "error", err)
		} else {
			defer closeDiscovery()
			discoveryStatus = "advertising"
		}
	}

	supervisor := miner.New(miner.Command{Path: executable, Args: args}, c.Threads, log)
	lines := make(chan string, 256)
	supervisor.OnLine = func(line string) {
		if o.verbose || !(strings.Contains(line, "Thread ") && strings.Contains(line, "h/s")) {
			if o.verbose && (o.headless || o.background) {
				log.Info("miner output", "line", line)
			} else {
				rawLog.Info("miner output", "line", line)
			}
		}
		if o.verbose && !o.headless && !o.background {
			select {
			case lines <- line:
			default:
			}
		}
	}

	var mu sync.RWMutex
	var metrics hardware.Metrics
	var thermalStatus thermal.Status
	var latchError error
	sample := func(next hardware.Metrics) {
		previous := thermalStatus
		current, cutoff := thermal.Assess(next.Temperature, c.TemperatureLimit)
		if cutoff != nil {
			cancel(cutoff)
			latchError = thermal.Record(dir, *next.Temperature, c.TemperatureLimit)
			if latchError != nil {
				log.Error("persist thermal shutdown", "error", latchError)
			}
		}
		supervisor.SetPaused(current != thermal.Monitoring)
		mu.Lock()
		metrics, thermalStatus = next, current
		mu.Unlock()
		if current != previous {
			if current == thermal.Unavailable || current == thermal.Cutoff {
				log.Warn("thermal monitoring", "status", current, "temperatureC", next.Temperature, "limitC", c.TemperatureLimit,
					"sensor", next.TemperatureSource, "error", next.TemperatureError)
			} else {
				log.Info("thermal monitoring", "status", current, "sensor", next.TemperatureSource)
			}
		}
	}
	get := func(now time.Time) api.Live {
		mu.RLock()
		defer mu.RUnlock()
		return api.Live{Miner: supervisor.Snapshot(now), Hardware: metrics, Thermal: thermalStatus, Discovery: discoveryStatus}
	}
	if time.Since(sampledAt) >= sensorInterval {
		initial, err = hardware.SampleFresh(ctx, monitor)
		if err != nil {
			return err
		}
	}
	sample(initial)
	if ctx.Err() != nil {
		return errors.Join(context.Cause(ctx), latchError)
	}
	if initial.Temperature == nil {
		return errors.New("CPU temperature unavailable during startup, run ./mine check")
	}
	closeControl, err := instance.Serve(dir, func() instance.Snapshot {
		effective := c
		effective.WorkerName = worker
		effective.Executable = executable
		effective.Pool.URL = endpoint
		effective.Pool.Port = p.poolPort
		return instance.Snapshot{Device: device, Live: get(time.Now()), Address: address, Config: effective, Path: path}
	}, func() { cancel(nil) })
	if err != nil {
		return err
	}
	defer closeControl()
	if o.save {
		if err := doc.Save(); err != nil {
			return fmt.Errorf("save %s: %w", path, err)
		}
	}
	log.Info("agent starting", "version", version, "hostname", hostname, "os", device.Host.OS, "arch", device.Host.Architecture,
		"cpuModel", device.Host.CPUModel, "cpuThreads", device.Host.Threads, "miningThreads", c.Threads,
		"config", path, "miner", executable, "pool", endpoint, "worker", worker, "api", address, "discovery", discoveryStatus,
		"temperatureC", initial.Temperature, "thermalLimitC", c.TemperatureLimit)

	server := &http.Server{Handler: api.Handler(device, get), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
	var tasks sync.WaitGroup
	started := make(chan error, 1)
	supervisor.OnStart = func(err error) { started <- err }
	tasks.Add(1)
	go func() { defer tasks.Done(); supervisor.Run(ctx) }()
	select {
	case err = <-started:
	case <-ctx.Done():
		err = context.Cause(ctx)
	}
	if err != nil {
		cancel(err)
		tasks.Wait()
		return err
	}
	if o.background {
		summary := terminal.Summary(device, address, executable, get(time.Now()))
		if err := json.NewEncoder(os.Stdout).Encode(launchResult{Summary: summary}); err != nil {
			cancel(err)
			tasks.Wait()
			return fmt.Errorf("confirm background launch: %w", err)
		}
		_ = os.Stdout.Close()
	}
	tasks.Add(1)
	go func() {
		defer tasks.Done()
		ticker := time.NewTicker(sensorInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reading, err := hardware.SampleFresh(ctx, monitor)
				if err != nil {
					cancel(fmt.Errorf("poll CPU temperature: %w", err))
					return
				}
				sample(reading)
			}
		}
	}()
	if !o.headless && !o.background {
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			terminal.Run(ctx, os.Stdout, device, address, executable, get, o.verbose, lines)
		}()
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
	case err = <-serverErr:
		cancel(nil)
	}
	shutdown, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	_ = server.Shutdown(shutdown)
	tasks.Wait()
	log.Info("agent stopped", "cause", context.Cause(ctx))
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return errors.Join(cause, latchError)
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
