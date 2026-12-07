package ops

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/saral-gupta7/cue/internal/ff"
)

var subsOp = &Op{
	Name: "subtitles", Desc: "burn in or embed .srt / .ass / .vtt",
	Fields: []Field{
		{Key: "file", Label: "subtitle file", Kind: Text, Hint: "path to .srt / .ass / .vtt (a matching file is picked automatically)"},
		{Key: "mode", Label: "mode", Kind: Choice, Options: []string{"embed", "burn"}, Default: "embed",
			Hint: "embed adds a track viewers can toggle (instant) · burn draws it into the picture"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "subtitles"); err != nil {
			return nil, err
		}
		sub := strings.TrimSpace(v["file"])
		if sub == "" {
			sub = SiblingSubs(src.Path)
		}
		if sub == "" {
			return nil, fmt.Errorf("choose a subtitle file")
		}
		if _, err := os.Stat(sub); err != nil {
			return nil, fmt.Errorf("subtitle file %s not found", sub)
		}
		if v["mode"] == "burn" {
			if !ff.HasFilter("subtitles") {
				return nil, fmt.Errorf("your ffmpeg was built without libass, so it can't burn subtitles; use embed, or install an ffmpeg with libass")
			}
			out := outPath(v, src, "subbed", "mp4")
			esc := strings.NewReplacer(`\`, `\\\\`, `'`, `\\\'`, `:`, `\\:`, `,`, `\,`, `[`, `\[`, `]`, `\]`).Replace(sub)
			args := append([]string{"-i", src.Path, "-vf", "subtitles=" + esc}, h264(20)...)
			args = append(append(append(args, "-c:a", "copy"), faststart(out)...), out)
			return &Plan{Args: args, Output: out, Total: src.Duration}, nil
		}
		ext := extOf(src)
		if ext != "mkv" && ext != "mp4" && ext != "mov" && ext != "m4v" {
			ext = "mkv"
		}
		out := outPath(v, src, "subbed", ext)
		codec := "mov_text"
		if strings.HasSuffix(strings.ToLower(out), ".mkv") {
			codec = "srt"
			if strings.HasSuffix(strings.ToLower(sub), ".ass") {
				codec = "ass"
			}
		}
		args := []string{"-i", src.Path, "-i", sub, "-map", "0:v", "-map", "0:a?", "-map", "1:0", "-c", "copy", "-c:s", codec, out}
		return &Plan{Args: args, Output: out, Total: src.Duration}, nil
	},
}

func SiblingSubs(path string) string {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for _, e := range []string{".srt", ".ass", ".vtt", ".en.srt"} {
		if _, err := os.Stat(base + e); err == nil {
			return base + e
		}
	}
	return ""
}
