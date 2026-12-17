package ops

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/saral-gupta7/cue/internal/ff"
)

func clip(path string, w, h int) *ff.Info {
	return &ff.Info{Path: path, Duration: 1, Streams: []ff.Stream{{Type: "video", Width: w, Height: h}}}
}

func TestFilterPlan(t *testing.T) {
	for _, c := range []struct {
		name             string
		in               *ff.Info
		look, effect     string
		wantVF, wantFile string
	}{
		{"look", clip("a.mp4", 640, 360), "bw", "none", "hue=s=0", "a-bw.mp4"},
		{"effect", clip("a.mkv", 640, 360), "none", "blur", "gblur=sigma=10", "a-blur.mkv"},
		{"both", clip("a.mp4", 640, 360), "bw", "blur", "hue=s=0,gblur=sigma=10", "a-bw-blur.mp4"},
		{"webm becomes mp4", clip("a.webm", 640, 360), "bw", "none", "hue=s=0", "a-bw.mp4"},
		{"odd size", clip("a.gif", 641, 361), "bw", "none", "hue=s=0,crop=trunc(iw/2)*2:trunc(ih/2)*2", "a-bw.mp4"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, err := filterOp.Build([]*ff.Info{c.in}, Values{"look": c.look, "effect": c.effect, "strength": "medium"})
			if err != nil {
				t.Fatal(err)
			}
			if p.Args[3] != c.wantVF || p.Output != c.wantFile {
				t.Errorf("got %q → %q, want %q → %q", p.Args[3], p.Output, c.wantVF, c.wantFile)
			}
		})
	}
	if _, err := filterOp.Build([]*ff.Info{clip("a.mp4", 640, 360)}, filterOp.Defaults()); err == nil {
		t.Error("expected an error when nothing is picked")
	}
}

// TestFilterRuns encodes a tiny odd-sized clip through every look and effect.
func TestFilterRuns(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	path := filepath.Join(dir, "in.mkv")
	if err := ff.Run(ctx, []string{"-f", "lavfi", "-i", "testsrc2=size=161x121:rate=10", "-f", "lavfi", "-i", "sine",
		"-t", "0.5", "-c:v", "ffv1", "-c:a", "aac", path}, 0.5, nil); err != nil {
		t.Skip("ffmpeg unavailable:", err)
	}
	src, err := ff.Probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	run := func(look, effect, strength string) {
		t.Run(strings.Join([]string{look, effect, strength}, "-"), func(t *testing.T) {
			p, err := filterOp.Build([]*ff.Info{src}, Values{"look": look, "effect": effect, "strength": strength})
			if err != nil {
				t.Fatal(err)
			}
			if err := ff.Run(ctx, p.Args, p.Total, nil); err != nil {
				t.Fatal(err)
			}
			if out, err := ff.Probe(ctx, p.Output); err != nil || out.Video() == nil || out.Audio() == nil {
				t.Fatalf("bad output: %v", err)
			}
		})
	}
	for _, l := range filterOp.Fields[0].Options[1:] {
		run(l, "none", "medium")
	}
	for _, e := range filterOp.Fields[1].Options[1:] {
		for _, s := range filterOp.Fields[2].Options {
			run("none", e, s)
		}
	}
}
