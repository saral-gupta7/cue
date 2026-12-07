package tui

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

func openPath(p string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", p)
	case "windows":
		c = exec.Command("cmd", "/c", "start", "", p)
	default:
		c = exec.Command("xdg-open", p)
	}
	_ = c.Start()
}

func reveal(p string) {
	if runtime.GOOS == "darwin" {
		_ = exec.Command("open", "-R", p).Start()
		return
	}
	openPath(filepath.Dir(absPath(p)))
}
