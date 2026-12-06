// Package ops defines every action cue can perform. Each op describes its
// options once; the TUI turns them into a form and the CLI into flags.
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

// Kind is how a field is edited.
type Kind int

const (
	Text   Kind = iota // free text
	Choice             // one of Options, cycled with ←/→
	Time               // a timecode
)

// Field is one option of an op.
type Field struct {
	Key     string // also the CLI flag name
	Label   string
	Kind    Kind
	Options []string
	Default string
	Hint    string
	Free    bool              // Options are suggestions; any value is accepted from flags
	Show    func(Values) bool // nil = always shown
}

// Visible reports whether the field applies given the current values.
func (f Field) Visible(v Values) bool { return f.Show == nil || f.Show(v) }

// Values holds the chosen option values by key.
type Values map[string]string

// Plan is a ready-to-run ffmpeg invocation.
type Plan struct {
	Args   []string
	Output string  // file (or folder, for frame sequences)
	Total  float64 // expected output duration, for progress
	MkDir  bool    // Output is a folder that must be created first
}

// Op is one action.
type Op struct {
	Name      string
	Desc      string
	Fields    []Field
	MinInputs int  // merge needs 2+
	Inspect   bool // info: shows details instead of running ffmpeg
	Build     func(in []*ff.Info, v Values) (*Plan, error)
}

// Defaults returns the default values of every field.
func (o *Op) Defaults() Values {
	v := Values{}
	for _, f := range o.Fields {
		v[f.Key] = f.Default
	}
	return v
}

// Find returns the op with the given name.
func Find(name string) *Op {
	for _, o := range All {
		if o.Name == name {
			return o
		}
	}
	return nil
}

// ---- shared helpers ---------------------------------------------------------------

// OutputField is appended to every op that writes a file.
var OutputField = Field{Key: "output", Label: "output", Kind: Text, Hint: "leave empty for an automatic name"}

func outPath(v Values, in *ff.Info, suffix, ext string) string {
	if o := strings.TrimSpace(v["output"]); o != "" {
		if filepath.Ext(o) == "" && ext != "" {
			o += "." + ext
		}
		return o
	}
	base := strings.TrimSuffix(in.Path, filepath.Ext(in.Path))
	if ext == "" {
		ext = strings.TrimPrefix(filepath.Ext(in.Path), ".")
	}
	return Unique(base + "-" + suffix + dotted(ext))
}

func dotted(ext string) string {
	if ext == "" {
		return ""
	}
	return "." + ext
}

// Unique returns p, or p with -2, -3, … appended before the extension if p exists.
func Unique(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(c); os.IsNotExist(err) {
			return c
		}
	}
}

func extOf(in *ff.Info) string { return strings.ToLower(strings.TrimPrefix(filepath.Ext(in.Path), ".")) }

func needVideo(in *ff.Info, op string) error {
	if in.Video() == nil {
		return fmt.Errorf("%s needs a video, but %s has no video stream", op, filepath.Base(in.Path))
	}
	return nil
}

func parseTime(v Values, key string, def float64) (float64, error) {
	s := strings.TrimSpace(v[key])
	if s == "" {
		return def, nil
	}
	t, err := timecode.Parse(s)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return t, nil
}

func parseNum(v Values, key string, lo, hi float64) (float64, error) {
	s := strings.TrimSuffix(strings.TrimSpace(strings.ToLower(v[key])), "x")
	n, err := strconv.ParseFloat(strings.TrimSuffix(s, "mb"), 64)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a number between %g and %g", key, lo, hi)
	}
	return n, nil
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// h264 returns video encoder args at the given CRF.
func h264(crf int) []string {
	return []string{"-c:v", "libx264", "-preset", "medium", "-crf", strconv.Itoa(crf), "-pix_fmt", "yuv420p"}
}

func aac(kbps int) []string { return []string{"-c:a", "aac", "-b:a", fmt.Sprintf("%dk", kbps)} }

// faststart for mp4-family outputs so they play while downloading.
func faststart(out string) []string {
	switch strings.ToLower(filepath.Ext(out)) {
	case ".mp4", ".mov", ".m4a", ".m4v":
		return []string{"-movflags", "+faststart"}
	}
	return nil
}

// audioCodec returns encoder args for an audio-only format.
func audioCodec(format, quality string) []string {
	switch format {
	case "mp3":
		q := map[string]string{"high": "0", "balanced": "2", "small": "5"}[quality]
		return []string{"-c:a", "libmp3lame", "-q:a", q}
	case "m4a", "aac":
		return aac(map[string]int{"high": 256, "balanced": 192, "small": 128}[quality])
	case "opus":
		return []string{"-c:a", "libopus", "-b:a", map[string]string{"high": "160k", "balanced": "128k", "small": "64k"}[quality]}
	case "flac":
		return []string{"-c:a", "flac"}
	case "wav":
		return []string{"-c:a", "pcm_s16le"}
	}
	return nil
}

func isAudioFormat(f string) bool {
	switch f {
	case "mp3", "m4a", "aac", "opus", "flac", "wav":
		return true
	}
	return false
}

// atempo chains atempo filters for factors outside 0.5–2.
func atempo(f float64) string {
	var parts []string
	for f > 2 {
		parts = append(parts, "atempo=2")
		f /= 2
	}
	for f < 0.5 {
		parts = append(parts, "atempo=0.5")
		f /= 0.5
	}
	parts = append(parts, "atempo="+strconv.FormatFloat(f, 'f', 4, 64))
	return strings.Join(parts, ",")
}

// Clamp keeps [start, end) inside the input duration.
func span(in *ff.Info, start, end float64) (float64, float64, error) {
	if end <= 0 || (in.Duration > 0 && end > in.Duration) {
		end = in.Duration
	}
	if in.Duration > 0 && start >= in.Duration {
		return 0, 0, fmt.Errorf("start %s is past the end (%s)", timecode.Format(start), timecode.Format(in.Duration))
	}
	if end > 0 && end <= start {
		return 0, 0, fmt.Errorf("end must be after start")
	}
	return start, end, nil
}
