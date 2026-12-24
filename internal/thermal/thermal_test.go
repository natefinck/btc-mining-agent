package thermal

import (
	"errors"
	"testing"
)

func TestAssess(t *testing.T) {
	if status, err := Assess(nil, HardLimitC); status != Unavailable || err != nil {
		t.Fatalf("missing reading: %s, %v", status, err)
	}
	for _, tt := range []struct {
		temp, limit float64
		status      Status
	}{
		{74.9, HardLimitC, Monitoring},
		{75, HardLimitC, Cutoff},
		{79, HardLimitC, Cutoff},
		{70, 70, Cutoff},
	} {
		status, err := Assess(&tt.temp, tt.limit)
		if status != tt.status || (tt.status == Cutoff && !errors.Is(err, ErrCutoff)) || (tt.status == Monitoring && err != nil) {
			t.Errorf("%v °C with limit %v: %s, %v", tt.temp, tt.limit, status, err)
		}
	}
}
