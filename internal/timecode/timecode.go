// Package timecode parses and formats human-friendly durations such as
// "90", "1:30", "00:01:30.5" or "1m30s".
package timecode

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Parse turns a time string into seconds.
func Parse(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty time")
	}
	if strings.ContainsAny(s, "hms") && !strings.Contains(s, ":") {
		d, err := time.ParseDuration(s)
		if err != nil {
			return 0, fmt.Errorf("can't read time %q", s)
		}
		return d.Seconds(), nil
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("can't read time %q", s)
	}
	var total float64
	for _, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || v < 0 {
			return 0, fmt.Errorf("can't read time %q", s)
		}
		total = total*60 + v
	}
	return total, nil
}

// Format renders seconds as h:mm:ss or m:ss (with tenths when fractional).
func Format(sec float64) string {
	if sec < 0 || math.IsNaN(sec) {
		sec = 0
	}
	whole := int(sec)
	frac := sec - float64(whole)
	h, m, s := whole/3600, (whole%3600)/60, whole%60
	out := fmt.Sprintf("%d:%02d", m, s)
	if h > 0 {
		out = fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	if frac >= 0.05 {
		out += fmt.Sprintf(".%d", int(frac*10))
	}
	return out
}

// FF renders seconds in the form ffmpeg expects (seconds with millis).
func FF(sec float64) string {
	return strconv.FormatFloat(sec, 'f', 3, 64)
}
