package ops

import (
	"fmt"
	"path/filepath"

	"github.com/saral-gupta7/cue/internal/ff"
)

var audioOp = &Op{
	Name: "audio", Desc: "extract, remove or normalise audio",
	Fields: []Field{
		{Key: "action", Label: "action", Kind: Choice, Options: []string{"extract", "remove", "normalise"}, Default: "extract",
			Hint: "normalise evens out loudness (EBU R128, like streaming services)"},
		{Key: "format", Label: "format", Kind: Choice, Options: []string{"mp3", "m4a", "opus", "flac", "wav"}, Default: "mp3",
			Show: func(v Values) bool { return v["action"] == "extract" }},
		{Key: "quality", Label: "quality", Kind: Choice, Options: qualities, Default: "balanced",
			Show: func(v Values) bool { return v["action"] == "extract" }},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		switch v["action"] {
		case "remove":
			if err := needVideo(src, "removing audio"); err != nil {
				return nil, err
			}
			out := outPath(v, src, "muted", "")
			return &Plan{Args: []string{"-i", src.Path, "-map", "0:v", "-c", "copy", "-an", out}, Output: out, Total: src.Duration}, nil
		case "normalise":
			if src.Audio() == nil {
				return nil, fmt.Errorf("%s has no audio", filepath.Base(src.Path))
			}
			out := outPath(v, src, "normalised", "")
			args := []string{"-i", src.Path, "-af", "loudnorm=I=-16:TP=-1.5:LRA=11"}
			if src.Video() != nil {
				args = append(args, "-c:v", "copy")
			}
			ac := audioCodec(extOf(src), "high")
			if ac == nil {
				ac = aac(192)
			}
			args = append(append(args, ac...), out)
			return &Plan{Args: args, Output: out, Total: src.Duration}, nil
		}
		if src.Audio() == nil {
			return nil, fmt.Errorf("%s has no audio to extract", filepath.Base(src.Path))
		}
		out := outPath(v, src, "audio", v["format"])
		args := append([]string{"-i", src.Path, "-vn"}, audioCodec(v["format"], v["quality"])...)
		return &Plan{Args: append(args, out), Output: out, Total: src.Duration}, nil
	},
}
