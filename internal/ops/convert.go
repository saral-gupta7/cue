package ops

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/saral-gupta7/cue/internal/ff"
)

var convertOp = &Op{
	Name: "convert", Desc: "change format · mp4 mkv webm mov mp3 wav …",
	Fields: []Field{
		{Key: "format", Label: "format", Kind: Choice, Options: []string{"mp4", "mkv", "webm", "mov", "mp3", "m4a", "opus", "flac", "wav"}, Default: "mp4"},
		{Key: "mode", Label: "mode", Kind: Choice, Options: []string{"re-encode", "copy"}, Default: "re-encode",
			Hint: "copy just rewraps the streams: instant, no quality loss, but not every codec fits every format"},
		{Key: "quality", Label: "quality", Kind: Choice, Options: qualities, Default: "balanced",
			Show: func(v Values) bool { return v["mode"] != "copy" }},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src, fmtName := in[0], v["format"]
		out := outPath(v, src, "converted", fmtName)
		if strings.EqualFold(out, src.Path) {
			return nil, fmt.Errorf("output would overwrite the input")
		}
		args := []string{"-i", src.Path}
		switch {
		case v["mode"] == "copy" && isAudioFormat(fmtName):
			args = append(args, "-vn", "-c:a", "copy")
		case v["mode"] == "copy":
			args = append(args, "-map", "0", "-c", "copy")
		case isAudioFormat(fmtName):
			if src.Audio() == nil {
				return nil, fmt.Errorf("%s has no audio to convert", filepath.Base(src.Path))
			}
			args = append(append(args, "-vn"), audioCodec(fmtName, v["quality"])...)
		case fmtName == "webm":
			crf := map[string]string{"high": "24", "balanced": "31", "small": "38"}[v["quality"]]
			args = append(args, "-c:v", "libvpx-vp9", "-crf", crf, "-b:v", "0", "-row-mt", "1", "-deadline", "good", "-cpu-used", "4",
				"-c:a", "libopus", "-b:a", "128k")
		default:
			if src.Video() == nil {
				return nil, fmt.Errorf("%s has no video; pick an audio format", filepath.Base(src.Path))
			}
			crf := map[string]int{"high": 18, "balanced": 22, "small": 27}[v["quality"]]
			args = append(append(args, h264(crf)...), aac(192)...)
		}
		args = append(append(args, faststart(out)...), out)
		return &Plan{Args: args, Output: out, Total: src.Duration}, nil
	},
}
