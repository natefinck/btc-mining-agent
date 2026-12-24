package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"mining-agent/internal/config"
	"mining-agent/internal/thermal"
)

//go:embed help.txt
var usage string

type options struct {
	command, path, probe                string
	changes                             []config.Change
	save, verbose, headless, background bool
	explicitPath                        bool
}

func parse(args []string) (options, error) {
	o := options{command: "start", path: "config.yaml"}
	legacy := len(args) == 0 || strings.HasPrefix(args[0], "-")
	if !legacy {
		o.command, args = args[0], args[1:]
	}
	switch o.command {
	case "help", "version":
		if len(args) != 0 {
			return o, fmt.Errorf("%s takes no arguments", o.command)
		}
		return o, nil
	case "start", "restart", "status", "stop", "check", "config", "devices", "reset-thermal":
	default:
		return o, fmt.Errorf("unknown command %q, run ./mine help", o.command)
	}
	fs := flag.NewFlagSet(o.command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.path, "config", o.path, "")
	if legacy {
		fs.Bool("check", false, "")
		fs.Bool("version", false, "")
		fs.Bool("configured-miner", false, "")
		fs.StringVar(&o.probe, "check-miner", "", "")
	}
	if o.command == "start" || o.command == "restart" {
		fs.BoolVar(&o.save, "save", false, "")
		fs.BoolVar(&o.verbose, "verbose", false, "")
		fs.BoolVar(&o.headless, "headless", false, "")
		fs.BoolVar(&o.background, "background", false, "")
	}
	var bindMode string
	if o.command == "start" || o.command == "restart" || o.command == "check" || o.command == "config" {
		for _, setting := range []struct{ flag, field string }{
			{"threads", "cpu_threads"}, {"temp-limit", "temperature_limit_c"},
			{"pool", "pool.url"}, {"address", "payout_address"}, {"worker", "worker_name"},
			{"port", "api.port"}, {"bind", "api.bind"},
		} {
			fs.Func(setting.flag, "", func(raw string) error {
				if raw == "" || strings.HasPrefix(raw, "-") {
					return errors.New("expected a nonempty value")
				}
				var value any = raw
				switch setting.flag {
				case "threads", "port":
					n, err := strconv.Atoi(raw)
					if err != nil || n < 1 {
						return errors.New("expected a positive whole number")
					}
					value = n
				case "temp-limit":
					n, err := strconv.ParseFloat(raw, 64)
					if err != nil || math.IsNaN(n) || n < 20 || n > thermal.HardLimitC {
						return errors.New("expected a temperature between 20 and 75 °C")
					}
					value = n
				case "pool":
					o.changes = append(o.changes, config.Change{Field: "pool.port", Value: 0})
				case "bind":
					bindMode = "bind"
				}
				o.changes = append(o.changes, config.Change{Field: setting.field, Value: value})
				return nil
			})
		}
		fs.Bool("lan", false, "")
		fs.Bool("local", false, "")
		fs.Bool("no-discovery", false, "")
	}
	seen := make(map[string]bool)
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if seen[name] {
			return o, fmt.Errorf("duplicate option --%s", name)
		}
		seen[name] = true
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			if len(args) != 1 {
				return o, errors.New("use --help without other options")
			}
			o.command = "help"
			return o, nil
		}
		return o, fmt.Errorf("%w, run ./mine help", err)
	}
	if fs.NArg() != 0 {
		return o, fmt.Errorf("unexpected argument %q, run ./mine help", fs.Arg(0))
	}
	var parseError error
	var modes int
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "check", "version", "configured-miner", "check-miner":
			modes++
			o.command = f.Name
		case "config":
			o.explicitPath = true
		case "local", "lan":
			if bindMode != "" {
				parseError = errors.New("choose only one of --bind, --local and --lan")
			}
			bindMode = f.Name
			bind := "127.0.0.1"
			if f.Name == "lan" {
				bind = "0.0.0.0"
			}
			o.changes = append(o.changes, config.Change{Field: "api.bind", Value: bind})
		case "no-discovery":
			o.changes = append(o.changes, config.Change{Field: "discovery.enabled", Value: false})
		}
		if _, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && f.Value.String() == "false" {
			parseError = fmt.Errorf("omit --%s to leave it disabled", f.Name)
		}
	})
	if parseError != nil {
		return o, parseError
	}
	if modes > 1 || modes != 0 && (o.background || o.save || o.command != "check" && (len(o.changes) != 0 || o.headless || o.verbose)) {
		return o, errors.New("incompatible commands or options")
	}
	if o.command == "check-miner" && (o.probe == "" || strings.HasPrefix(o.probe, "-")) {
		return o, errors.New("--check-miner requires an executable path")
	}
	if o.path == "" || strings.HasPrefix(o.path, "-") {
		return o, errors.New("--config requires a file path")
	}
	if o.command == "version" && o.explicitPath {
		return o, errors.New("version takes no configuration")
	}
	o.path, parseError = filepath.Abs(o.path)
	return o, parseError
}
