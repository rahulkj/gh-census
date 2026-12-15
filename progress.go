package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// progressBar renders a single-line progress bar to stderr on a TTY,
// or periodic milestone lines when output is redirected.
type progressBar struct {
	total int
	done  atomic.Int64
	start time.Time
	tty   bool
	mu    sync.Mutex
	last  time.Time
}

func newProgress(total int) *progressBar {
	fi, _ := os.Stderr.Stat()
	tty := fi != nil && (fi.Mode()&os.ModeCharDevice) != 0
	return &progressBar{total: total, start: time.Now(), tty: tty}
}

func barString(done, total, width int) string {
	if total <= 0 {
		return strings.Repeat("░", width)
	}
	filled := done * width / total
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func (p *progressBar) inc() {
	n := int(p.done.Add(1))
	if !p.tty {
		if n%10 == 0 || n == p.total {
			fmt.Fprintf(os.Stderr, "  fetched %d/%d repos\n", n, p.total)
		}
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if n == p.total || time.Since(p.last) >= 50*time.Millisecond {
		p.last = time.Now()
		p.renderLocked(n)
	}
}

func (p *progressBar) renderLocked(n int) {
	elapsed := time.Since(p.start).Truncate(time.Second)
	eta := time.Duration(0)
	if n > 0 && n < p.total {
		eta = time.Duration(float64(elapsed) / float64(n) * float64(p.total-n)).Truncate(time.Second)
	}
	pct := 0
	if p.total > 0 {
		pct = n * 100 / p.total
	}
	fmt.Fprintf(os.Stderr, "\rFetching repos [%s] %d/%d (%d%%) · elapsed %s · ETA %s",
		barString(n, p.total, 30), n, p.total, pct, elapsed, eta)
}

func (p *progressBar) finish() {
	if !p.tty {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.renderLocked(int(p.done.Load()))
	fmt.Fprintln(os.Stderr)
}
