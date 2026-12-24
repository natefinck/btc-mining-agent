package mininglog

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const SampleTTL = 45 * time.Second

type PoolState string

const (
	Disconnected PoolState = "disconnected"
	Connecting   PoolState = "connecting"
	Connected    PoolState = "connected"
)

type Stats struct {
	Pool     PoolState
	Hashrate *float64
	Average  *float64
	Accepted uint64
	Rejected uint64
	Best     *float64
}

type sample struct {
	value float64
	at    time.Time
}

type Parser struct {
	pool                      PoolState
	threads                   []sample
	totals                    [60]sample
	latest                    sample
	accepted, rejected, stale uint64
	best                      float64
	hasBest                   bool
}

func New(threads int) *Parser {
	return &Parser{pool: Connecting, threads: make([]sample, threads)}
}

const number = `([0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?)`
const rate = number + `\s*([kKmMgGtTpP]?[hH]/[sS])`

var (
	units      = map[string]float64{"h/s": 1e-9, "kh/s": 1e-6, "mh/s": 1e-3, "gh/s": 1, "th/s": 1e3, "ph/s": 1e6}
	ansi       = regexp.MustCompile("\\x1b\\[[0-?]*[ -/]*[@-~]")
	threadRate = regexp.MustCompile(`(?i)\bThread (\d+), CPU \d+:\s*` + rate)
	totalRate  = regexp.MustCompile(`(?i)\bTotal:\s*` + rate)
	stamp      = regexp.MustCompile(`^\[[^\]]+\]\s*`)
	accepted   = regexp.MustCompile(`\b(?:Accepted\s+|A)(\d+)\b`)
	rejected   = regexp.MustCompile(`\b(?:Rejected\s+|R)(\d+)\b`)
	stale      = regexp.MustCompile(`\b(?:Stale\s+|S)(\d+)\b`)
	best       = regexp.MustCompile(`(?i)\bHi/Lo Share Diff\s+` + number)
)

// GH converts a miner's decimal rate to the unit used in AxeOS.
func GH(value float64, unit string) (float64, bool) {
	scale, ok := units[strings.ToLower(unit)]
	result := value * scale
	return result, ok && value >= 0 && !math.IsNaN(result) && !math.IsInf(result, 0)
}

func (p *Parser) Line(raw string, now time.Time) {
	line := strings.TrimSpace(stamp.ReplaceAllString(ansi.ReplaceAllString(raw, ""), ""))
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "stratum connection established"):
		p.pool = Connected
	case strings.Contains(lower, "stratum connection reset"),
		strings.Contains(lower, "stratum connection timeout"),
		strings.Contains(lower, "stratum connection interrupted"),
		strings.Contains(lower, "stratum connect failed"),
		strings.Contains(lower, "stratum authentication failed"),
		strings.Contains(lower, "retry after"):
		p.pool = Connecting
		clear(p.threads)
		clear(p.totals[:])
		p.latest = sample{}
	}

	if m := threadRate.FindStringSubmatch(line); m != nil {
		index, err := strconv.Atoi(m[1])
		if err == nil && index < len(p.threads) {
			if value, ok := parseRate(m[2], m[3]); ok {
				p.threads[index] = sample{value, now}
				var total float64
				for _, s := range p.threads {
					if s.at.IsZero() || now.Sub(s.at) > SampleTTL {
						return
					}
					total += s.value
				}
				p.record(total, now)
			}
		}
		return
	}
	if m := totalRate.FindStringSubmatch(line); m != nil {
		if value, ok := parseRate(m[1], m[2]); ok {
			p.record(value, now)
		}
		return
	}

	// Per-share lines carry cumulative counters. Reports can arrive out of order.
	if strings.Contains(line, " sec (") {
		p.accepted = max(p.accepted, lastCount(accepted, line))
		p.rejected = max(p.rejected, lastCount(rejected, line))
		p.stale = max(p.stale, lastCount(stale, line))
	}
	fields := strings.Fields(line)
	if len(fields) >= 3 {
		n, err := strconv.ParseUint(fields[2], 10, 64)
		if err == nil {
			switch fields[0] {
			case "Accepted":
				p.accepted = max(p.accepted, n)
			case "Rejected":
				p.rejected = max(p.rejected, n)
			case "Stale":
				p.stale = max(p.stale, n)
			}
		}
	}
	if m := best.FindStringSubmatch(line); m != nil {
		n, err := strconv.ParseFloat(m[1], 64)
		if err == nil && n > 0 && n < math.Ldexp(1, 64) {
			p.best, p.hasBest = max(p.best, n), true
		}
	}
}

func parseRate(value, unit string) (float64, bool) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, false
	}
	return GH(n, unit)
}

func lastCount(pattern *regexp.Regexp, line string) uint64 {
	m := pattern.FindStringSubmatch(line)
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseUint(m[1], 10, 64)
	return n
}

func (p *Parser) record(rate float64, now time.Time) {
	if p.pool != Connected || math.IsInf(rate, 0) {
		return
	}
	p.latest = sample{rate, now}
	p.totals[uint64(now.Unix())%uint64(len(p.totals))] = p.latest
}

func (p *Parser) Snapshot(now time.Time) Stats {
	s := Stats{Pool: p.pool, Accepted: p.accepted, Rejected: p.rejected + p.stale}
	if p.hasBest {
		best := p.best
		s.Best = &best
	}
	if p.latest.at.IsZero() || now.Sub(p.latest.at) > SampleTTL {
		return s
	}
	rate := p.latest.value
	s.Hashrate = &rate
	var total float64
	var count int
	for _, entry := range p.totals {
		if !entry.at.IsZero() && now.Sub(entry.at) < time.Minute {
			total += entry.value
			count++
		}
	}
	if count > 0 {
		avg := total / float64(count)
		s.Average = &avg
	}
	return s
}
