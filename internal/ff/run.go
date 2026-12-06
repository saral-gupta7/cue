package ff

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Progress is one update from a running ffmpeg.
type Progress struct {
	Done    float64 // seconds of output written
	Total   float64 // expected output length in seconds (0 = unknown)
	Speed   float64 // e.g. 3.2 for 3.2×
	Size    int64   // bytes written so far
	Percent float64 // 0..1, or -1 when unknown
}

// BaseArgs are prepended to every ffmpeg call cue makes.
var BaseArgs = []string{"-hide_banner", "-nostdin", "-y", "-loglevel", "error", "-progress", "pipe:1", "-nostats"}

// Command renders args as a copy-pasteable shell command (without cue's
// progress plumbing).
func Command(args []string) string {
	var b strings.Builder
	b.WriteString("ffmpeg")
	for _, a := range args {
		b.WriteByte(' ')
		b.WriteString(Quote(a))
	}
	return b.String()
}

var safeArg = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// Quote shell-quotes s when needed.
func Quote(s string) string {
	if s != "" && safeArg.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Run executes ffmpeg with args, reporting progress on fn (which may be nil).
// total is the expected output duration used for the percentage.
func Run(ctx context.Context, args []string, total float64, fn func(Progress)) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", append(append([]string{}, BaseArgs...), args...)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr tail
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("ffmpeg not found on PATH")
		}
		return err
	}
	sc := bufio.NewScanner(stdout)
	p := Progress{Total: total, Percent: -1}
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch k {
		case "out_time_us", "out_time_ms": // both are microseconds
			if us, err := strconv.ParseFloat(v, 64); err == nil && us >= 0 {
				p.Done = us / 1e6
			}
		case "total_size":
			p.Size, _ = strconv.ParseInt(v, 10, 64)
		case "speed":
			p.Speed, _ = strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "x"), 64)
		case "progress":
			if total > 0 {
				p.Percent = min(1, p.Done/total)
			}
			if v == "end" {
				p.Percent = 1
			}
			if fn != nil {
				fn(p)
			}
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return context.Canceled
	}
	if err != nil {
		if msg := stderr.last(); msg != "" {
			return errors.New(msg)
		}
		return fmt.Errorf("ffmpeg failed: %w", err)
	}
	return nil
}

// tail keeps the last few lines ffmpeg wrote to stderr.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > 8192 {
		t.buf = t.buf[len(t.buf)-8192:]
	}
	return len(p), nil
}

func (t *tail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	var keep []string
	for i := len(lines) - 1; i >= 0 && len(keep) < 3; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "Conversion failed") {
			keep = append([]string{l}, keep...)
		}
	}
	return strings.Join(keep, "\n")
}

// Version returns the ffmpeg version string ("7.1"), or "" if missing.
func Version() string {
	out, err := exec.Command("ffmpeg", "-hide_banner", "-version").Output()
	if err != nil {
		return ""
	}
	f := strings.Fields(string(out))
	if len(f) >= 3 && f[0] == "ffmpeg" && f[1] == "version" {
		v := f[2]
		if i := strings.IndexAny(v, "-~"); i > 0 && v[0] >= '0' && v[0] <= '9' {
			v = v[:i]
		}
		return v
	}
	return "?"
}

var (
	capsOnce sync.Once
	filters  string
	encoders string
)

func loadCaps() {
	capsOnce.Do(func() {
		if out, err := exec.Command("ffmpeg", "-hide_banner", "-filters").Output(); err == nil {
			filters = string(out)
		}
		if out, err := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output(); err == nil {
			encoders = string(out)
		}
	})
}

// HasFilter reports whether this ffmpeg build has the named filter.
func HasFilter(name string) bool {
	loadCaps()
	return strings.Contains(filters, " "+name+" ")
}

// HasEncoder reports whether this ffmpeg build has the named encoder.
func HasEncoder(name string) bool {
	loadCaps()
	return strings.Contains(encoders, " "+name+" ")
}
