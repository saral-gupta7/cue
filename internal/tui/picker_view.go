package tui

import (
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/ops"
)

func (p pickerModel) help(st styles) string {
	if p.multi {
		return st.help("space", "mark", "enter", "mark / done", "←", "up a folder", "type", "filter", "esc", "back")
	}
	return st.help("↑↓", "move", "enter", "choose", "←", "up a folder", "~", "home", "type", "filter", "esc", "back")
}

func (p *pickerModel) view(st styles, w, h int, op *ops.Op) string {
	title := "pick a file"
	if p.multi {
		title = "pick the clips to merge, in order"
	}
	head := st.Title.Render(title) + "  " + st.Faint.Render(truncate(tildify(p.dir), w-lipgloss.Width(title)-4))
	if p.filter != "" {
		head += "\n" + st.Fg.Render("filter ") + st.Accent.Render(p.filter+"▏")
	} else if p.multi {
		head += "\n" + st.Muted.Render(strconv.Itoa(len(p.marked))+" marked") + st.Faint.Render(" · need at least 2")
	}
	listW := w
	showSide := w >= 72
	if showSide {
		listW = w * 55 / 100
	}
	rows := max(3, h-4)
	vis := p.visible()
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+rows {
		p.offset = p.cursor - rows + 1
	}
	var lines []string
	if p.err != nil {
		lines = append(lines, st.Err.Render(p.err.Error()))
	} else if len(vis) == 0 {
		msg := "no media files here · ← to go up"
		if p.filter != "" {
			msg = "nothing matches · esc to clear"
		}
		lines = append(lines, st.Faint.Render(msg))
	}
	for i := p.offset; i < len(vis) && i < p.offset+rows; i++ {
		e := vis[i]
		mark := "  "
		if n := p.isMarked(filepath.Join(p.dir, e.name)); n > 0 {
			mark = st.Accent.Render(strconv.Itoa(n)) + " "
			if n > 9 {
				mark = st.Accent.Render("•") + " "
			}
		}
		name, meta := e.name, ff.HumanSize(e.size)
		if e.dir {
			name, meta = e.name+"/", ""
		}
		nameW := listW - 14
		line := padRight(truncate(name, nameW), nameW)
		if i == p.cursor {
			line = st.Accent.Render("▸") + mark + st.Bold.Render(line) + " " + st.Muted.Render(padLeft(meta, 9))
		} else if e.dir {
			line = " " + mark + st.Muted.Render(line) + " " + st.Faint.Render(padLeft(meta, 9))
		} else {
			line = " " + mark + st.Fg.Render(line) + " " + st.Faint.Render(padLeft(meta, 9))
		}
		lines = append(lines, line)
	}
	list := strings.Join(lines, "\n")
	if !showSide {
		return head + "\n\n" + list
	}
	side := p.side(st, w-listW-4)
	return head + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(listW).Render(list), "    ", side)
}

func (p *pickerModel) side(st styles, w int) string {
	e, ok := p.current()
	if !ok {
		return ""
	}
	if e.dir {
		return st.Faint.Render("folder")
	}
	pr, ok := p.probes[filepath.Join(p.dir, e.name)]
	switch {
	case !ok || (pr.info == nil && pr.err == nil):
		return st.Faint.Render("reading…")
	case pr.err != nil:
		return st.Err.Render(truncate(pr.err.Error(), w))
	}
	return renderSections(st, []ff.Section{pr.info.Brief()}, w)
}

func padLeft(s string, n int) string {
	if r := len([]rune(s)); r < n {
		return strings.Repeat(" ", n-r) + s
	}
	return s
}

func renderSections(st styles, secs []ff.Section, w int) string {
	var b strings.Builder
	for i, s := range secs {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(st.Accent.Render(s.Title) + "\n")
		for _, r := range s.Rows {
			b.WriteString(st.Faint.Render(padRight(r[0], 12)) + st.Fg.Render(truncate(r[1], max(8, w-12))) + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// Rel shortens path to be relative to the working directory when it lives
// inside it, so commands stay readable and copy-pasteable.
