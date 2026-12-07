package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/ops"
	"github.com/saral-gupta7/cue/internal/tui"
)

var (
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFB547"))
	muted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#9B978E"))
	faint  = lipgloss.NewStyle().Foreground(lipgloss.Color("#5B5851"))
	bold   = lipgloss.NewStyle().Bold(true)
	okS    = lipgloss.NewStyle().Foreground(lipgloss.Color("#9BD88A"))
	errS   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF7A6B"))
)

func NewRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "cue [files…]",
		Short: "ffmpeg, minus the man page.",
		Long: "cue is a calm terminal UI for ffmpeg: convert, compress, trim, gif, resize,\n" +
			"merge and more. Run it bare for the interactive UI, or use a subcommand to script it.",
		Example: "  cue                          # open the UI\n" +
			"  cue clip.mov                 # open the UI with a file ready\n" +
			"  cue compress clip.mov --size 25\n" +
			"  cue trim talk.mp4 --start 1:10 --end 2:45\n" +
			"  cue gif clip.mp4 --start 3 --length 4 --width 640",
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := needFFmpeg(); err != nil {
				return err
			}
			return tui.Run(cmd.Context(), tui.Options{Files: args, Version: version})
		},
	}
	root.AddGroup(&cobra.Group{ID: "ops", Title: "Operations"}, &cobra.Group{ID: "misc", Title: "More"})
	for _, op := range ops.All {
		root.AddCommand(opCommand(op))
	}
	root.AddCommand(doctorCmd())
	return root
}

func needFFmpeg() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return errors.New("cue needs ffmpeg: brew install ffmpeg  (or see https://ffmpeg.org/download.html)")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return errors.New("cue needs ffprobe, which ships with ffmpeg")
	}
	return nil
}

func interactive() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

func doctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "doctor",
		Short:   "check ffmpeg and what your build supports",
		GroupID: "misc",
		RunE: func(cmd *cobra.Command, args []string) error {
			check := func(ok bool, name, note string) {
				mark := okS.Render("✓")
				if !ok {
					mark = errS.Render("✕")
				}
				fmt.Printf("  %s %-14s %s\n", mark, name, faint.Render(note))
			}
			fmt.Println(accent.Render("●") + bold.Render(" cue doctor") + "\n")
			v := ff.Version()
			check(v != "", "ffmpeg", map[bool]string{true: v, false: "missing · brew install ffmpeg"}[v != ""])
			_, err := exec.LookPath("ffprobe")
			check(err == nil, "ffprobe", "reads file details")
			if v == "" {
				return errors.New("ffmpeg is required")
			}
			fmt.Println()
			for _, e := range [][3]string{
				{"libx264", "h264 video", "convert, compress, trim, resize"},
				{"libx265", "h265 video", "compress --codec h265"},
				{"libvpx-vp9", "vp9 video", "convert --format webm"},
				{"libopus", "opus audio", "webm & opus"},
				{"libmp3lame", "mp3 audio", "mp3 output"},
			} {
				check(ff.HasEncoder(e[0]), e[1], e[2])
			}
			check(ff.HasFilter("subtitles"), "libass", "subtitles --mode burn (embed works without it)")
			return nil
		},
	}
}
