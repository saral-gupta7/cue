package tui

import (
	"os"
	"path/filepath"
	"strings"
)

var mediaExt = map[string]bool{}

func init() {
	for _, e := range strings.Fields("mp4 mkv mov webm avi m4v flv wmv mpg mpeg ts m2ts mts 3gp ogv gif mp3 m4a aac wav flac ogg opus wma aiff aif alac") {
		mediaExt["."+e] = true
	}
}

func IsMedia(path string) bool { return mediaExt[strings.ToLower(filepath.Ext(path))] }

func tildify(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func Rel(path string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return path
	}
	if r, err := filepath.Rel(cwd, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}

func relAll(ps []string) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = Rel(p)
	}
	return out
}
