package ops

import (
	"fmt"
	"strings"

	"github.com/saral-gupta7/cue/internal/ff"
)

var looks = map[string]string{
	"none":    "",
	"bw":      "hue=s=0",
	"sepia":   "colorchannelmixer=.393:.769:.189:0:.349:.686:.168:0:.272:.534:.131",
	"warm":    "colortemperature=temperature=4800",
	"cool":    "colortemperature=temperature=8500",
	"vintage": "curves=preset=vintage",
	"vivid":   "eq=contrast=1.08:saturation=1.4",
}

var effects = map[string]map[string]string{
	"none":     {"light": "", "medium": "", "strong": ""},
	"blur":     {"light": "gblur=sigma=4", "medium": "gblur=sigma=10", "strong": "gblur=sigma=20"},
	"sharpen":  {"light": "unsharp=5:5:0.6", "medium": "unsharp=5:5:1", "strong": "unsharp=5:5:1.6"},
	"denoise":  {"light": "hqdn3d=2", "medium": "hqdn3d=4", "strong": "hqdn3d=8"},
	"grain":    {"light": "noise=alls=8:allf=t+u", "medium": "noise=alls=16:allf=t+u", "strong": "noise=alls=28:allf=t+u"},
	"vignette": {"light": "vignette=angle=PI/6", "medium": "vignette=angle=PI/5", "strong": "vignette=angle=PI/4"},
}

var filterOp = &Op{
	Name: "filter", Desc: "colour looks and effects · bw vintage blur …",
	Fields: []Field{
		{Key: "look", Label: "look", Kind: Choice, Options: []string{"none", "bw", "sepia", "warm", "cool", "vintage", "vivid"}, Default: "none",
			Hint: "the colour treatment"},
		{Key: "effect", Label: "effect", Kind: Choice, Options: []string{"none", "blur", "sharpen", "denoise", "grain", "vignette"}, Default: "none",
			Hint: "goes on top of the look"},
		{Key: "strength", Label: "strength", Kind: Choice, Options: []string{"light", "medium", "strong"}, Default: "medium",
			Hint: "how much of the effect", Show: func(v Values) bool { return v["effect"] != "none" }},
		OutputField,
	},
	Build: func(in []*ff.Info, v Values) (*Plan, error) {
		src := in[0]
		if err := needVideo(src, "filter"); err != nil {
			return nil, err
		}
		look, ok := looks[v["look"]]
		if !ok {
			return nil, fmt.Errorf("unknown look %q", v["look"])
		}
		effect, ok := effects[v["effect"]][v["strength"]]
		if !ok {
			return nil, fmt.Errorf("unknown effect %q at strength %q", v["effect"], v["strength"])
		}
		var chain, names []string
		if look != "" {
			chain, names = append(chain, look), append(names, v["look"])
		}
		if effect != "" {
			chain, names = append(chain, effect), append(names, v["effect"])
		}
		if len(chain) == 0 {
			return nil, fmt.Errorf("pick a look or an effect")
		}
		// yuv420p can't hold odd dimensions, which gifs and screen recordings often have
		if vs := src.Video(); vs.Width%2 != 0 || vs.Height%2 != 0 {
			chain = append(chain, "crop=trunc(iw/2)*2:trunc(ih/2)*2")
		}
		ext, audio := extOf(src), []string{"-c:a", "copy"}
		switch ext {
		case "mp4", "mov", "m4v", "mkv":
		default:
			ext, audio = "mp4", aac(192)
		}
		out := outPath(v, src, strings.Join(names, "-"), ext)
		args := append([]string{"-i", src.Path, "-vf", strings.Join(chain, ",")}, h264(18)...)
		args = append(append(append(args, audio...), faststart(out)...), out)
		return &Plan{Args: args, Output: out, Total: src.Duration}, nil
	},
}
