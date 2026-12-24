package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"mining-agent/internal/thermal"
)

const DefaultPool = "stratum+tcp://solo.ckpool.org:3333"

type Config struct {
	PayoutAddress string `yaml:"payout_address"`
	WorkerName    string `yaml:"worker_name"`
	Pool          struct {
		URL  string `yaml:"url"`
		Port int    `yaml:"port"`
	} `yaml:"pool"`
	Executable       string   `yaml:"mining_executable"`
	Threads          int      `yaml:"cpu_threads"`
	Args             []string `yaml:"mining_args"`
	SensorCommand    []string `yaml:"sensor_command"`
	TemperatureLimit float64  `yaml:"temperature_limit_c"`
	API              struct {
		Bind string `yaml:"bind"`
		Port int    `yaml:"port"`
	} `yaml:"api"`
	Discovery struct {
		Enabled bool `yaml:"enabled"`
	} `yaml:"discovery"`
}

var (
	worker        = regexp.MustCompile(`^[A-Za-z0-9_-]{1,48}$`)
	workerInvalid = regexp.MustCompile(`[^a-z0-9_-]+`)
	deviceID      = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return decode(path, data)
}

func decodeYAML(data []byte, c *Config) error {
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(c); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("configuration must contain a single YAML document")
	}
	return nil
}

func decode(path string, data []byte) (Config, error) {
	var c Config
	c.Pool.URL, c.API.Bind, c.API.Port = DefaultPool, "127.0.0.1", 4028
	c.Threads, c.TemperatureLimit, c.Discovery.Enabled = 1, thermal.HardLimitC, true

	if err := decodeYAML(data, &c); err != nil {
		return c, err
	}
	if !validAddress(c.PayoutAddress) {
		return c, errors.New("payout_address must be a public mainnet Bitcoin receiving address")
	}
	if c.WorkerName != "" && !worker.MatchString(c.WorkerName) {
		return c, errors.New("worker_name must be 1–48 letters, numbers, underscores or hyphens")
	}
	if c.Threads < 1 || c.Threads > runtime.NumCPU() {
		return c, fmt.Errorf("cpu_threads must be between 1 and %d", runtime.NumCPU())
	}
	if net.ParseIP(c.API.Bind) == nil || c.API.Port < 1 || c.API.Port > 65535 {
		return c, errors.New("api requires an IP bind address and port between 1 and 65535")
	}
	if math.IsNaN(c.TemperatureLimit) || (c.TemperatureLimit != 0 && (c.TemperatureLimit < 20 || c.TemperatureLimit > 110)) {
		return c, errors.New("temperature_limit_c must be between 20 and 75 °C (legacy settings up to 110 °C and 0 use 75 °C)")
	}
	// Preserve existing configurations while enforcing the hard safety limit.
	if c.TemperatureLimit == 0 || c.TemperatureLimit > thermal.HardLimitC {
		c.TemperatureLimit = thermal.HardLimitC
	}
	if _, _, _, err := c.PoolEndpoint(); err != nil {
		return c, err
	}
	if len(c.SensorCommand) > 0 && !filepath.IsAbs(c.SensorCommand[0]) {
		return c, errors.New("sensor_command must start with an absolute executable path")
	}
	if c.Executable != "" && !filepath.IsAbs(c.Executable) && filepath.Base(c.Executable) != c.Executable {
		absolute, err := filepath.Abs(filepath.Join(filepath.Dir(path), c.Executable))
		if err != nil {
			return c, err
		}
		c.Executable = absolute
	}
	return c, nil
}

func (c Config) PoolEndpoint() (endpoint string, host string, port int, err error) {
	u, parseErr := url.Parse(c.Pool.URL)
	if parseErr != nil || u.Scheme != "stratum+tcp" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.HasSuffix(u.Host, ":") || !validHost(u.Hostname()) {
		return "", "", 0, errors.New("pool.url must be stratum+tcp://host[:port]")
	}
	port = 3333
	if u.Port() != "" {
		port, _ = strconv.Atoi(u.Port())
		if port < 1 || port > 65535 {
			return "", "", 0, errors.New("invalid port in pool.url")
		}
	}
	if c.Pool.Port != 0 {
		port = c.Pool.Port
	}
	if port < 1 || port > 65535 {
		return "", "", 0, errors.New("pool.port must be between 1 and 65535 or 0")
	}
	host = u.Hostname()
	return "stratum+tcp://" + net.JoinHostPort(host, strconv.Itoa(port)), host, port, nil
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-') {
				return false
			}
		}
	}
	return true
}

func (c Config) Worker(hostname, id string) string {
	if c.WorkerName != "" {
		return c.WorkerName
	}
	base := strings.Trim(workerInvalid.ReplaceAllString(strings.ToLower(hostname), "-"), "-_")
	if len(base) > 31 {
		base = base[:31]
	}
	if base == "" {
		base = "mining-agent"
	}
	return base + "-" + id[:16]
}

func DeviceID(dir string) (string, error) {
	path := filepath.Join(dir, ".mining-agent-id")
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(entropy[:])
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		_, err = io.WriteString(f, id+"\n")
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		return id, err
	}
	if !errors.Is(err, os.ErrExist) {
		return "", err
	}
	for range 10 {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		stored := strings.TrimSpace(string(b))
		if deviceID.MatchString(stored) {
			return stored, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return "", fmt.Errorf("invalid device ID in %s", path)
}
