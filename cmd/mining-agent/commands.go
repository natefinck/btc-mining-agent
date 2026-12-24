package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"mining-agent/internal/config"
	"mining-agent/internal/discovery"
	"mining-agent/internal/hardware"
	"mining-agent/internal/instance"
	"mining-agent/internal/miner"
	"mining-agent/internal/terminal"
	"mining-agent/internal/thermal"
)

func (o options) stateDir() string {
	// A launcher owns one installation, even across alternate --config files.
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		if filepath.Base(dir) == "bin" {
			return filepath.Dir(dir)
		}
	}
	return filepath.Dir(o.path)
}

func execute(ctx context.Context, o options) error {
	switch o.command {
	case "help":
		fmt.Print(usage)
		return nil
	case "version":
		fmt.Println("mining-agent", version)
		return nil
	case "check-miner":
		path, err := miner.Resolve(ctx, o.probe, ".")
		if err == nil {
			fmt.Println(path)
		}
		return err
	case "configured-miner":
		c, err := config.Load(o.path)
		if err == nil {
			fmt.Println(c.Executable)
		}
		return err
	}

	dir := o.stateDir()
	switch o.command {
	case "stop":
		var expectedPath string
		if o.explicitPath {
			expectedPath = o.path
		}
		if err := instance.Stop(dir, expectedPath); err != nil {
			return err
		}
		fmt.Println("Agent and miner stopped.")
		return nil
	case "status":
		s, err := instance.Status(dir)
		if errors.Is(err, instance.ErrStopped) {
			if latch := thermal.Latched(dir); latch != nil {
				return latch
			}
		}
		if err != nil {
			return err
		}
		if o.explicitPath && s.Path != o.path {
			return fmt.Errorf("the running agent uses %s, check --config", s.Path)
		}
		fmt.Printf("%s · %s · %s · worker %s\n", s.Device.Hostname, s.Address, s.Device.PoolURL, s.Device.Worker)
		fmt.Println(terminal.Status(s.Live, s.Device.Started))
		return nil
	case "devices":
		id, err := os.ReadFile(filepath.Join(filepath.Dir(o.path), ".mining-agent-id"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		ownID := strings.TrimSpace(string(id))
		if session, err := instance.Status(dir); err == nil {
			ownID = session.Device.ID
		}
		devices, err := discovery.Browse(ctx, ownID)
		if err != nil {
			return fmt.Errorf("browse LAN miners: %w", err)
		}
		if len(devices) == 0 {
			fmt.Println("No other mining agents found on the LAN.")
		}
		for _, device := range devices {
			fmt.Println(device)
		}
		return nil
	case "config":
		if len(o.changes) == 0 {
			s, err := instance.Status(dir)
			if err == nil && (!o.explicitPath || s.Path == o.path) {
				return printConfig(s.Config)
			}
			if err != nil && !errors.Is(err, instance.ErrStopped) {
				return err
			}
		}
	}

	doc, err := config.Read(o.path, o.changes)
	if err != nil {
		return fmt.Errorf("load %s: %w", o.path, err)
	}
	if o.command == "config" {
		return printConfig(doc.Config)
	}
	if o.command == "reset-thermal" {
		lock, err := instance.Acquire(dir)
		if err != nil {
			return err
		}
		defer lock.Close()
		monitor := hardware.WithSensorHelper(hardware.New(), doc.SensorCommand)
		reading, err := hardware.SampleFresh(ctx, monitor)
		if err != nil {
			return err
		}
		if err := thermal.Reset(dir, reading.Temperature, doc.TemperatureLimit); err != nil {
			return err
		}
		fmt.Println("Thermal shutdown cleared. Run ./mine start when ready.")
		return nil
	}
	if err := thermal.Latched(dir); err != nil && o.command != "check" {
		return err
	}
	if o.command == "restart" {
		active, err := instance.Status(dir)
		if err != nil && !errors.Is(err, instance.ErrStopped) {
			return err
		}
		if err == nil {
			// Check the replacement before stopping a healthy agent.
			if _, err := prepare(ctx, doc.Config, o.path, dir); err != nil {
				return err
			}
			if active.Config.API.Port != doc.API.Port {
				listener, err := listenAPI(doc.Config)
				if err != nil {
					return err
				}
				listener.Close()
			}
			if err := instance.Stop(dir, active.Path); err != nil {
				return err
			}
		}
	}
	if o.command == "check" {
		p, err := prepare(ctx, doc.Config, o.path, dir)
		if err != nil {
			return err
		}
		listener, err := listenAPI(doc.Config)
		if err != nil {
			return err
		}
		listener.Close()
		host := p.monitor.Host()
		if err := thermal.Latched(dir); err != nil {
			return fmt.Errorf("CPU temperature %.1f °C (%s). %w", *p.initial.Temperature, p.initial.TemperatureSource, err)
		}
		fmt.Printf("Validated %s · SHA-256d miner %s\nCPU %s · %d/%d threads · %.1f °C (%s) · shutdown at %g °C\nAPI %s available · pool %s\n",
			o.path, p.executable, host.CPUModel, doc.Threads, host.Threads, *p.initial.Temperature, p.initial.TemperatureSource,
			doc.TemperatureLimit, listener.Addr(), p.endpoint)
		return nil
	}
	lock, err := instance.Acquire(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := thermal.Latched(dir); err != nil {
		return err
	}
	return run(ctx, o, doc, dir)
}

func printConfig(c config.Config) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(data)
	return err
}

type prepared struct {
	executable, endpoint, poolHost string
	poolPort                       int
	monitor                        hardware.Monitor
	initial                        hardware.Metrics
}

func prepare(ctx context.Context, c config.Config, path, dir string) (prepared, error) {
	var p prepared
	var err error
	p.endpoint, p.poolHost, p.poolPort, err = c.PoolEndpoint()
	if err != nil {
		return p, err
	}
	if _, err := miner.Arguments(p.endpoint, c.PayoutAddress, c.Threads, c.Args); err != nil {
		return p, err
	}
	p.executable, err = miner.Resolve(ctx, c.Executable, filepath.Dir(path), dir)
	if err != nil {
		return p, err
	}
	p.monitor = hardware.WithSensorHelper(hardware.New(), c.SensorCommand)
	p.initial, err = hardware.SampleFresh(ctx, p.monitor)
	if err != nil {
		return p, fmt.Errorf("poll CPU temperature: %w", err)
	}
	status, err := thermal.Assess(p.initial.Temperature, c.TemperatureLimit)
	if status == thermal.Unavailable {
		if p.initial.TemperatureError != nil {
			return p, fmt.Errorf("CPU temperature unavailable: %w", p.initial.TemperatureError)
		}
		return p, errors.New("CPU temperature unavailable. Check the native CPU sensor or configure sensor_command, then run ./mine check")
	}
	return p, err
}

func listenAPI(c config.Config) (net.Listener, error) {
	address := net.JoinHostPort(c.API.Bind, strconv.Itoa(c.API.Port))
	family := "tcp6"
	if net.ParseIP(c.API.Bind).To4() != nil {
		family = "tcp4"
	}
	listener, err := net.Listen(family, address)
	if err != nil {
		return nil, fmt.Errorf("cannot listen on API %s, check --bind and choose a free --port: %w", address, err)
	}
	return listener, nil
}
