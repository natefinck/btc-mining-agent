package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"mining-agent/internal/api"
	"mining-agent/internal/config"
	"mining-agent/internal/discovery"
	"mining-agent/internal/hardware"
	"mining-agent/internal/logfile"
	"mining-agent/internal/miner"
	"mining-agent/internal/terminal"
	"mining-agent/internal/thermal"
)

var version = "0.1.0"

const sensorInterval = 2 * time.Second

func main() {
	configPath := flag.String("config", "config.yaml", "path to the YAML configuration")
	verbose := flag.Bool("verbose", false, "display raw mining process output")
	headless := flag.Bool("headless", false, "disable the terminal interface and emit JSON logs")
	showVersion := flag.Bool("version", false, "print the agent version")
	check := flag.Bool("check", false, "validate configuration, miner and temperature without starting mining")
	checkMiner := flag.String("check-miner", "", "verify a cpuminer-opt executable and print its absolute path")
	configuredMiner := flag.Bool("configured-miner", false, "print the miner setting from the validated configuration")
	flag.Parse()
	var probeRequested bool
	flag.Visit(func(f *flag.Flag) { probeRequested = probeRequested || f.Name == "check-miner" })
	if *showVersion {
		fmt.Println("mining-agent", version)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch {
	case probeRequested && *checkMiner == "":
		err = errors.New("--check-miner requires an executable path")
	case probeRequested:
		var path string
		path, err = miner.Resolve(ctx, *checkMiner, ".")
		if err == nil {
			fmt.Println(path)
		}
	case *configuredMiner:
		var c config.Config
		c, err = config.Load(*configPath)
		if err == nil {
			fmt.Println(c.Executable)
		} else {
			err = fmt.Errorf("load %s: %w", *configPath, err)
		}
	default:
		err = run(ctx, *configPath, *headless, *verbose, *check)
	}
	if err != nil {
		if *headless {
			slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("agent failed", "error", err)
		} else {
			fmt.Fprintln(os.Stderr, "mining-agent:", err)
		}
		os.Exit(1)
	}
}

func run(parent context.Context, path string, headless, verbose, check bool) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	c, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}
	executable, err := miner.Resolve(ctx, c.Executable, filepath.Dir(path))
	if err != nil {
		return err
	}
	endpoint, poolHost, poolPort, err := c.PoolEndpoint()
	if err != nil {
		return err
	}
	monitor := hardware.WithSensorHelper(hardware.New(), c.SensorCommand)
	preflight := func() (hardware.Metrics, error) {
		reading, err := hardware.SampleFresh(ctx, monitor)
		if err != nil {
			return reading, fmt.Errorf("poll CPU temperature: %w", err)
		}
		status, err := thermal.Assess(reading.Temperature, c.TemperatureLimit)
		if status == thermal.Unavailable {
			if reading.TemperatureError != nil {
				return reading, fmt.Errorf("CPU temperature unavailable: %w", reading.TemperatureError)
			}
			return reading, errors.New("CPU temperature unavailable. Check access to the native CPU sensor or configure sensor_command, then rerun with --check (see README)")
		}
		return reading, err
	}
	sampledAt := time.Now()
	initial, err := preflight()
	if err != nil {
		return err
	}
	if check {
		if _, err := miner.Arguments(endpoint, c.PayoutAddress, c.Threads, c.Args); err != nil {
			return err
		}
		fmt.Printf("Validated configuration and SHA-256d miner %s. CPU temperature %.1f °C (%s). Shutdown threshold %.1f °C.\n",
			executable, *initial.Temperature, initial.TemperatureSource, c.TemperatureLimit)
		return nil
	}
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
	if headless {
		logOutput = io.MultiWriter(os.Stderr, logs)
	}
	log := slog.New(slog.NewJSONHandler(logOutput, nil))
	rawLog := slog.New(slog.NewJSONHandler(logs, nil))
	device := api.Device{Hostname: hostname, ID: id, Version: version, Host: monitor.Host(), Threads: c.Threads,
		PoolHost: poolHost, PoolPort: poolPort, PoolURL: endpoint, Worker: worker, StratumUser: user, Started: time.Now()}

	address := net.JoinHostPort(c.API.Bind, strconv.Itoa(c.API.Port))
	bind := &net.TCPAddr{IP: net.ParseIP(c.API.Bind), Port: c.API.Port}
	// Use a single address family so the actual listener and advertised addresses agree.
	family := "tcp6"
	if bind.IP.To4() != nil {
		family = "tcp4"
	}
	listener, err := net.Listen(family, address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	defer listener.Close()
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
		if verbose || !(strings.Contains(line, "Thread ") && strings.Contains(line, "h/s")) {
			if verbose && headless {
				log.Info("miner output", "line", line)
			} else {
				rawLog.Info("miner output", "line", line)
			}
		}
		if verbose && !headless {
			select {
			case lines <- line:
			default:
			}
		}
	}

	var mu sync.RWMutex
	var metrics hardware.Metrics
	var thermalStatus thermal.Status
	sample := func(next hardware.Metrics) {
		previous := thermalStatus
		current, cutoff := thermal.Assess(next.Temperature, c.TemperatureLimit)
		if cutoff != nil {
			cancel(cutoff)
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
		initial, err = preflight()
		if err != nil {
			return err
		}
	}
	sample(initial)
	log.Info("agent started", "version", version, "hostname", hostname, "os", device.Host.OS, "arch", device.Host.Architecture,
		"cpuModel", device.Host.CPUModel, "cpuThreads", device.Host.Threads, "miningThreads", c.Threads,
		"miner", executable, "pool", endpoint, "worker", worker, "api", address, "discovery", discoveryStatus,
		"temperatureC", initial.Temperature, "thermalLimitC", c.TemperatureLimit)

	server := &http.Server{Handler: api.Handler(device, get), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
	var tasks sync.WaitGroup
	tasks.Add(1)
	go func() { defer tasks.Done(); supervisor.Run(ctx) }()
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
	if !headless {
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			terminal.Run(ctx, os.Stdout, device, address, executable, get, verbose, lines)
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
	log.Info("agent stopped")
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return cause
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
