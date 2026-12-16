package reporting

import (
	"context"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type capacity struct {
	Used  uint64 `json:"used_bytes"`
	Total uint64 `json:"total_bytes"`
}

type check struct {
	OK           bool  `json:"ok"`
	Milliseconds int64 `json:"ms"`
}

type metrics struct {
	CPU      *float64  `json:"cpu_percent,omitempty"`
	Memory   *capacity `json:"memory,omitempty"`
	Disk     *capacity `json:"disk,omitempty"`
	Postgres check     `json:"postgres"`
	Ready    check     `json:"ready"`
}

type counters struct{ busy, total uint64 }

func cpuCounters(raw string) counters {
	line, _, _ := strings.Cut(raw, "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return counters{}
	}
	var c counters
	for i, v := range f[1:min(len(f), 9)] {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return counters{}
		}
		c.total += n
		if i != 3 && i != 4 {
			c.busy += n
		}
	}
	return c
}

func (c counters) percent(old counters) *float64 {
	if old.total == 0 || c.total <= old.total || c.busy < old.busy || c.busy-old.busy > c.total-old.total {
		return nil
	}
	value := float64(c.busy-old.busy) * 100 / float64(c.total-old.total)
	return &value
}

func memory(raw string) *capacity {
	var total, free uint64
	var found bool
	for line := range strings.SplitSeq(raw, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[2] != "kB" || (f[0] != "MemAvailable:" && f[0] != "MemTotal:") {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 54)
		if err != nil {
			return nil
		}
		if f[0] == "MemTotal:" {
			total = n * 1024
		} else {
			free = n * 1024
			found = true
		}
	}
	if !found || total == 0 || free > total {
		return nil
	}
	return &capacity{Used: total - free, Total: total}
}

var diskUsage = func() *capacity { return nil }

func readCPU() counters {
	b, _ := os.ReadFile("/proc/stat")
	return cpuCounters(string(b))
}

func timed(ctx context.Context, test func(context.Context) bool) check {
	start := time.Now()
	ok := test(ctx)
	return check{OK: ok, Milliseconds: time.Since(start).Milliseconds()}
}

type Ping func(context.Context) error

func (r *Reporter) StartService(ctx context.Context, addr net.Addr, ping Ping, versions func() map[string]string) func() {
	if r == nil {
		return func() {}
	}
	host, port, _ := net.SplitHostPort(addr.String())
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		if ip.To4() == nil {
			host = "::1"
		} else {
			host = "127.0.0.1"
		}
	}
	endpoint := "http://" + net.JoinHostPort(host, port) + "/readyz"
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var previous counters
	return r.start(ctx, func(ctx context.Context) (map[string]string, bool, *metrics) {
		current := readCPU()
		info, _ := os.ReadFile("/proc/meminfo")
		m := metrics{CPU: current.percent(previous), Memory: memory(string(info)), Disk: diskUsage()}
		previous = current
		done := make(chan check, 1)
		go func() { done <- timed(ctx, func(c context.Context) bool { return ping(c) == nil }) }()
		m.Ready = timed(ctx, func(c context.Context) bool {
			req, err := http.NewRequestWithContext(c, "GET", endpoint, nil)
			if err != nil {
				return false
			}
			res, err := client.Do(req)
			if err != nil {
				return false
			}
			defer res.Body.Close()
			return res.StatusCode == 204 && res.Header.Get("X-Waypay-Instance") == r.instance
		})
		m.Postgres = <-done
		return versions(), m.Ready.OK && m.Postgres.OK, &m
	})
}
