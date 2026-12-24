package thermal

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Shutdown struct {
	At          time.Time
	Temperature float64
	Limit       float64
}

func latchPath(dir string) string {
	return filepath.Join(dir, ".mining-agent-thermal")
}

func (s Shutdown) Error() string {
	return fmt.Sprintf("thermal shutdown locked at %.1f °C (limit %.1f °C) on %s. After cooling, run ./mine reset-thermal before starting again",
		s.Temperature, s.Limit, s.At.Local().Format(time.RFC3339))
}

func Latched(dir string) error {
	data, err := os.ReadFile(latchPath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read thermal latch: %w", err)
	}
	var s Shutdown
	if json.Unmarshal(data, &s) != nil || s.At.IsZero() || s.Limit < 20 || s.Limit > HardLimitC || s.Temperature < s.Limit {
		return errors.New("invalid thermal latch, check .mining-agent-thermal before restarting")
	}
	return s
}

// Record is called while the agent owns the installation lock. A partial file
// also blocks startup if a write fails or the process dies during shutdown.
func Record(dir string, temperature, limit float64) error {
	file, err := os.OpenFile(latchPath(dir), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create thermal latch: %w", err)
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(Shutdown{time.Now(), temperature, limit}); err != nil {
		return fmt.Errorf("write thermal latch: %w", err)
	}
	return file.Sync()
}

func Reset(dir string, temperature *float64, limit float64) error {
	err := Latched(dir)
	if err == nil {
		return errors.New("no thermal shutdown to reset")
	}
	var s Shutdown
	if !errors.As(err, &s) {
		return err
	}
	if temperature == nil {
		return errors.New("a fresh CPU temperature reading is required to reset the shutdown")
	}
	if _, err := Assess(temperature, min(s.Limit, limit)); err != nil {
		return fmt.Errorf("CPU still too hot to reset: %w", err)
	}
	return os.Remove(latchPath(dir))
}
