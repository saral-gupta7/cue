package ops

import (
	"fmt"
	"strings"

	"github.com/saral-gupta7/cue/internal/ff"
)

var resizeOp = &Op{
	Name: "resize", Desc: "scale to 4k 1080p 720p 480p · or custom",
	Fields: []Field{
		{Key: "to", Label: "to", Kind: Choice, Options: []string{"1080p", "720p", "480p", "360p", "1440p", "2160p", "custom"}, Default: "720p"},
		{Key: "width", Label: "width", Kind: Text, Default: "1280", Hint: "height follows the aspect ratio",
			Show: func(v Values) bool { return v["to"] == "custom" }},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "resize"); err != nil {
			return nil, err
		}
		var scale string
		if v["to"] == "custom" {
			w, err := parseNum(v, "width", 16, 16384)
			if err != nil {
				return nil, err
			}
			scale = fmt.Sprintf("scale=%d:-2", int(w)/2*2)
		} else {
			h := strings.TrimSuffix(v["to"], "p")
			vs := src.Video()
			if vs.Height > 0 && vs.Width > 0 && vs.Height > vs.Width { // portrait: the "p" applies to width
				scale = "scale=" + h + ":-2"
			} else {
				scale = "scale=-2:" + h
			}
		}
		out := outPath(v, src, v["to"], "")
		if v["to"] == "custom" {
			out = outPath(v, src, "resized", "")
		}
		args := append([]string{"-i", src.Path, "-vf", scale + ":flags=lanczos"}, h264(20)...)
		args = append(append(append(args, "-c:a", "copy"), faststart(out)...), out)
		return &Plan{Args: args, Output: out, Total: src.Duration}, nil
	},
}
