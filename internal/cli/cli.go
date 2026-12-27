package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"

	"github.com/Szmelc-INC/DemoMaker/internal/cast"
	"github.com/Szmelc-INC/DemoMaker/internal/engine"
	"github.com/Szmelc-INC/DemoMaker/internal/gallery"
	"github.com/Szmelc-INC/DemoMaker/internal/render"
	"github.com/Szmelc-INC/DemoMaker/internal/tape"
	"github.com/Szmelc-INC/DemoMaker/internal/themes"
	"github.com/Szmelc-INC/DemoMaker/internal/tui"
)

var (
	styleBrand  = lipgloss.NewStyle().Foreground(lipgloss.Color("#5eead4")).Bold(true)
	styleGroup  = lipgloss.NewStyle().Foreground(lipgloss.Color("#cba6f7")).Bold(true)
	styleCmd    = lipgloss.NewStyle().Foreground(lipgloss.Color("#e6eaf6")).Bold(true)
	styleMuted  = lipgloss.NewStyle().Foreground(lipgloss.Color("#6c7086"))
	styleOK     = lipgloss.NewStyle().Foreground(lipgloss.Color("#a6e3a1")).Bold(true)
	styleWarn   = lipgloss.NewStyle().Foreground(lipgloss.Color("#f9e2af")).Bold(true)
	styleErr    = lipgloss.NewStyle().Foreground(lipgloss.Color("#f38ba8")).Bold(true)
)

func isTerminal() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func defaultTapesDir() string {
	if d := os.Getenv("DEMOMAKER_TAPES"); d != "" {
		return d
	}
	if _, err := os.Stat("tapes"); err == nil {
		return "tapes"
	}
	if exe, err := os.Executable(); err == nil {
		cand := filepath.Join(filepath.Dir(exe), "tapes")
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return "tapes"
}

func defaultOutDir() string {
	if d := os.Getenv("DEMOMAKER_OUT"); d != "" {
		return d
	}
	return "demos"
}

type recordFlags struct {
	theme      string
	pace       string
	cols       int
	rows       int
	chrome     string
	castFormat string
	speed      float64
	typoRate   float64
	setTypo    bool
	noShots    bool
	gif        bool
	noGIF      bool
	webm       bool
	noWebM     bool
	mp4        bool
	quiet      bool
}

func (f *recordFlags) bind(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.theme, "theme", "", "Override color theme")
	cmd.Flags().StringVar(&f.pace, "pace", "", "Override pacing preset (turbo|fast|normal|cinematic|slow)")
	cmd.Flags().IntVar(&f.cols, "cols", 0, "Override terminal columns")
	cmd.Flags().IntVar(&f.rows, "rows", 0, "Override terminal rows")
	cmd.Flags().StringVar(&f.chrome, "chrome", "", "Window frame style (macos|minimal|none)")
	cmd.Flags().StringVar(&f.castFormat, "cast-format", "", "asciinema format (asciicast-v3|asciicast-v2)")
	cmd.Flags().Float64Var(&f.speed, "speed", 1.0, "Playback pacing multiplier (>1 faster)")
	cmd.Flags().Float64Var(&f.typoRate, "typo-rate", -1, "Simulated typo+backspace rate (e.g. 0.015)")
	cmd.Flags().BoolVar(&f.noShots, "no-shots", false, "Skip PNG screenshot rendering")
	cmd.Flags().BoolVar(&f.gif, "gif", false, "Force GIF export")
	cmd.Flags().BoolVar(&f.noGIF, "no-gif", false, "Skip GIF export")
	cmd.Flags().BoolVar(&f.webm, "webm", false, "Force WebM export")
	cmd.Flags().BoolVar(&f.noWebM, "no-webm", false, "Skip WebM export")
	cmd.Flags().BoolVar(&f.mp4, "mp4", false, "Also export MP4 via ffmpeg")
	cmd.Flags().BoolVarP(&f.quiet, "quiet", "q", false, "Less output")
}

