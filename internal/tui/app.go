package tui

import (
	"context"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/ops"
)

type screen int

const (
	sHome screen = iota
	sPick
	sForm
	sRun
	sDone
	sInfo
)

type Options struct {
	Files   []string
	Op      string
	Version string
}

type Model struct {
	ctx   context.Context
	opts  Options
	st    styles
	w, h  int
	ffver string
	scr   screen
	tick  int

	home   homeModel
	pick   pickerModel
	form   formModel
	op     *ops.Op
	inputs []*ff.Info

	run     runState
	info    infoModel
	toast   string
	toastID int
}

func Run(ctx context.Context, opts Options) error {
	m := New(ctx, opts)
	_, err := tea.NewProgram(m, tea.WithContext(ctx)).Run()
	m.run.stop()
	if err == tea.ErrProgramKilled && ctx.Err() != nil {
		return nil
	}
	return err
}

func New(ctx context.Context, opts Options) *Model {
	m := &Model{ctx: ctx, opts: opts, st: newStyles(dark), ffver: ff.Version()}
	m.home = newHome()
	cwd, _ := os.Getwd()
	m.pick = newPicker(cwd)
	for _, f := range opts.Files {
		if info, err := ff.Probe(ctx, f); err == nil {
			m.inputs = append(m.inputs, info)
		} else {
			m.toast = err.Error()
		}
	}
	if len(m.inputs) > 0 {
		m.pick = newPicker(filepath.Dir(absPath(m.inputs[0].Path)))
		m.pick.focusName(filepath.Base(m.inputs[0].Path))
	}
	if op := ops.Find(opts.Op); op != nil {
		m.home.selectOp(op.Name)
		if len(m.inputs) == 0 { // `cue trim` with no file: go straight to the picker
			m.op = op
			m.pick.multi = op.MinInputs > 1
			m.scr = sPick
		}
	}
	return m
}

type tickMsg struct{}
type clearToastMsg struct{ id int }

func tickCmd() tea.Cmd {
	return tea.Tick(110*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *Model) flash(s string) tea.Cmd {
	m.toast = s
	m.toastID++
	id := m.toastID
	return tea.Tick(3500*time.Millisecond, func(time.Time) tea.Msg { return clearToastMsg{id} })
}

func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor, tickCmd(), m.pick.load()}
	if m.toast != "" {
		cmds = append(cmds, m.flash(m.toast))
	}
	if op := ops.Find(m.opts.Op); op != nil && len(m.inputs) >= max(1, op.MinInputs) {
		cmds = append(cmds, m.choose(op))
	}
	return tea.Batch(cmds...)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case tea.BackgroundColorMsg:
		if msg.IsDark() {
			m.st = newStyles(dark)
		} else {
			m.st = newStyles(light)
		}
		m.form.restyle(m.st)
		return m, nil
	case tickMsg:
		m.tick++
		return m, tickCmd()
	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil
	case dirMsg, probeMsg:
		var cmd tea.Cmd
		m.pick, cmd = m.pick.Update(msg)
		return m, cmd
	case progressMsg:
		m.run.prog = msg.p
		return m, m.run.wait()
	case finishedMsg:
		m.run.finish(msg.err)
		m.scr = sDone
		return m, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			if m.scr == sRun {
				m.run.stop()
			}
			return m, tea.Quit
		}
		return m.key(msg)
	case tea.PasteMsg:
		if m.scr == sForm {
			return m, m.form.update(msg)
		}
	}
	return m, nil
}

func (m *Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch m.scr {
	case sHome:
		if (k == "q" && m.home.filter == "") || (k == "esc" && m.home.filter == "") {
			return m, tea.Quit
		}
		if op, ok := m.home.key(msg); ok {
			if len(m.inputs) >= max(1, op.MinInputs) {
				return m, m.choose(op)
			}
			m.op = op
			m.pick.multi = op.MinInputs > 1
			m.pick.marked = nil
			m.scr = sPick
			return m, m.pick.load()
		}
	case sPick:
		if k == "esc" && m.pick.filter == "" {
			m.scr = sHome
			return m, nil
		}
		if k == "q" && m.pick.filter == "" {
			return m, tea.Quit
		}
		files, cmd := m.pick.key(msg)
		if files == nil {
			return m, cmd
		}
		m.inputs = nil
		for _, f := range files {
			info, err := ff.Probe(m.ctx, f)
			if err != nil {
				return m, m.flash(err.Error())
			}
			m.inputs = append(m.inputs, info)
		}
		return m, m.choose(m.op)
	case sForm:
		switch k {
		case "esc":
			m.scr = sPick
			return m, m.pick.load()
		}
		run, cmd := m.form.key(msg)
		if run {
			return m, m.start()
		}
		return m, cmd
	case sRun:
		if k == "esc" || k == "q" {
			m.run.stop()
		}
	case sDone:
		switch k {
		case "q", "esc":
			return m, tea.Quit
		case "o":
			if m.run.err == nil {
				openPath(m.run.plan.Output)
				return m, m.flash("opened " + filepath.Base(m.run.plan.Output))
			}
		case "f":
			if m.run.err == nil {
				reveal(m.run.plan.Output)
			}
		case "c":
			return m, m.copy(ff.Command(m.run.plan.Args))
		case "r", "enter":
			if m.run.err != nil {
				m.scr = sForm
				return m, nil
			}
			m.scr = sHome
			m.inputs = nil
			return m, nil
		case "n":
			if m.run.err == nil && !m.run.plan.MkDir {
				if info, err := ff.Probe(m.ctx, m.run.plan.Output); err == nil {
					m.inputs = []*ff.Info{info}
					m.scr = sHome
					return m, m.flash("next op will use " + filepath.Base(info.Path))
				}
			}
		}
	case sInfo:
		switch k {
		case "q":
			return m, tea.Quit
		case "esc", "enter":
			m.scr = sHome
			return m, nil
		default:
			m.info.key(k)
		}
	}
	return m, nil
}

func (m *Model) choose(op *ops.Op) tea.Cmd {
	m.op = op
	if op.Inspect {
		m.info = infoModel{info: m.inputs[0]}
		m.scr = sInfo
		return nil
	}
	m.form = newForm(op, m.inputs, m.st)
	m.scr = sForm
	return m.form.focus()
}

func (m *Model) start() tea.Cmd {
	plan, err := m.form.plan()
	if err != nil {
		return m.flash(err.Error())
	}
	m.run = newRun(m.ctx, plan, m.inputs)
	m.scr = sRun
	return m.run.begin()
}

func (m *Model) copy(s string) tea.Cmd {
	if err := clipboard.WriteAll(s); err != nil {
		return tea.Batch(tea.SetClipboard(s), m.flash("copied (via terminal)"))
	}
	return m.flash("copied the ffmpeg command")
}
