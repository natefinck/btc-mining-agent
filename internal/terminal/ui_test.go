package terminal

import "testing"

func TestRateUnits(t *testing.T) {
	for value, want := range map[float64]string{0.015: "15.000 MH/s", 1: "1.000 GH/s", 1000: "1.000 TH/s"} {
		if got := rate(&value); got != want {
			t.Errorf("rate(%v) = %s, want %s", value, got, want)
		}
	}
}
