package ops

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/saral-gupta7/cue/internal/ff"
)

var mergeOp = &Op{
	Name: "merge", Desc: "join clips end to end", MinInputs: 2,
	Fields: []Field{
		{Key: "mode", Label: "mode", Kind: Choice, Options: []string{"safe", "fast"}, Default: "safe",
			Hint: "safe re-encodes so any clips join · fast is instant but clips must share codec & size"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		first := in[0]
		var total float64
		for _, i := range in {
			total += i.Duration
		}
		out := outPath(v, first, "merged", "")
		if v["mode"] == "fast" {
			list, err := os.CreateTemp("", "cue-merge-*.txt")
			if err != nil {
				return nil, err
			}
			for _, i := range in {
				abs, _ := filepath.Abs(i.Path)
				fmt.Fprintf(list, "file '%s'\n", strings.ReplaceAll(abs, "'", `'\''`))
			}
			list.Close()
			args := []string{"-f", "concat", "-safe", "0", "-i", list.Name(), "-c", "copy"}
			return &Plan{Args: append(append(args, faststart(out)...), out), Output: out, Total: total}, nil
		}
		fv := first.Video()
		audio := true
		for _, i := range in {
			if i.Audio() == nil {
				audio = false
			}
			if (i.Video() == nil) != (fv == nil) {
				return nil, fmt.Errorf("can't merge video with audio-only files")
			}
		}
		var args []string
		var f, pads strings.Builder
		for k, i := range in {
			args = append(args, "-i", i.Path)
			if fv != nil {
				fmt.Fprintf(&f, "[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=%s,format=yuv420p[v%d];",
					k, fv.Width, fv.Height, fv.Width, fv.Height, num(max(1, float64(int(fv.FPS()*100+0.5))/100)), k)
				fmt.Fprintf(&pads, "[v%d]", k)
			}
			if audio {
				fmt.Fprintf(&f, "[%d:a]aresample=48000,aformat=channel_layouts=stereo[a%d];", k, k)
				fmt.Fprintf(&pads, "[a%d]", k)
			}
		}
		nv, na := 0, 0
		if fv != nil {
			nv = 1
		}
		if audio {
			na = 1
		}
		fmt.Fprintf(&f, "%sconcat=n=%d:v=%d:a=%d", pads.String(), len(in), nv, na)
		if fv != nil {
			f.WriteString("[v]")
		}
		args = append(args, "-filter_complex")
		filter := f.String()
		if audio {
			filter += "[a]"
		}
		args = append(args, filter)
		if fv != nil {
			args = append(append(args, "-map", "[v]"), h264(20)...)
		}
		if audio {
			args = append(append(args, "-map", "[a]"), aac(192)...)
		}
		args = append(append(args, faststart(out)...), out)
		return &Plan{Args: args, Output: out, Total: total}, nil
	},
}