func (f *recordFlags) apply(t *tape.Tape) engine.Options {
	if f.theme != "" {
		t.Theme = f.theme
	}
	if f.pace != "" {
		t.Human.Pace = f.pace
		if p, ok := tape.Presets[strings.ToLower(f.pace)]; ok {
			t.Human.TypeMin = p.TypeMin
			t.Human.TypeMax = p.TypeMax
			t.Human.KeyGap = p.KeyGap
		}
	}
	if f.cols > 0 {
		t.Cols = f.cols
	}
	if f.rows > 0 {
		t.Rows = f.rows
	}
	if f.chrome != "" {
		t.Style.Chrome = f.chrome
	}
	if f.castFormat != "" {
		t.CastFormat = f.castFormat
	}
	if f.typoRate >= 0 {
		t.Human.TypoRate = f.typoRate
	}
	opts := engine.Options{
		SpeedMult: f.speed,
		SkipShots: f.noShots,
	}
	if f.noGIF {
		opts.ForceGIF = tape.BoolPtr(false)
	} else if f.gif {
		opts.ForceGIF = tape.BoolPtr(true)
	}
	if f.noWebM {
		opts.ForceWebM = tape.BoolPtr(false)
	} else if f.webm {
		opts.ForceWebM = tape.BoolPtr(true)
	}
	if f.mp4 {
		opts.ForceMP4 = tape.BoolPtr(true)
	}
	if !f.quiet {
		opts.OnEvent = func(ev engine.Event) {
			switch ev.Kind {
			case "start":
				fmt.Println(styleBrand.Render("==> ") + ev.Message)
			case "shot":
				fmt.Println("  " + styleOK.Render("[shot]") + " " + ev.Message)
			case "cast":
				fmt.Println("  " + styleGroup.Render("[cast]") + " " + ev.Message)
			case "export":
				fmt.Println("  " + styleMuted.Render("[exp] ") + " " + ev.Message)
			case "warn":
				fmt.Println("  " + styleWarn.Render("[warn]") + " " + ev.Message)
			case "error":
				fmt.Fprintln(os.Stderr, "  "+styleErr.Render("[err] ")+" "+ev.Message)
			}
		}
	}
	return opts
}

func resolveTapePath(arg, tapesDir string) (string, error) {
	if _, err := os.Stat(arg); err == nil {
		return arg, nil
	}
	cand := filepath.Join(tapesDir, arg+".toml")
	if _, err := os.Stat(cand); err == nil {
		return cand, nil
	}
	matches, _ := filepath.Glob(filepath.Join(tapesDir, "*"+arg+"*.toml"))
	if len(matches) > 0 {
		return matches[0], nil
	}
	return "", fmt.Errorf("tape not found: %s", arg)
}

