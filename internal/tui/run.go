package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/ops"
	"github.com/saral-gupta7/cue/internal/timecode"
)

type progressMsg struct{ p ff.Progress }
type finishedMsg struct{ err error }

type runState struct {
	plan     *ops.Plan
	inputs   []*ff.Info
	prog     ff.Progress
	ch       chan tea.Msg
	cancel   context.CancelFunc
	started  time.Time
	elapsed  time.Duration
	err      error
	inSize   int64
	outSize  int64
	canceled bool
	result   *ff.Info
}

func newRun(parent context.Context, plan *ops.Plan, inputs []*ff.Info) runState {
	ctx, cancel := context.WithCancel(parent)
	r := runState{plan: plan, inputs: inputs, cancel: cancel, ch: make(chan tea.Msg, 16),
		started: time.Now(), prog: ff.Progress{Total: plan.Total, Percent: -1}}
	for _, i := range inputs {
		r.inSize += i.Size
	}
	go func() {
		var err error
		if plan.MkDir {
			err = os.MkdirAll(plan.Output, 0o755)
		}
		if err == nil {
			err = ff.Run(ctx, plan.Args, plan.Total, func(p ff.Progress) {
				select {
				case r.ch <- progressMsg{p}:
				default: // UI is behind; drop this update
				}
			})
		}
		r.ch <- finishedMsg{err}
	}()
	return r
}

func (r *runState) begin() tea.Cmd { return r.wait() }

func (r *runState) wait() tea.Cmd {
	ch := r.ch
	return func() tea.Msg { return <-ch }
}

func (r *runState) stop() {
	if r.cancel != nil {
		r.canceled = true
		r.cancel()
	}
}

func (r *runState) finish(err error) {
	r.elapsed = time.Since(r.started)
	r.err = err
	if r.canceled && err != nil {
		r.err = errors.New("canceled")
	}
	if err == nil {
		r.outSize = sizeOf(r.plan.Output)
		if !r.plan.MkDir {
			r.result, _ = ff.Probe(context.Background(), r.plan.Output)
		}
	} else if !r.plan.MkDir {
		os.Remove(r.plan.Output) // don't leave half-written files behind
	}
}

func sizeOf(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if !st.IsDir() {
		return st.Size()
	}
	var n int64
	filepath.WalkDir(p, func(_ string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

var verbs = map[string]string{
	"convert": "converting", "compress": "compressing", "trim": "trimming", "audio": "processing audio of",
	"gif": "making a gif from", "resize": "resizing", "speed": "retiming", "rotate": "rotating",
	"merge": "merging", "frames": "grabbing frames from", "subtitles": "adding subtitles to",
}

func (r *runState) view(st styles, w, tick int) string {
	var b strings.Builder
	name := strings.Join(names(r.inputs), " + ")
	b.WriteString(st.Title.Render(truncate(name, w)) + "\n")
	b.WriteString(st.Faint.Render("→ "+filepath.Base(r.plan.Output)) + "\n\n")
	p := r.prog
	barW := min(w, 64)
	if p.Percent >= 0 {
		b.WriteString(st.bar(barW, p.Percent) + "  " + st.Bold.Render(fmt.Sprintf("%3.0f%%", p.Percent*100)))
	} else {
		// indeterminate: a short amber segment sweeping across
		pos := tick % (barW * 2)
		if pos >= barW {
			pos = barW*2 - pos - 1
		}
		seg := 8
		line := st.Faint.Render(strings.Repeat("━", max(0, pos-seg/2))) +
			st.Accent.Render(strings.Repeat("━", min(seg, barW))) +
			st.Faint.Render(strings.Repeat("━", max(0, barW-max(0, pos-seg/2)-seg)))
		b.WriteString(line)
	}
	b.WriteString("\n\n")
	var stats []string
	if p.Total > 0 {
		stats = append(stats, st.Fg.Render(timecode.Format(p.Done))+st.Faint.Render(" / "+timecode.Format(p.Total)))
	} else if p.Done > 0 {
		stats = append(stats, st.Fg.Render(timecode.Format(p.Done)))
	}
	if p.Speed > 0 {
		stats = append(stats, st.Fg.Render(fmt.Sprintf("%.1f×", p.Speed))+st.Faint.Render(" speed"))
	}
	if p.Speed > 0 && p.Total > 0 && p.Done < p.Total {
		eta := (p.Total - p.Done) / p.Speed
		stats = append(stats, st.Faint.Render("eta ")+st.Fg.Render(timecode.Format(eta)))
	}
	if p.Size > 0 {
		stats = append(stats, st.Fg.Render(ff.HumanSize(p.Size))+st.Faint.Render(" written"))
	}
	if !r.started.IsZero() {
		stats = append(stats, st.Faint.Render(time.Since(r.started).Truncate(time.Second).String()))
	}
	b.WriteString(strings.Join(stats, st.Faint.Render("   ·   ")))
	return b.String()
}

func (r *runState) doneView(st styles, w int) string {
	var b strings.Builder
	if r.err != nil {
		if r.canceled {
			b.WriteString(st.Muted.Render("✕ canceled") + st.Faint.Render(" · nothing was saved") + "\n\n")
		} else {
			b.WriteString(st.Err.Render("✕ ffmpeg stopped with an error") + "\n\n")
			b.WriteString(st.Cmd.Width(w).BorderForeground(st.p.Err).Render(st.Fg.Render(r.err.Error())) + "\n\n")
		}
		b.WriteString(st.Cmd.Width(w).Render(commandView(st, r.plan.Args, w-4)))
		return b.String()
	}
	b.WriteString(st.OK.Render("✓ done") + st.Faint.Render(" in "+human(r.elapsed)) + "\n\n")
	out := r.plan.Output
	if r.plan.MkDir {
		out += string(os.PathSeparator)
	}
	b.WriteString(st.Faint.Render("saved   ") + st.Bold.Render(tildify(absPath(out))) + "\n")
	if r.outSize > 0 {
		line := st.Faint.Render("size    ") + st.Fg.Render(ff.HumanSize(r.inSize)) + st.Faint.Render(" → ") + st.Bold.Render(ff.HumanSize(r.outSize))
		if r.inSize > 0 {
			d := (float64(r.outSize)/float64(r.inSize) - 1) * 100
			pct := fmt.Sprintf("  %+.0f%%", d)
			if d <= 0 {
				line += st.OK.Render(pct)
			} else {
				line += st.Muted.Render(pct)
			}
		}
		b.WriteString(line + "\n")
	}
	if r.result != nil {
		b.WriteString(st.Faint.Render("result  ") + st.Fg.Render(r.result.Summary()) + "\n")
	}
	b.WriteString("\n" + st.Cmd.Width(w).Render(commandView(st, r.plan.Args, w-4)))
	return b.String()
}

// ---- info -------------------------------------------------------------------------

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
	// two columns when there is room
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

func human(d time.Duration) string {
	if d < time.Second {
		return d.Round(10*time.Millisecond).String()
	}
	return d.Round(100 * time.Millisecond).String()
}
