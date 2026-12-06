// Package cli wires cue's commands together.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/ops"
	"github.com/saral-gupta7/cue/internal/timecode"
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

// NewRoot builds the command tree.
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

func opCommand(op *ops.Op) *cobra.Command {
	use := op.Name + " <file>"
	if op.MinInputs > 1 {
		use = op.Name + " <file> <file> [file…]"
	}
	var dry, force bool
	vals := map[string]*string{}
	cmd := &cobra.Command{
		Use:     use,
		Short:   op.Desc,
		GroupID: "ops",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := needFFmpeg(); err != nil {
				return err
			}
			// No files, or no flags at all: hand over to the UI for this op.
			if len(args) == 0 {
				if !interactive() {
					return fmt.Errorf("give %s a file", op.Name)
				}
				return tui.Run(cmd.Context(), tui.Options{Op: op.Name})
			}
			if len(args) < max(1, op.MinInputs) {
				return fmt.Errorf("%s needs at least %d files", op.Name, op.MinInputs)
			}
			if op.MinInputs <= 1 && len(args) > 1 && !op.Inspect {
				// run the same op on each file
				for _, a := range args {
					if err := runOp(cmd.Context(), op, []string{a}, vals, dry, force); err != nil {
						return fmt.Errorf("%s: %w", a, err)
					}
				}
				return nil
			}
			return runOp(cmd.Context(), op, args, vals, dry, force)
		},
	}
	if op.Inspect {
		cmd.Short = "show what's inside a media file"
		cmd.Use = "info <file>"
		cmd.Flags().BoolVar(&dry, "json", false, "print raw ffprobe JSON")
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.New("give info a file")
			}
			if dry {
				c := exec.Command("ffprobe", "-v", "error", "-print_format", "json", "-show_format", "-show_streams", args[0])
				c.Stdout, c.Stderr = os.Stdout, os.Stderr
				return c.Run()
			}
			for _, a := range args {
				info, err := ff.Probe(cmd.Context(), a)
				if err != nil {
					return err
				}
				printInfo(info)
			}
			return nil
		}
		return cmd
	}
	for _, f := range op.Fields {
		v := new(string)
		vals[f.Key] = v
		usage := f.Label
		if len(f.Options) > 0 {
			usage += " (" + strings.Join(f.Options, " | ") + ")"
		}
		if f.Hint != "" {
			usage += ": " + f.Hint
		}
		if f.Key == "output" {
			cmd.Flags().StringVarP(v, "output", "o", "", "output path (default: next to the input, never overwrites)")
			continue
		}
		cmd.Flags().StringVar(v, f.Key, f.Default, usage)
	}
	cmd.Flags().BoolVarP(&dry, "dry-run", "n", false, "print the ffmpeg command instead of running it")
	cmd.Flags().BoolVarP(&force, "yes", "y", false, "overwrite the output if it exists")
	return cmd
}

func runOp(ctx context.Context, op *ops.Op, files []string, flags map[string]*string, dry, force bool) error {
	var inputs []*ff.Info
	for _, f := range files {
		info, err := ff.Probe(ctx, f)
		if err != nil {
			return err
		}
		inputs = append(inputs, info)
	}
	v := ops.Values{}
	for k, p := range flags {
		v[k] = *p
	}
	for _, f := range op.Fields {
		if f.Kind == ops.Choice && !f.Free && !contains(f.Options, v[f.Key]) && f.Visible(v) {
			return fmt.Errorf("--%s must be one of: %s", f.Key, strings.Join(f.Options, ", "))
		}
	}
	if op.Name == "subtitles" && v["file"] == "" {
		v["file"] = ops.SiblingSubs(files[0])
	}
	plan, err := op.Build(inputs, v)
	if err != nil {
		return err
	}
	if dry {
		fmt.Println(ff.Command(plan.Args))
		return nil
	}
	if _, err := os.Stat(plan.Output); err == nil && !force && v["output"] != "" {
		return fmt.Errorf("%s already exists (use -y to overwrite)", plan.Output)
	}
	if plan.MkDir {
		if err := os.MkdirAll(plan.Output, 0o755); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	tty := term.IsTerminal(os.Stderr.Fd())
	start := time.Now()
	label := op.Name + " " + filepath.Base(files[0])
	if len(files) > 1 {
		label = fmt.Sprintf("%s %d files", op.Name, len(files))
	}
	err = ff.Run(ctx, plan.Args, plan.Total, func(p ff.Progress) {
		if tty {
			fmt.Fprint(os.Stderr, "\r\033[K"+progressLine(label, p))
		}
	})
	if tty {
		fmt.Fprint(os.Stderr, "\r\033[K")
	}
	if err != nil {
		if !plan.MkDir {
			os.Remove(plan.Output)
		}
		if errors.Is(err, context.Canceled) {
			return errors.New("canceled")
		}
		return err
	}
	var in int64
	for _, i := range inputs {
		in += i.Size
	}
	out := plan.Output
	size := ""
	if st, err := os.Stat(out); err == nil && !st.IsDir() {
		size = faint.Render("  "+ff.HumanSize(in)+" → ") + bold.Render(ff.HumanSize(st.Size()))
	}
	fmt.Fprintln(os.Stderr, okS.Render("✓ ")+bold.Render(out)+size+faint.Render("  "+time.Since(start).Round(100*time.Millisecond).String()))
	return nil
}

func progressLine(label string, p ff.Progress) string {
	const w = 28
	line := accent.Render("● ") + truncate(label, 28) + "  "
	if p.Percent >= 0 {
		full := int(p.Percent * w)
		line += accent.Render(strings.Repeat("━", full)) + faint.Render(strings.Repeat("━", w-full)) + bold.Render(fmt.Sprintf(" %3.0f%%", p.Percent*100))
	}
	if p.Speed > 0 {
		line += muted.Render(fmt.Sprintf("  %.1f×", p.Speed))
	}
	if p.Speed > 0 && p.Total > p.Done {
		line += muted.Render("  eta " + timecode.Format((p.Total-p.Done)/p.Speed))
	}
	return line
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func contains(xs []string, x string) bool {
	for _, s := range xs {
		if s == x {
			return true
		}
	}
	return false
}

func printInfo(info *ff.Info) {
	for i, s := range info.Describe() {
		if i > 0 {
			fmt.Println()
		}
		fmt.Println(accent.Render(s.Title))
		for _, r := range s.Rows {
			fmt.Println("  " + faint.Render(fmt.Sprintf("%-12s", r[0])) + r[1])
		}
	}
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
