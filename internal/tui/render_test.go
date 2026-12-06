package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/ops"
)

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			msg = tea.KeyPressMsg{Code: tea.KeyUp}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		default:
			msg = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		m.Update(msg)
	}
}

// TestScreens walks the main flow without a terminal and checks every screen
// renders. Set CUE_SHOTS=dir to also write each screen's ANSI to files.
func TestScreens(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	clip := "interview.mp4"
	if err := ff.Run(context.Background(), []string{"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30", "-f", "lavfi", "-i", "sine",
		"-t", "3", "-c:v", "libx264", "-c:a", "aac", "-shortest", clip}, 3, nil); err != nil {
		t.Skip("ffmpeg unavailable:", err)
	}
	out := os.Getenv("CUE_SHOTS")
	shot := func(m *Model, name string) {
		v := m.View().Content
		if v == "" {
			t.Fatalf("%s: empty view", name)
		}
		if out != "" {
			os.WriteFile(filepath.Join(out, name+".ans"), []byte(v), 0o644)
		}
	}
	m := New(context.Background(), Options{Files: []string{clip}})
	m.Update(tea.WindowSizeMsg{Width: 92, Height: 26})
	shot(m, "home")
	press(m, "down", "down")
	if m.home.cursor != 2 {
		t.Fatalf("cursor = %d", m.home.cursor)
	}
	press(m, "enter")
	if m.scr != sForm || m.op.Name != "trim" {
		t.Fatalf("expected trim form, got screen %d", m.scr)
	}
	m.form.texts["start"].SetValue("0:01")
	m.form.texts["end"].SetValue("0:02.5")
	press(m, "down", "down")
	shot(m, "form")
	plan, err := m.form.plan()
	if err != nil {
		t.Fatal(err)
	}
	m.run = runState{plan: plan, inputs: m.inputs, prog: ff.Progress{Done: 0.9, Total: 1.5, Speed: 3.2, Size: 1 << 20, Percent: 0.62}}
	m.scr = sRun
	shot(m, "run")
	m.run = newRun(context.Background(), plan, m.inputs)
	for msg := range m.run.ch {
		if f, ok := msg.(finishedMsg); ok {
			m.Update(f)
			break
		}
	}
	if m.run.err != nil {
		t.Fatal(m.run.err)
	}
	shot(m, "done")
	m.scr, m.inputs = sHome, []*ff.Info{m.inputs[0]}
	m.choose(ops.Find("info"))
	shot(m, "info")
	m.scr = sPick
	m.op = ops.Find("compress")
	m.pick = newPicker(dir)
	m.pick, _ = m.pick.Update(m.pick.load()())
	if cmd := m.pick.probeCurrent(); cmd != nil {
		m.pick, _ = m.pick.Update(cmd())
	} else if len(m.pick.entries) > 0 {
		p := filepath.Join(dir, m.pick.entries[0].name)
		info, err := ff.Probe(context.Background(), p)
		m.pick, _ = m.pick.Update(probeMsg{path: p, info: info, err: err})
	}
	shot(m, "pick")
}
