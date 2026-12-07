package tui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/cue/internal/ff"
)

type entry struct {
	name  string
	dir   bool
	size  int64
	mtime time.Time
}

type dirMsg struct {
	dir     string
	entries []entry
	err     error
}

type probeMsg struct {
	path string
	info *ff.Info
	err  error
}

type pickerModel struct {
	dir     string
	entries []entry
	err     error
	cursor  int
	offset  int
	filter  string
	hidden  bool
	multi   bool
	marked  []string
	want    string
	probes  map[string]probeMsg
}

func newPicker(dir string) pickerModel {
	return pickerModel{dir: dir, probes: map[string]probeMsg{}}
}

func (p *pickerModel) focusName(name string) { p.want = name }

func (p pickerModel) load() tea.Cmd {
	dir, hidden := p.dir, p.hidden
	return func() tea.Msg {
		des, err := os.ReadDir(dir)
		if err != nil {
			return dirMsg{dir: dir, err: err}
		}
		var out []entry
		for _, d := range des {
			n := d.Name()
			if !hidden && strings.HasPrefix(n, ".") {
				continue
			}
			isDir := d.IsDir()
			if d.Type()&os.ModeSymlink != 0 {
				if st, err := os.Stat(filepath.Join(dir, n)); err == nil {
					isDir = st.IsDir()
				}
			}
			if !isDir && !IsMedia(n) {
				continue
			}
			e := entry{name: n, dir: isDir}
			if info, err := d.Info(); err == nil {
				e.size, e.mtime = info.Size(), info.ModTime()
			}
			out = append(out, e)
		}
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].dir != out[j].dir {
				return !out[i].dir
			}
			if !out[i].dir {
				return out[i].mtime.After(out[j].mtime)
			}
			return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
		})
		return dirMsg{dir: dir, entries: out}
	}
}

func (p pickerModel) visible() []entry {
	if p.filter == "" {
		return p.entries
	}
	f := strings.ToLower(p.filter)
	var out []entry
	for _, e := range p.entries {
		if strings.Contains(strings.ToLower(e.name), f) {
			out = append(out, e)
		}
	}
	return out
}

func (p pickerModel) current() (entry, bool) {
	v := p.visible()
	if p.cursor < len(v) {
		return v[p.cursor], true
	}
	return entry{}, false
}

func (p *pickerModel) probeCurrent() tea.Cmd {
	e, ok := p.current()
	if !ok || e.dir {
		return nil
	}
	path := filepath.Join(p.dir, e.name)
	if _, done := p.probes[path]; done {
		return nil
	}
	p.probes[path] = probeMsg{path: path} // in flight
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		info, err := ff.Probe(ctx, path)
		return probeMsg{path: path, info: info, err: err}
	}
}

func (p pickerModel) Update(msg tea.Msg) (pickerModel, tea.Cmd) {
	switch msg := msg.(type) {
	case dirMsg:
		if msg.dir != p.dir {
			return p, nil
		}
		p.entries, p.err, p.cursor, p.offset = msg.entries, msg.err, 0, 0
		if p.want != "" {
			for i, e := range p.visible() {
				if e.name == p.want {
					p.cursor = i
				}
			}
			p.want = ""
		}
		return p, p.probeCurrent()
	case probeMsg:
		p.probes[msg.path] = msg
	}
	return p, nil
}

func (p *pickerModel) isMarked(path string) int {
	for i, m := range p.marked {
		if m == path {
			return i + 1
		}
	}
	return 0
}

func (p *pickerModel) toggle(path string) {
	if i := p.isMarked(path); i > 0 {
		p.marked = append(p.marked[:i-1], p.marked[i:]...)
		return
	}
	p.marked = append(p.marked, path)
}

func (p *pickerModel) key(msg tea.KeyPressMsg) ([]string, tea.Cmd) {
	vis := p.visible()
	n := len(vis)
	switch msg.String() {
	case "up", "ctrl+p":
		if n > 0 {
			p.cursor = (p.cursor - 1 + n) % n
		}
	case "down", "ctrl+n", "tab":
		if n > 0 {
			p.cursor = (p.cursor + 1) % n
		}
	case "pgup":
		p.cursor = max(0, p.cursor-10)
	case "pgdown":
		p.cursor = min(max(0, n-1), p.cursor+10)
	case "left":
		return nil, p.up()
	case "backspace":
		if p.filter != "" {
			p.filter = p.filter[:len(p.filter)-1]
			p.cursor = 0
			break
		}
		return nil, p.up()
	case "esc":
		p.filter, p.cursor = "", 0
	case "ctrl+h", "ctrl+.":
		p.hidden = !p.hidden
		return nil, p.load()
	case "space":
		if e, ok := p.current(); ok && !e.dir && p.multi {
			p.toggle(filepath.Join(p.dir, e.name))
		}
	case "enter", "right":
		e, ok := p.current()
		if !ok {
			if p.multi && len(p.marked) >= 2 {
				return relAll(p.marked), nil
			}
			break
		}
		if e.dir {
			p.dir = filepath.Join(p.dir, e.name)
			p.filter = ""
			return nil, p.load()
		}
		if msg.String() == "right" {
			break
		}
		path := filepath.Join(p.dir, e.name)
		if !p.multi {
			return []string{Rel(path)}, nil
		}
		if len(p.marked) >= 2 && p.isMarked(path) > 0 {
			return relAll(p.marked), nil
		}
		p.toggle(path)
		if len(p.marked) >= 2 && p.isMarked(path) > 0 && p.cursor < n-1 {
			p.cursor++
		}
	default:
		t := msg.Key().Text
		if t == "" || t == " " {
			break
		}
		if p.filter == "" && (t == "j" || t == "k") && n > 0 {
			if t == "j" {
				p.cursor = (p.cursor + 1) % n
			} else {
				p.cursor = (p.cursor - 1 + n) % n
			}
			break
		}
		if t == "~" && p.filter == "" {
			if home, err := os.UserHomeDir(); err == nil {
				p.dir = home
				return nil, p.load()
			}
		}
		p.filter += t
		p.cursor = 0
	}
	return nil, p.probeCurrent()
}

func (p *pickerModel) up() tea.Cmd {
	parent := filepath.Dir(p.dir)
	if parent == p.dir {
		return nil
	}
	p.want = filepath.Base(p.dir)
	p.dir = parent
	p.filter = ""
	return p.load()
}
