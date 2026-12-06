// Package ff wraps the ffmpeg and ffprobe binaries.
package ff

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Stream is one audio, video or subtitle stream in a file.
type Stream struct {
	Index      int    `json:"index"`
	Type       string `json:"codec_type"`
	Codec      string `json:"codec_name"`
	Profile    string `json:"profile"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	PixFmt     string `json:"pix_fmt"`
	FrameRate  string `json:"avg_frame_rate"`
	SampleRate string `json:"sample_rate"`
	Channels   int    `json:"channels"`
	Layout     string `json:"channel_layout"`
	BitRate    string `json:"bit_rate"`
	Tags       struct {
		Language string `json:"language"`
	} `json:"tags"`
	Disposition struct {
		AttachedPic int `json:"attached_pic"`
	} `json:"disposition"`
}

// Info is what ffprobe knows about a media file.
type Info struct {
	Path     string
	Size     int64
	Format   string
	Duration float64
	BitRate  int64
	Streams  []Stream
}

// Video returns the first real video stream (not cover art), if any.
func (i *Info) Video() *Stream {
	for k := range i.Streams {
		s := &i.Streams[k]
		if s.Type == "video" && s.Disposition.AttachedPic == 0 {
			return s
		}
	}
	return nil
}

// Audio returns the first audio stream, if any.
func (i *Info) Audio() *Stream {
	for k := range i.Streams {
		if i.Streams[k].Type == "audio" {
			return &i.Streams[k]
		}
	}
	return nil
}

// FPS returns the video frame rate as a float (0 if unknown).
func (s *Stream) FPS() float64 {
	if s == nil {
		return 0
	}
	n, d, ok := strings.Cut(s.FrameRate, "/")
	a, _ := strconv.ParseFloat(n, 64)
	if !ok {
		return a
	}
	b, _ := strconv.ParseFloat(d, 64)
	if b == 0 {
		return 0
	}
	return a / b
}

// Probe runs ffprobe on path.
func Probe(ctx context.Context, path string) (*Info, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s is a folder", path)
	}
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", path).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("ffprobe: %s", strings.TrimSpace(lastLine(string(ee.Stderr))))
		}
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	var raw struct {
		Streams []Stream `json:"streams"`
		Format  struct {
			Name     string `json:"format_long_name"`
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	info := &Info{Path: path, Size: st.Size(), Format: raw.Format.Name, Streams: raw.Streams}
	info.Duration, _ = strconv.ParseFloat(raw.Format.Duration, 64)
	info.BitRate, _ = strconv.ParseInt(raw.Format.BitRate, 10, 64)
	if len(info.Streams) == 0 {
		return nil, fmt.Errorf("no audio or video found in %s", path)
	}
	return info, nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// Summary is a one-line description: "12:41 · 1920×1080 · h264 · 412 MB".
func (i *Info) Summary() string {
	var parts []string
	if i.Duration > 0 {
		parts = append(parts, fmtDur(i.Duration))
	}
	if v := i.Video(); v != nil {
		parts = append(parts, fmt.Sprintf("%d×%d", v.Width, v.Height), v.Codec)
	} else if a := i.Audio(); a != nil {
		parts = append(parts, a.Codec)
	}
	parts = append(parts, HumanSize(i.Size))
	return strings.Join(parts, " · ")
}

func fmtDur(sec float64) string {
	s := int(sec + 0.5)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// HumanSize formats bytes as "412 MB".
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	v := float64(n) / float64(div)
	if v >= 100 {
		return fmt.Sprintf("%.0f %cB", v, "KMGTPE"[exp])
	}
	return fmt.Sprintf("%.1f %cB", v, "KMGTPE"[exp])
}
