package thermal

import (
	"errors"
	"fmt"
)

const HardLimitC = 75

type Status string

const (
	Unavailable Status = "unavailable"
	Monitoring  Status = "monitoring"
	Cutoff      Status = "cutoff"
)

var ErrCutoff = errors.New("thermal shutdown")

func Assess(celsius *float64, limit float64) (Status, error) {
	switch {
	case celsius == nil:
		return Unavailable, nil
	case *celsius >= limit:
		return Cutoff, fmt.Errorf("%w: CPU temperature %.1f °C reached the %.1f °C limit", ErrCutoff, *celsius, limit)
	default:
		return Monitoring, nil
	}
}
