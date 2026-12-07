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

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/saral-gupta7/cue/internal/ff"
	"github.com/saral-gupta7/cue/internal/ops"
	"github.com/saral-gupta7/cue/internal/timecode"
	"github.com/saral-gupta7/cue/internal/tui"
)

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
