package ops

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/timecode"
)

var qualities = []string{"balanced", "high", "small"}

// All is every op, in menu order.
var All = []*Op{
	convertOp, compressOp, trimOp, audioOp, gifOp, resizeOp,
	speedOp, rotateOp, mergeOp, framesOp, subsOp, infoOp,
}

// ---- convert ----------------------------------------------------------------------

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

// ---- compress ---------------------------------------------------------------------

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

// ---- trim -------------------------------------------------------------------------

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

// ---- audio ------------------------------------------------------------------------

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

// ---- gif --------------------------------------------------------------------------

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

// ---- resize -----------------------------------------------------------------------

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

// ---- speed ------------------------------------------------------------------------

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

// ---- rotate -----------------------------------------------------------------------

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

// ---- merge ------------------------------------------------------------------------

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

// ---- frames -----------------------------------------------------------------------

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

// ---- subtitles --------------------------------------------------------------------

var subsOp = &Op{
	Name: "subtitles", Desc: "burn in or embed .srt / .ass / .vtt",
	Fields: []Field{
		{Key: "file", Label: "subtitle file", Kind: Text, Hint: "path to .srt / .ass / .vtt (a matching file is picked automatically)"},
		{Key: "mode", Label: "mode", Kind: Choice, Options: []string{"embed", "burn"}, Default: "embed",
			Hint: "embed adds a track viewers can toggle (instant) · burn draws it into the picture"},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "subtitles"); err != nil {
			return nil, err
		}
		sub := strings.TrimSpace(v["file"])
		if sub == "" {
			sub = SiblingSubs(src.Path)
		}
		if sub == "" {
			return nil, fmt.Errorf("choose a subtitle file")
		}
		if _, err := os.Stat(sub); err != nil {
			return nil, fmt.Errorf("subtitle file %s not found", sub)
		}
		if v["mode"] == "burn" {
			if !ff.HasFilter("subtitles") {
				return nil, fmt.Errorf("your ffmpeg was built without libass, so it can't burn subtitles; use embed, or install an ffmpeg with libass")
			}
			out := outPath(v, src, "subbed", "mp4")
			esc := strings.NewReplacer(`\`, `\\\\`, `'`, `\\\'`, `:`, `\\:`, `,`, `\,`, `[`, `\[`, `]`, `\]`).Replace(sub)
			args := append([]string{"-i", src.Path, "-vf", "subtitles=" + esc}, h264(20)...)
			args = append(append(append(args, "-c:a", "copy"), faststart(out)...), out)
			return &Plan{Args: args, Output: out, Total: src.Duration}, nil
		}
		ext := extOf(src)
		if ext != "mkv" && ext != "mp4" && ext != "mov" && ext != "m4v" {
			ext = "mkv"
		}
		out := outPath(v, src, "subbed", ext)
		codec := "mov_text"
		if strings.HasSuffix(strings.ToLower(out), ".mkv") {
			codec = "srt"
			if strings.HasSuffix(strings.ToLower(sub), ".ass") {
				codec = "ass"
			}
		}
		args := []string{"-i", src.Path, "-i", sub, "-map", "0:v", "-map", "0:a?", "-map", "1:0", "-c", "copy", "-c:s", codec, out}
		return &Plan{Args: args, Output: out, Total: src.Duration}, nil
	},
}

// SiblingSubs finds a subtitle file next to path with the same base name.
func SiblingSubs(path string) string {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for _, e := range []string{".srt", ".ass", ".vtt", ".en.srt"} {
		if _, err := os.Stat(base + e); err == nil {
			return base + e
		}
	}
	return ""
}

// ---- info -------------------------------------------------------------------------

var infoOp = &Op{Name: "info", Desc: "what's inside this file", Inspect: true}
