package ops

import (
	"fmt"

	"github.com/saral-gupta7/cue/internal/ff"
)

var speedOp = &Op{
	Name: "speed", Desc: "0.25× – 4× · audio stays in sync and in pitch",
	Fields: []Field{
		{Key: "factor", Label: "speed", Kind: Choice, Options: []string{"2", "1.5", "1.25", "0.75", "0.5", "0.25", "3", "4"}, Default: "2", Free: true,
			Hint: "×; below 1 is slow motion"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		f, err := parseNum(v, "factor", 0.1, 16)
		if err != nil {
			return nil, err
		}
		out := outPath(v, src, num(f)+"x", "")
		args := []string{"-i", src.Path}
		hasV, hasA := src.Video() != nil, src.Audio() != nil
		switch {
		case hasV && hasA:
			args = append(args, "-filter_complex", fmt.Sprintf("[0:v]setpts=PTS/%s[v];[0:a]%s[a]", num(f), atempo(f)), "-map", "[v]", "-map", "[a]")
		case hasV:
			args = append(args, "-vf", "setpts=PTS/"+num(f))
		default:
			args = append(args, "-af", atempo(f))
		}
		if hasV {
			args = append(args, h264(20)...)
		}
		if hasA {
			ac := audioCodec(extOf(src), "high")
			if hasV || ac == nil {
				ac = aac(192)
			}
			args = append(args, ac...)
		}
		args = append(append(args, faststart(out)...), out)
		return &Plan{Args: args, Output: out, Total: src.Duration / f}, nil
	},
}
