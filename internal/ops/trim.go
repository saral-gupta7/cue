package ops

import (
	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/timecode"
)

var trimOp = &Op{
	Name: "trim", Desc: "cut a clip by start / end",
	Fields: []Field{
		{Key: "start", Label: "start", Kind: Time, Default: "0:00", Hint: "90 · 1:30 · 00:01:30.5 · 1m30s"},
		{Key: "end", Label: "end", Kind: Time, Hint: "empty = until the end"},
		{Key: "mode", Label: "mode", Kind: Choice, Options: []string{"fast", "precise"}, Default: "fast",
			Hint: "fast copies streams (instant, cuts on keyframes) · precise re-encodes to the exact frame"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		start, err := parseTime(v, "start", 0)
		if err != nil {
			return nil, err
		}
		end, err := parseTime(v, "end", 0)
		if err != nil {
			return nil, err
		}
		if start, end, err = span(src, start, end); err != nil {
			return nil, err
		}
		out := outPath(v, src, "trim", "")
		args := []string{"-ss", timecode.FF(start), "-i", src.Path}
		if end > 0 {
			args = append(args, "-t", timecode.FF(end-start))
		}
		if v["mode"] == "precise" {
			if src.Video() != nil {
				args = append(args, h264(18)...)
			}
			args = append(args, aac(192)...)
		} else {
			args = append(args, "-map", "0", "-c", "copy", "-avoid_negative_ts", "make_zero")
		}
		args = append(append(args, faststart(out)...), out)
		return &Plan{Args: args, Output: out, Total: end - start}, nil
	},
}
