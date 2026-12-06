package ff

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// Section is a titled group of label/value rows.
type Section struct {
	Title string
	Rows  [][2]string
}

// Describe turns probe info into readable sections.
func (i *Info) Describe() []Section {
	file := Section{Title: "file", Rows: [][2]string{
		{"name", filepath.Base(i.Path)},
		{"container", i.Format},
		{"size", HumanSize(i.Size)},
	}}
	if i.Duration > 0 {
		file.Rows = append(file.Rows, [2]string{"duration", fmtDur(i.Duration)})
	}
	if i.BitRate > 0 {
		file.Rows = append(file.Rows, [2]string{"bitrate", kbps(i.BitRate)})
	}
	out := []Section{file}
	for _, s := range i.Streams {
		sec := Section{Title: fmt.Sprintf("#%d %s", s.Index, s.Type)}
		codec := s.Codec
		if s.Profile != "" && s.Profile != "unknown" {
			codec += " (" + strings.ToLower(s.Profile) + ")"
		}
		sec.Rows = append(sec.Rows, [2]string{"codec", codec})
		switch s.Type {
		case "video":
			if s.Disposition.AttachedPic == 1 {
				sec.Title += " · cover art"
			}
			sec.Rows = append(sec.Rows, [2]string{"size", fmt.Sprintf("%d × %d", s.Width, s.Height)})
			if f := s.FPS(); f > 0 && s.Disposition.AttachedPic == 0 {
				sec.Rows = append(sec.Rows, [2]string{"fps", strconv.FormatFloat(float64(int(f*100+0.5))/100, 'f', -1, 64)})
			}
			if s.PixFmt != "" {
				sec.Rows = append(sec.Rows, [2]string{"pixels", s.PixFmt})
			}
		case "audio":
			ch := strconv.Itoa(s.Channels) + " ch"
			if s.Layout != "" {
				ch = s.Layout
			}
			sec.Rows = append(sec.Rows, [2]string{"channels", ch})
			if s.SampleRate != "" {
				sec.Rows = append(sec.Rows, [2]string{"sample rate", s.SampleRate + " Hz"})
			}
		}
		if b, err := strconv.ParseInt(s.BitRate, 10, 64); err == nil && b > 0 {
			sec.Rows = append(sec.Rows, [2]string{"bitrate", kbps(b)})
		}
		if s.Tags.Language != "" && s.Tags.Language != "und" {
			sec.Rows = append(sec.Rows, [2]string{"language", s.Tags.Language})
		}
		out = append(out, sec)
	}
	return out
}

func kbps(b int64) string {
	if b >= 1_000_000 {
		return fmt.Sprintf("%.1f Mb/s", float64(b)/1e6)
	}
	return fmt.Sprintf("%d kb/s", b/1000)
}

// Brief is a compact single-section summary for previews.
func (i *Info) Brief() Section {
	sec := Section{Title: "preview"}
	if i.Duration > 0 {
		sec.Rows = append(sec.Rows, [2]string{"length", fmtDur(i.Duration)})
	}
	if v := i.Video(); v != nil {
		sec.Rows = append(sec.Rows, [2]string{"video", fmt.Sprintf("%d×%d %s", v.Width, v.Height, v.Codec)})
		if f := v.FPS(); f > 0 {
			sec.Rows = append(sec.Rows, [2]string{"fps", strconv.FormatFloat(float64(int(f*100+0.5))/100, 'f', -1, 64)})
		}
	}
	if a := i.Audio(); a != nil {
		ch := a.Layout
		if ch == "" {
			ch = strconv.Itoa(a.Channels) + " ch"
		}
		sec.Rows = append(sec.Rows, [2]string{"audio", a.Codec + " · " + ch})
	}
	sec.Rows = append(sec.Rows, [2]string{"size", HumanSize(i.Size)})
	if i.BitRate > 0 {
		sec.Rows = append(sec.Rows, [2]string{"bitrate", kbps(i.BitRate)})
	}
	return sec
}