func printStyledHelp(cmd *cobra.Command) {
	fmt.Println(styleBrand.Render("▓▒░ DemoMaker v"+tui.Version) + " — automated human-paced CLI/TUI demo engine")
	fmt.Println(styleMuted.Render("Run without arguments on a terminal to open the interactive TUI."))
	fmt.Println()
	fmt.Println(" " + styleGroup.Render("Usage"))
	fmt.Println("  demomaker [flags]")
	fmt.Println("  demomaker <command>")
	fmt.Println()
	section := func(name string, items [][2]string) {
		fmt.Println(" " + styleGroup.Render(name))
		for _, it := range items {
			fmt.Printf("  %s  %s\n", styleCmd.Render(fmt.Sprintf("%-12s", it[0])), it[1])
		}
		fmt.Println()
	}
	section("Record", [][2]string{
		{"tui", "Open the interactive TUI dashboard (default on a TTY)"},
		{"record", "Record a single TOML/JSON demo tape (alias: rec)"},
		{"suite", "Record all tapes in tapes/ and build master gallery (alias: all)"},
		{"quick", "Instant zero-config demo from CLI commands (alias: run)"},
	})
	section("Render & Export", [][2]string{
		{"shot", "Render a pretty PNG from an ANSI file or stdin (alias: render)"},
		{"export", "Export an existing .cast file to GIF / WebM / MP4"},
		{"gallery", "Rebuild index.html and README.md from recorded demos"},
	})
	section("Author", [][2]string{
		{"new", "Scaffold a new TOML demo tape"},
		{"list", "List available tapes with status and estimated duration (alias: ls)"},
		{"validate", "Validate one or all tape files"},
	})
	section("System", [][2]string{
		{"check", "Audit recorders, fonts, and target apps (alias: doctor)"},
		{"themes", "List built-in terminal & backdrop themes"},
		{"version", "Print DemoMaker version"},
	})
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// Execute builds and runs the cobra CLI.
func Execute() error {
	root := &cobra.Command{
		Use:           "demomaker",
		Short:         "Automated human-paced CLI/TUI demo recorder & visualizer",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if isTerminal() {
				return tui.Run(tui.Config{TapesDir: defaultTapesDir(), OutDir: defaultOutDir()})
			}
			printStyledHelp(cmd)
			return nil
		},
	}
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		if cmd == root {
			printStyledHelp(cmd)
			return
		}
		fmt.Printf("%s\n\nUsage:\n  %s\n", cmd.Short, cmd.UseLine())
		if cmd.HasAvailableFlags() {
			fmt.Printf("\nFlags:\n%s", cmd.Flags().FlagUsages())
		}
	})

	// tui
	var tuiTapes, tuiOut string
	cmdTUI := &cobra.Command{
		Use:   "tui",
		Short: "Open the interactive DemoMaker TUI",
		RunE: func(cmd *cobra.Command, args []string) error {
			return tui.Run(tui.Config{TapesDir: tuiTapes, OutDir: tuiOut})
		},
	}
	cmdTUI.Flags().StringVar(&tuiTapes, "tapes-dir", defaultTapesDir(), "Tapes directory")
	cmdTUI.Flags().StringVarP(&tuiOut, "out", "o", defaultOutDir(), "Output directory")

	// record
	var recFlags recordFlags
	var recOut, recTapes string
	cmdRec := &cobra.Command{
		Use:     "record <tape>",
		Aliases: []string{"rec"},
		Short:   "Record a single TOML/JSON demo tape",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := resolveTapePath(args[0], recTapes)
			if err != nil {
				return err
			}
			t, err := tape.Load(p)
			if err != nil {
				return err
			}
			opts := recFlags.apply(t)
			if recOut != "" {
				opts.OutDir = recOut
			} else {
				opts.OutDir = filepath.Join(defaultOutDir(), t.Name)
			}
			ctx, cancel := signalContext()
			defer cancel()
			m, err := engine.Run(ctx, t, opts)
			if err != nil {
				return err
			}
			_, _, _ = gallery.Build(opts.OutDir)
			if !recFlags.quiet {
				fmt.Printf("%s %s (%.1fs, %d shots)\n", styleOK.Render("==> Done:"), opts.OutDir, m.Duration, len(m.Shots))
			}
			return nil
		},
	}
	recFlags.bind(cmdRec)
	cmdRec.Flags().StringVarP(&recOut, "out", "o", "", "Output directory")
	cmdRec.Flags().StringVar(&recTapes, "tapes-dir", defaultTapesDir(), "Tapes directory")

	// suite
	var suiteFlags recordFlags
	var suiteTapes, suiteOut string
	var suiteOnly []string
	var suiteForce, suiteCont bool
	cmdSuite := &cobra.Command{
		Use:     "suite",
		Aliases: []string{"all"},
		Short:   "Record all tapes in a directory and build master gallery",
		RunE: func(cmd *cobra.Command, args []string) error {
			tapes, err := tape.ListDir(suiteTapes)
			if err != nil {
				return err
			}
			if len(suiteOnly) > 0 {
				var filtered []*tape.Tape
				for _, t := range tapes {
					for _, w := range suiteOnly {
						if strings.Contains(strings.ToLower(t.Name), strings.ToLower(w)) ||
							strings.Contains(strings.ToLower(filepath.Base(t.Path)), strings.ToLower(w)) {
							filtered = append(filtered, t)
							break
						}
					}
				}
				tapes = filtered
			}
			if len(tapes) == 0 {
				return fmt.Errorf("no matching tapes found in %s", suiteTapes)
			}
			ctx, cancel := signalContext()
			defer cancel()
			okCount := 0
			for _, t := range tapes {
				miss := t.MissingDeps()
				if len(miss) > 0 && !suiteForce {
					fmt.Printf("%s Skipping '%s' (missing: %s)\n", styleWarn.Render("==>"), t.Name, strings.Join(miss, ", "))
					continue
				}
				opts := suiteFlags.apply(t)
				opts.OutDir = filepath.Join(suiteOut, t.Name)
				if _, err := engine.Run(ctx, t, opts); err != nil {
					fmt.Fprintf(os.Stderr, "%s '%s' failed: %v\n", styleErr.Render("[err]"), t.Name, err)
					if !suiteCont {
						return err
					}
					continue
				}
				okCount++
			}
			idx, _, err := gallery.Build(suiteOut)
			if err != nil {
				return err
			}
			fmt.Printf("\n%s Suite finished: %d demo(s)\n    index.html: %s\n    README.md:  %s\n",
				styleOK.Render("==>"), okCount, idx, filepath.Join(suiteOut, "README.md"))
			return nil
		},
	}
	suiteFlags.bind(cmdSuite)
	cmdSuite.Flags().StringVar(&suiteTapes, "tapes-dir", defaultTapesDir(), "Tapes directory")
	cmdSuite.Flags().StringVarP(&suiteOut, "out", "o", defaultOutDir(), "Output root directory")
	cmdSuite.Flags().StringSliceVar(&suiteOnly, "only", nil, "Filter tapes by name substring (comma-separated or repeated)")
	cmdSuite.Flags().BoolVar(&suiteForce, "force", false, "Run even if required binaries are missing")
	cmdSuite.Flags().BoolVar(&suiteCont, "continue-on-error", false, "Continue if one tape fails")

	// quick
	var qFlags recordFlags
	var qName, qTitle, qOut string
	var qHold float64
	var qClear bool
	cmdQuick := &cobra.Command{
		Use:     "quick <cmd> [cmd...]",
		Aliases: []string{"run"},
		Short:   "Instant zero-config demo from CLI commands",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := qName
			if name == "" {
				parts := strings.Fields(args[0])
				name = parts[0]
			}
			name = tape.Slugify(name)
			var steps []tape.Step
			for i, c := range args {
				lbl := c
				if len(lbl) > 28 {
					lbl = lbl[:28]
				}
				steps = append(steps, tape.Step{
					Cmd:     c,
					Settle:  0.35,
					Hold:    qHold,
					Shot:    tape.Slugify(fmt.Sprintf("%d-%s", i+1, lbl)),
					Caption: c,
				})
				if i < len(args)-1 && qClear {
					steps = append(steps, tape.Step{Clear: true})
				}
			}
			t := &tape.Tape{
				Name:        name,
				Title:       qTitle,
				Description: strings.Join(args, " ; "),
				Cols:        110,
				Rows:        30,
				Theme:       "catppuccin-mocha",
				Steps:       steps,
			}
			t.ApplyDefaults(name)
			opts := qFlags.apply(t)
			if qOut != "" {
				opts.OutDir = qOut
			} else {
				opts.OutDir = filepath.Join(defaultOutDir(), name)
			}
			ctx, cancel := signalContext()
			defer cancel()
			if _, err := engine.Run(ctx, t, opts); err != nil {
				return err
			}
			_, _, _ = gallery.Build(opts.OutDir)
			fmt.Printf("%s Quick demo saved to %s\n", styleOK.Render("==>"), opts.OutDir)
			return nil
		},
	}
	qFlags.bind(cmdQuick)
	cmdQuick.Flags().StringVarP(&qName, "name", "n", "", "Demo name")
	cmdQuick.Flags().StringVar(&qTitle, "title", "", "Window title")
	cmdQuick.Flags().StringVarP(&qOut, "out", "o", "", "Output directory")
	cmdQuick.Flags().Float64Var(&qHold, "hold", 2.2, "Comprehension hold after each command (seconds)")
	cmdQuick.Flags().BoolVar(&qClear, "clear-between", false, "Clear screen between commands")

	// shot
	st := render.DefaultStyle()
	var shotOut string
	var shotCols, shotRows int
	var shotNoShadow bool
	cmdShot := &cobra.Command{
		Use:     "shot [input]",
		Aliases: []string{"render"},
		Short:   "Render a pretty PNG screenshot from an ANSI file or stdin",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var raw []byte
			var err error
			if len(args) == 0 || args[0] == "-" {
				raw, err = io.ReadAll(os.Stdin)
			} else {
				raw, err = os.ReadFile(args[0])
			}
			if err != nil {
				return err
			}
			st.Shadow = !shotNoShadow
			if err := render.RenderANSI(string(raw), shotOut, shotCols, shotRows, st); err != nil {
				return err
			}
			fmt.Printf("Saved screenshot: %s\n", shotOut)
			return nil
		},
	}
	cmdShot.Flags().StringVarP(&shotOut, "output", "o", "", "Output PNG path")
	_ = cmdShot.MarkFlagRequired("output")
	cmdShot.Flags().IntVar(&shotCols, "cols", 114, "Terminal columns")
	cmdShot.Flags().IntVar(&shotRows, "rows", 32, "Terminal rows")
	cmdShot.Flags().StringVar(&st.Theme, "theme", "catppuccin-mocha", "Color theme")
	cmdShot.Flags().IntVar(&st.FontSize, "font-size", 15, "Font size in px")
	cmdShot.Flags().Float64Var(&st.LineHeight, "line-height", 1.32, "Line height multiplier")
	cmdShot.Flags().StringVar(&st.Chrome, "chrome", "macos", "Window chrome (macos|minimal|none)")
	cmdShot.Flags().BoolVar(&shotNoShadow, "no-shadow", false, "Disable drop shadow")
	cmdShot.Flags().BoolVar(&st.Transparent, "transparent", false, "Transparent backdrop")
	cmdShot.Flags().BoolVar(&st.TrimBlank, "trim", false, "Trim trailing blank rows/cols")
	cmdShot.Flags().StringVar(&st.Title, "title", "", "Window title")
	cmdShot.Flags().StringVar(&st.Badge, "badge", "", "Right header badge")
	cmdShot.Flags().StringVar(&st.Caption, "caption", "", "Footer caption")
	cmdShot.Flags().StringVar(&st.Watermark, "watermark", "", "Corner watermark")

	// export
	var expGIF, expTheme string
	var expSpeed, expIdle float64
	var expFPS, expFont int
	var expWebM, expMP4 bool
	cmdExport := &cobra.Command{
		Use:   "export <cast>",
		Short: "Export an existing .cast file to GIF/WebM/MP4",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			castP := args[0]
			gifP := expGIF
			if gifP == "" {
				gifP = strings.TrimSuffix(castP, filepath.Ext(castP)) + ".gif"
			}
			if err := cast.ExportGIF(castP, gifP, cast.ExportOptions{
				Theme: expTheme, Speed: expSpeed, FPS: expFPS, FontSize: expFont, IdleLimit: expIdle,
			}); err != nil {
				return err
			}
			fmt.Println("Saved GIF:", gifP)
			if expWebM {
				w := strings.TrimSuffix(castP, filepath.Ext(castP)) + ".webm"
				if err := cast.ExportVideo(gifP, w, "webm"); err == nil {
					fmt.Println("Saved WebM:", w)
				}
			}
			if expMP4 {
				m := strings.TrimSuffix(castP, filepath.Ext(castP)) + ".mp4"
				if err := cast.ExportVideo(gifP, m, "mp4"); err == nil {
					fmt.Println("Saved MP4:", m)
				}
			}
			return nil
		},
	}
	cmdExport.Flags().StringVar(&expGIF, "gif", "", "Output GIF path")
	cmdExport.Flags().StringVar(&expTheme, "theme", "catppuccin-mocha", "Theme")
	cmdExport.Flags().Float64Var(&expSpeed, "speed", 1.0, "Playback speed")
	cmdExport.Flags().IntVar(&expFPS, "fps", 24, "FPS cap")
	cmdExport.Flags().IntVar(&expFont, "font-size", 15, "Font size")
	cmdExport.Flags().Float64Var(&expIdle, "idle", 3.5, "Idle time limit")
	cmdExport.Flags().BoolVar(&expWebM, "webm", false, "Also convert to WebM")
	cmdExport.Flags().BoolVar(&expMP4, "mp4", false, "Also convert to MP4")

	// gallery
	cmdGallery := &cobra.Command{
		Use:   "gallery [dir]",
		Short: "Rebuild index.html and README.md from recorded demos",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := defaultOutDir()
			if len(args) > 0 {
				dir = args[0]
			}
			out, n, err := gallery.Build(dir)
			if err != nil {
				return err
			}
			fmt.Printf("Built gallery (%d demos): %s\n", n, out)
			return nil
		},
	}

	// new
	var newTitle, newOut string
	var newForce bool
	cmdNew := &cobra.Command{
		Use:   "new <name>",
		Short: "Scaffold a new TOML demo tape",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := tape.Slugify(args[0])
			out := newOut
			if out == "" {
				out = filepath.Join(defaultTapesDir(), name+".toml")
			}
			if _, err := os.Stat(out); err == nil && !newForce {
				return fmt.Errorf("file exists: %s (use --force)", out)
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(out, []byte(tape.Template(name, newTitle)), 0o644); err != nil {
				return err
			}
			fmt.Println("Created tape:", out)
			return nil
		},
	}
	cmdNew.Flags().StringVar(&newTitle, "title", "", "Display title")
	cmdNew.Flags().StringVarP(&newOut, "out", "o", "", "Output TOML path")
	cmdNew.Flags().BoolVar(&newForce, "force", false, "Overwrite existing file")

	// list
	var lsDir string
	cmdList := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List available demo tapes",
		RunE: func(cmd *cobra.Command, args []string) error {
			tapes, err := tape.ListDir(lsDir)
			if err != nil {
				return err
			}
			for _, t := range tapes {
				miss := t.MissingDeps()
				stRaw := "ready"
				stTxt := styleOK.Render(fmt.Sprintf("%-10s", stRaw))
				if len(miss) > 0 {
					stRaw = "missing:" + strings.Join(miss, ",")
					stTxt = styleWarn.Render(fmt.Sprintf("%-10s", stRaw))
				}
				fmt.Printf("  %-22s %s %3dx%-2d  pace=%-9s  ~%3.0fs  %2d shots  — %s\n",
					filepath.Base(t.Path), stTxt, t.Cols, t.Rows, t.Human.Pace, t.EstimateDuration(), t.ShotCount(), t.Title)
			}
			return nil
		},
	}
	cmdList.Flags().StringVar(&lsDir, "tapes-dir", defaultTapesDir(), "Tapes directory")

	// validate
	var valDir string
	cmdVal := &cobra.Command{
		Use:   "validate [tape]",
		Short: "Validate one or all tape files",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var list []*tape.Tape
			if len(args) > 0 {
				t, err := tape.Load(args[0])
				if err != nil {
					return err
				}
				list = []*tape.Tape{t}
			} else {
				var err error
				list, err = tape.ListDir(valDir)
				if err != nil {
					return err
				}
			}
			failed := 0
			for _, t := range list {
				errs := t.Validate()
				if len(errs) == 0 {
					fmt.Printf("  %s %s (%d steps, %d shots, ~%.0fs)\n", styleOK.Render("[OK ]"), filepath.Base(t.Path), len(t.Steps), t.ShotCount(), t.EstimateDuration())
				} else {
					failed++
					fmt.Printf("  %s %s: %s\n", styleErr.Render("[ERR]"), filepath.Base(t.Path), strings.Join(errs, "; "))
				}
			}
			if failed > 0 {
				return fmt.Errorf("%d invalid tape(s)", failed)
			}
			return nil
		},
	}
	cmdVal.Flags().StringVar(&valDir, "tapes-dir", defaultTapesDir(), "Tapes directory")

	// check
	cmdCheck := &cobra.Command{
		Use:     "check",
		Aliases: []string{"doctor"},
		Short:   "Audit installed recorders, fonts, and target apps",
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println(styleGroup.Render("=== Core tools ==="))
			missCore := 0
			for _, b := range []string{"asciinema", "tmux", "agg", "ffmpeg", "zsh"} {
				p, err := exec.LookPath(b)
				if err == nil {
					fmt.Printf("  %s %-12s %s\n", styleOK.Render("[OK  ]"), b, p)
				} else {
					if b == "asciinema" || b == "tmux" {
						missCore++
					}
					fmt.Printf("  %s %-12s\n", styleWarn.Render("[MISS]"), b)
				}
			}
			fmt.Println("\n" + styleGroup.Render("=== Target CLI/TUI apps ==="))
			for _, a := range []string{"szmelc", "pipefire", "hyperspace", "agentic", "tesserae", "ultui", "msh", "silkrouter", "termo", "szajs-code", "szmelc-code"} {
				p, err := exec.LookPath(a)
				if err == nil {
					fmt.Printf("  %s %-14s %s\n", styleOK.Render("[OK  ]"), a, p)
				} else {
					fmt.Printf("  %s %-14s\n", styleMuted.Render("[MISS]"), a)
				}
			}
			fmt.Printf("\n%s (%d): %s\n", styleGroup.Render("Themes"), len(themes.Names()), strings.Join(themes.Names(), ", "))
			if missCore > 0 {
				return fmt.Errorf("missing %d required core tool(s)", missCore)
			}
			return nil
		},
	}

	cmdThemes := &cobra.Command{
		Use:   "themes",
		Short: "List built-in themes",
		Run: func(cmd *cobra.Command, args []string) {
			for _, n := range themes.Names() {
				fmt.Println(n)
			}
		},
	}

	cmdVer := &cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("demomaker " + tui.Version)
		},
	}

	root.AddCommand(cmdTUI, cmdRec, cmdSuite, cmdQuick, cmdShot, cmdExport, cmdGallery, cmdNew, cmdList, cmdVal, cmdCheck, cmdThemes, cmdVer)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, styleErr.Render("error:")+" "+err.Error())
		return err
	}
	return nil
}
