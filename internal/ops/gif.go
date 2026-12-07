package ops

import (
	"strconv"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/timecode"
)

var gifOp = &Op{
	Name: "gif", Desc: "clip → crisp gif with an optimised palette",
	Fields: []Field{
		{Key: "start", Label: "start", Kind: Time, Default: "0:00"},
		{Key: "length", Label: "length", Kind: Time, Default: "5", Hint: "seconds; gifs get big fast"},
		{Key: "width", Label: "width", Kind: Choice, Options: []string{"480", "320", "640", "800", "original"}, Default: "480", Free: true},
		{Key: "fps", Label: "fps", Kind: Choice, Options: []string{"15", "10", "20", "25"}, Default: "15", Free: true},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "gif"); err != nil {
			return nil, err
		}
		start, err := parseTime(v, "start", 0)
		if err != nil {
			return nil, err
		}
		length, err := parseTime(v, "length", 5)
		if err != nil {
			return nil, err
		}
		_, end, err := span(src, start, start+length)
		if err != nil {
			return nil, err
		}
		scale := ""
		if v["width"] != "original" && v["width"] != "" {
			w, err := parseNum(v, "width", 16, 8192)
			if err != nil {
				return nil, err
			}
			scale = ",scale=" + strconv.Itoa(int(w)) + ":-2:flags=lanczos"
		}
		fps, err := parseNum(v, "fps", 1, 60)
		if err != nil {
			return nil, err
		}
		filter := "fps=" + num(fps) + scale + ",split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle"
		out := outPath(v, src, "clip", "gif")
		args := []string{"-ss", timecode.FF(start), "-t", timecode.FF(end - start), "-i", src.Path,
			"-filter_complex", filter, "-loop", "0", out}
		return &Plan{Args: args, Output: out, Total: end - start}, nil
	},
}
