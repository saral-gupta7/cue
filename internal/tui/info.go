package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/cue/internal/ff"
)

type infoModel struct {
	info   *ff.Info
	offset int
}

func (m *infoModel) key(k string) {
	switch k {
	case "up", "k":
		m.offset = max(0, m.offset-1)
	case "down", "j":
		m.offset++
	}
}

func (m *infoModel) view(st styles, w, h int) string {
	secs := m.info.Describe()
	var cols []string
	if w >= 80 && len(secs) > 1 {
		left := renderSections(st, secs[:1], w/2-4)
		right := renderSections(st, secs[1:], w/2-4)
		cols = strings.Split(joinCols(left, right, w/2), "\n")
	} else {
		cols = strings.Split(renderSections(st, secs, w), "\n")
	}
	if m.offset > max(0, len(cols)-h) {
		m.offset = max(0, len(cols)-h)
	}
	end := min(len(cols), m.offset+max(1, h))
	return strings.Join(cols[m.offset:end], "\n")
}

func joinCols(a, b string, w int) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	n := max(len(al), len(bl))
	var out []string
	for i := 0; i < n; i++ {
		var l, r string
		if i < len(al) {
			l = al[i]
		}
		if i < len(bl) {
			r = bl[i]
		}
		out = append(out, padANSI(l, w)+r)
	}
	return strings.Join(out, "\n")
}

func padANSI(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}
