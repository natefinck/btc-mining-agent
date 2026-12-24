package mininglog

import (
	"bufio"
	"math"
	"os"
	"testing"
	"time"
)

func TestGH(t *testing.T) {
	for _, tt := range []struct {
		rate float64
		unit string
		want float64
	}{
		{1e9, "H/s", 1}, {4000000, "kH/s", 4}, {25, "Mh/s", 0.025}, {2.5, "GH/s", 2.5}, {1.2, "TH/s", 1200}, {1, "PH/s", 1e6},
	} {
		got, ok := GH(tt.rate, tt.unit)
		if !ok || math.Abs(got-tt.want) > 1e-10 {
			t.Errorf("GH(%g, %q) = %g, %t; want %g", tt.rate, tt.unit, got, ok, tt.want)
		}
	}
	if _, ok := GH(5, "RPM"); ok {
		t.Error("recognized invalid unit")
	}
}

func TestCPUMinerFixture(t *testing.T) {
	file, err := os.Open("testdata/cpuminer-opt.log")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	p := New(2)
	now := time.Unix(12345, 0)
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		p.Line(lines.Text(), now)
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	s := p.Snapshot(now)
	if s.Hashrate == nil || math.Abs(*s.Hashrate-0.018) > 1e-10 || s.Average == nil || math.Abs(*s.Average-0.018) > 1e-10 {
		t.Fatalf("incorrect aggregate rate: %+v", s)
	}
	if s.Pool != Connected || s.Accepted != 1 || s.Rejected != 2 || s.Best == nil || *s.Best != 1234.5 {
		t.Fatalf("incorrect work statistics: %+v", s)
	}
	p.Line("Hash rate          3.00Mh/s    3.00Mh/s    (20.0Mh/s)", now.Add(time.Second))
	if s = p.Snapshot(now.Add(SampleTTL + time.Second)); s.Hashrate != nil || s.Average != nil {
		t.Fatalf("stale rate or share-based session estimate exposed: %+v", s)
	}
	p.Line("\x1b[31mStratum connection reset\x1b[0m", now)
	if s = p.Snapshot(now); s.Pool != Connecting || s.Hashrate != nil || s.Accepted != 1 {
		t.Fatalf("incorrect reconnect state: %+v", s)
	}
}

func TestRateRequiresAllThreadsAndPool(t *testing.T) {
	p := New(2)
	now := time.Unix(1, 0)
	p.Line("Thread 0, CPU 0: 10 Mh/s", now)
	if s := p.Snapshot(now); s.Hashrate != nil {
		t.Fatal("reported a partial rate")
	}
	p.Line("Stratum connection established", now)
	p.Line("Thread 1, CPU 2: 20 Mh/s", now)
	p.Line("Thread 1, CPU 2: 30 Mh/s", now.Add(time.Second))
	s := p.Snapshot(now.Add(time.Second))
	if s.Hashrate == nil || s.Average == nil || math.Abs(*s.Hashrate-.04) > 1e-10 || math.Abs(*s.Average-.035) > 1e-10 {
		t.Fatalf("wrong current or average rate: %+v", s)
	}
}
