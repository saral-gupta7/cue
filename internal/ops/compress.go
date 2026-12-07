package ops

import (
	"fmt"
	"strconv"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/timecode"
)

var compressOp = &Op{
	Name: "compress", Desc: "smaller file, same look · by quality or target size",
	Fields: []Field{
		{Key: "by", Label: "by", Kind: Choice, Options: []string{"quality", "size"}, Default: "quality"},
		{Key: "level", Label: "level", Kind: Choice, Options: []string{"balanced", "light", "strong"}, Default: "balanced",
			Show: func(v Values) bool { return v["by"] != "size" }},
		{Key: "size", Label: "target MB", Kind: Text, Default: "25", Hint: "e.g. 25 for Discord, 16 for WhatsApp",
			Show: func(v Values) bool { return v["by"] == "size" }},
		{Key: "codec", Label: "codec", Kind: Choice, Options: []string{"h264", "h265"}, Default: "h264",
			Hint: "h265 is ~40% smaller at the same quality, but older devices may not play it"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "compress"); err != nil {
			return nil, err
		}
		out := outPath(v, src, "small", "mp4")
		enc, tag := "libx264", []string{}
		if v["codec"] == "h265" {
			enc, tag = "libx265", []string{"-tag:v", "hvc1", "-x265-params", "log-level=error"}
		}
		args := []string{"-i", src.Path, "-c:v", enc, "-preset", "medium", "-pix_fmt", "yuv420p"}
		if v["by"] == "size" {
			mb, err := parseNum(v, "size", 0.1, 1e6)
			if err != nil {
				return nil, err
			}
			if src.Duration <= 0 {
				return nil, fmt.Errorf("can't target a size: unknown duration")
			}
			audio := 128.0
			kbps := mb*8192/src.Duration*0.97 - audio
			if kbps < 50 {
				return nil, fmt.Errorf("%g MB is too small for %s of video", mb, timecode.Format(src.Duration))
			}
			k := strconv.Itoa(int(kbps))
			args = append(args, "-b:v", k+"k", "-maxrate", strconv.Itoa(int(kbps*1.5))+"k", "-bufsize", strconv.Itoa(int(kbps*2))+"k")
		} else {
			crf := map[string]int{"light": 23, "balanced": 27, "strong": 31}[v["level"]]
			if v["codec"] == "h265" {
				crf += 3
			}
			args = append(args, "-crf", strconv.Itoa(crf))
		}
		args = append(append(append(args, tag...), aac(128)...), faststart(out)...)
		return &Plan{Args: append(args, out), Output: out, Total: src.Duration}, nil
	},
}
