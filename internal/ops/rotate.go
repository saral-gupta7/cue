package ops

import (
	"fmt"

	"github.com/saral-gupta7/cue/internal/ff"
)

var rotateOp = &Op{
	Name: "rotate", Desc: "turn or flip · 90° 180° mirror",
	Fields: []Field{
		{Key: "how", Label: "how", Kind: Choice, Options: []string{"90° right", "90° left", "180°", "mirror", "flip"}, Default: "90° right"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "rotate"); err != nil {
			return nil, err
		}
		vf := map[string]string{"90° right": "transpose=1", "90° left": "transpose=2", "180°": "hflip,vflip", "mirror": "hflip", "flip": "vflip"}[v["how"]]
		if vf == "" {
			return nil, fmt.Errorf("unknown rotation %q", v["how"])
		}
		out := outPath(v, src, "rotated", "")
		args := append([]string{"-i", src.Path, "-vf", vf}, h264(18)...)
		args = append(append(append(args, "-c:a", "copy"), faststart(out)...), out)
		return &Plan{Args: args, Output: out, Total: src.Duration}, nil
	},
}
