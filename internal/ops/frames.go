package ops

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/timecode"
)

var framesOp = &Op{
	Name: "frames", Desc: "thumbnail · contact sheet · every n seconds",
	Fields: []Field{
		{Key: "kind", Label: "kind", Kind: Choice, Options: []string{"thumbnail", "sheet", "every"}, Default: "thumbnail",
			Hint: "one still · a 4×4 grid of the whole video · a still every n seconds"},
		{Key: "at", Label: "at", Kind: Time, Hint: "empty = 10% in", Show: func(v Values) bool { return v["kind"] == "thumbnail" }},
		{Key: "every", Label: "every (s)", Kind: Text, Default: "10", Show: func(v Values) bool { return v["kind"] == "every" }},
		{Key: "format", Label: "format", Kind: Choice, Options: []string{"jpg", "png", "webp"}, Default: "jpg"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "frames"); err != nil {
			return nil, err
		}
		ext := v["format"]
		q := []string{}
		if ext == "jpg" {
			q = []string{"-q:v", "2"}
		}
		switch v["kind"] {
		case "sheet":
			if src.Duration <= 0 {
				return nil, fmt.Errorf("can't build a sheet: unknown duration")
			}
			out := outPath(v, src, "sheet", ext)
			vf := fmt.Sprintf("fps=16/%s,scale=480:-2,tile=4x4:padding=6:margin=6:color=0x111111", num(src.Duration))
			args := append([]string{"-i", src.Path, "-vf", vf, "-frames:v", "1", "-update", "1"}, q...)
			return &Plan{Args: append(args, out), Output: out, Total: src.Duration}, nil
		case "every":
			n, err := parseNum(v, "every", 0.04, 86400)
			if err != nil {
				return nil, err
			}
			dir := strings.TrimSpace(v["output"])
			if dir == "" {
				dir = Unique(strings.TrimSuffix(src.Path, filepath.Ext(src.Path)) + "-frames")
			}
			args := append([]string{"-i", src.Path, "-vf", "fps=1/" + num(n)}, q...)
			return &Plan{Args: append(args, filepath.Join(dir, "frame-%04d."+ext)), Output: dir, Total: src.Duration, MkDir: true}, nil
		}
		at, err := parseTime(v, "at", src.Duration*0.1)
		if err != nil {
			return nil, err
		}
		if _, _, err := span(src, at, 0); err != nil {
			return nil, err
		}
		out := outPath(v, src, "thumb", ext)
		args := append([]string{"-ss", timecode.FF(at), "-i", src.Path, "-frames:v", "1", "-update", "1"}, q...)
		return &Plan{Args: append(args, out), Output: out}, nil
	},
}
