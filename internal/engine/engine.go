package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/Szmelc-INC/DemoMaker/internal/cast"
	"github.com/Szmelc-INC/DemoMaker/internal/render"
	"github.com/Szmelc-INC/DemoMaker/internal/tape"
)

// ShotMeta describes a captured screenshot and its companion files.
type ShotMeta struct {
	Index     int     `json:"index"`
	Label     string  `json:"label"`
	Caption   string  `json:"caption"`
	Timestamp float64 `json:"timestamp"`
	PNG       string  `json:"png,omitempty"`
	ANSI      string  `json:"ansi"`
	TXT       string  `json:"txt"`
}

// Manifest stores metadata and exported artifact paths for a recorded demo.
type Manifest struct {
	Name        string        `json:"name"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Cols        int           `json:"cols"`
	Rows        int           `json:"rows"`
	Theme       string        `json:"theme"`
	Duration    float64       `json:"duration"`
	Cast        string        `json:"cast"`
	GIF         string        `json:"gif,omitempty"`
	WebM        string        `json:"webm,omitempty"`
	MP4         string        `json:"mp4,omitempty"`
	Markers     []cast.Marker `json:"markers"`
	Shots       []ShotMeta    `json:"shots"`
	RecordedAt  string        `json:"recorded_at"`
}

// Event reports live recording progress to CLI or TUI callers.
type Event struct {
	Kind      string // start | step | shot | cast | export | done | error | warn
	StepIndex int
	StepTotal int
	Message   string
	Elapsed   time.Duration
}

// Options overrides recording behavior at runtime.
type Options struct {
	OutDir     string
	SpeedMult  float64
	SkipShots  bool
	ForceGIF   *bool
	ForceWebM  *bool
	ForceMP4   *bool
	OnEvent    func(Event)
}

var keyAliases = map[string]string{
	"esc":       "Escape",
	"escape":    "Escape",
	"enter":     "Enter",
	"ret":       "Enter",
	"return":    "Enter",
	"tab":       "Tab",
	"btab":      "BTab",
	"shift+tab": "BTab",
	"s-tab":     "BTab",
	"space":     "Space",
	"spc":       "Space",
	"bs":        "BSpace",
	"bspace":    "BSpace",
	"backspace": "BSpace",
	"del":       "DC",
	"delete":    "DC",
	"ins":       "IC",
	"insert":    "IC",
	"up":        "Up",
	"down":      "Down",
	"left":      "Left",
	"right":     "Right",
	"home":      "Home",
	"end":       "End",
	"pgup":      "PPage",
	"pageup":    "PPage",
	"pgdn":      "NPage",
	"pagedown":  "NPage",
	"f1":        "F1", "f2": "F2", "f3": "F3", "f4": "F4",
	"f5": "F5", "f6": "F6", "f7": "F7", "f8": "F8",
	"f9": "F9", "f10": "F10", "f11": "F11", "f12": "F12",
}

var neighborKeys = map[rune]rune{
	'a': 's', 's': 'a', 'd': 's', 'f': 'g', 'g': 'f', 'h': 'j', 'j': 'k',
	'k': 'l', 'l': 'k', 'e': 'r', 'r': 't', 't': 'r', 'i': 'o', 'o': 'p',
	'n': 'm', 'm': 'n', 'c': 'v', 'v': 'c', 'u': 'i',
}

func normalizeKey(key string) (string, bool) {
	k := strings.TrimSpace(key)
	low := strings.ToLower(k)
	if alias, ok := keyAliases[low]; ok {
		return alias, false
	}
	if strings.HasPrefix(low, "ctrl+") {
		return "C-" + strings.TrimPrefix(low, "ctrl+"), false
	}
	if strings.HasPrefix(low, "c-") && len(low) == 3 {
		return "C-" + low[2:], false
	}
	if strings.HasPrefix(low, "alt+") {
		return "M-" + strings.TrimPrefix(low, "alt+"), false
	}
	if strings.HasPrefix(low, "m-") && len(low) == 3 {
		return "M-" + low[2:], false
	}
	if len([]rune(k)) == 1 {
		return k, true
	}
	return k, false
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type runner struct {
	ctx        context.Context
	t          *tape.Tape
	opts       Options
	tmuxDir    string
	sock       string
	sess       string
	start      time.Time
	rng        *rand.Rand
	markers    []cast.Marker
	shots      []ShotMeta
	shotIdx    int
	speedMult  float64
}

func (r *runner) emit(kind string, stepIdx int, msg string) {
	if r.opts.OnEvent != nil {
		var el time.Duration
		if !r.start.IsZero() {
			el = time.Since(r.start)
		}
		r.opts.OnEvent(Event{
			Kind:      kind,
			StepIndex: stepIdx,
			StepTotal: len(r.t.Steps),
			Message:   msg,
			Elapsed:   el,
		})
	}
}

func (r *runner) env() []string {
	m := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	delete(m, "TMUX")
	m["TMUX_TMPDIR"] = r.tmuxDir
	m["NO_TMUX"] = "1"
	m["TERM"] = "xterm-256color"
	m["COLORTERM"] = "truecolor"
	m["PS1"] = r.t.Prompt
	m["PROMPT"] = r.t.Prompt
	if _, ok := m["LC_ALL"]; !ok {
		m["LC_ALL"] = "C.UTF-8"
	}
	for k, v := range r.t.Env {
		m[k] = v
	}
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}

func (r *runner) tmux(args ...string) (string, error) {
	full := append([]string{"-L", r.sock, "-f", "/dev/null"}, args...)
	cmd := exec.Command("tmux", full...)
	cmd.Env = r.env()
	out, err := cmd.Output()
	return string(out), err
}

func (r *runner) sleep(secs float64) error {
	if secs <= 0 {
		return nil
	}
	d := time.Duration(secs / r.speedMult * float64(time.Second))
	tm := time.NewTimer(d)
	defer tm.Stop()
	select {
	case <-r.ctx.Done():
		return r.ctx.Err()
	case <-tm.C:
		return nil
	}
}

func (r *runner) randFloat(lo, hi float64) float64 {
	if hi <= lo {
		return lo
	}
	return lo + r.rng.Float64()*(hi-lo)
}

func (r *runner) typeChar(ch string) {
	_, _ = r.tmux("send-keys", "-t", r.sess, "-l", "--", ch)
}

func (r *runner) sendKey(key string) {
	k, lit := normalizeKey(key)
	if lit {
		_, _ = r.tmux("send-keys", "-t", r.sess, "-l", "--", k)
	} else {
		_, _ = r.tmux("send-keys", "-t", r.sess, k)
	}
}

func (r *runner) typeText(text string, stepSpeed float64, typoOverride *float64) error {
	if stepSpeed <= 0 {
		stepSpeed = 1.0
	}
	tMin := r.t.Human.TypeMin / stepSpeed
	tMax := r.t.Human.TypeMax / stepSpeed
	typoRate := r.t.Human.TypoRate
	if typoOverride != nil {
		typoRate = *typoOverride
	}
	burst := r.t.BurstTyping()

	runes := []rune(text)
	runLen := 0
	for i, ch := range runes {
		if r.ctx.Err() != nil {
			return r.ctx.Err()
		}
		if typoRate > 0 {
			low := ch
			upper := false
			if ch >= 'A' && ch <= 'Z' {
				low = ch + 32
				upper = true
			}
			if wrong, ok := neighborKeys[low]; ok && r.rng.Float64() < typoRate {
				if upper {
					wrong -= 32
				}
				r.typeChar(string(wrong))
				if err := r.sleep(r.randFloat(0.08, 0.16)); err != nil {
					return err
				}
				r.sendKey("BSpace")
				if err := r.sleep(r.randFloat(0.05, 0.11)); err != nil {
					return err
				}
			}
		}

		r.typeChar(string(ch))
		d := r.randFloat(tMin, tMax)
		isSep := ch == ' ' || ch == '-' || ch == '/' || ch == '|' || ch == ':' || ch == ';' || ch == '='
		if isSep {
			runLen = 0
			d += r.randFloat(0.015, 0.042)
		} else {
			runLen++
			// Natural burst speed-up mid-word for crisp, confident typing
			if burst && runLen >= 3 {
				d *= 0.78
			}
			if i > 0 && runes[i-1] == ' ' {
				d += r.randFloat(0.008, 0.025)
			}
		}
		if err := r.sleep(d); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) capture(ansi bool) string {
	args := []string{"capture-pane", "-t", r.sess, "-p"}
	if ansi {
		args = append(args, "-e", "-N")
	}
	out, err := r.tmux(args...)
	if err != nil {
		return ""
	}
	return out
}

func (r *runner) waitFor(pattern string, timeout float64, isRegex bool) bool {
	if timeout <= 0 {
		timeout = 8.0
	}
	var rx *regexp.Regexp
	if isRegex {
		rx, _ = regexp.Compile(pattern)
	}
	deadline := time.Now().Add(time.Duration(timeout * float64(time.Second)))
	for time.Now().Before(deadline) {
		if r.ctx.Err() != nil {
			return false
		}
		txt := r.capture(false)
		if rx != nil {
			if rx.MatchString(txt) {
				return true
			}
		} else if strings.Contains(txt, pattern) {
			return true
		}
		time.Sleep(80 * time.Millisecond)
	}
	return false
}

func (r *runner) takeShot(stepIdx int, s tape.Step) error {
	r.shotIdx++
	slug := tape.Slugify(s.Shot)
	base := fmt.Sprintf("%02d_%s", r.shotIdx, slug)
	shotsDir := filepath.Join(r.opts.OutDir, "shots")
	if err := os.MkdirAll(shotsDir, 0o755); err != nil {
		return err
	}
	elapsed := time.Since(r.start).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	r.markers = append(r.markers, cast.Marker{Time: elapsed, Label: s.Shot})

	ansiData := r.capture(true)
	plainData := r.capture(false)
	ansiPath := filepath.Join(shotsDir, base+".ansi")
	txtPath := filepath.Join(shotsDir, base+".txt")
	pngPath := filepath.Join(shotsDir, base+".png")
	_ = os.WriteFile(ansiPath, []byte(ansiData), 0o644)
	_ = os.WriteFile(txtPath, []byte(plainData), 0o644)

	pngRel := ""
	if !r.opts.SkipShots {
		caption := s.Caption
		if caption == "" {
			caption = s.Shot
		}
		title := s.Title
		if title == "" {
			title = r.t.Title
		}
		badge := s.Badge
		if badge == "" {
			badge = fmt.Sprintf("%02d", r.shotIdx)
		}
		st := render.DefaultStyle()
		st.Theme = r.t.Theme
		st.FontSize = r.t.Style.FontSize
		st.LineHeight = r.t.Style.LineHeight
		st.Chrome = r.t.Style.Chrome
		st.Shadow = r.t.StyleShadow()
		st.TrimBlank = s.Trim
		st.Title = title
		st.Badge = badge
		st.Caption = caption
		st.Watermark = r.t.Style.Watermark
		if err := render.RenderANSI(ansiData, pngPath, r.t.Cols, r.t.Rows, st); err != nil {
			r.emit("warn", stepIdx, fmt.Sprintf("shot render failed: %v", err))
		} else {
			pngRel = filepath.Join("shots", base+".png")
			r.emit("shot", stepIdx, fmt.Sprintf("%s.png (%s)", base, s.Shot))
		}
	}

	capTxt := s.Caption
	if capTxt == "" {
		capTxt = s.Shot
	}
	r.shots = append(r.shots, ShotMeta{
		Index:     r.shotIdx,
		Label:     s.Shot,
		Caption:   capTxt,
		Timestamp: float64(int(elapsed*1000)) / 1000,
		PNG:       pngRel,
		ANSI:      filepath.Join("shots", base+".ansi"),
		TXT:       filepath.Join("shots", base+".txt"),
	})
	return nil
}

func stepSummary(s tape.Step) string {
	switch {
	case s.Cmd != "":
		return "cmd: " + s.Cmd
	case s.Type != "":
		return "type: " + s.Type
	case s.Exec != "":
		return "exec: " + s.Exec
	case len(s.Keys) > 0:
		return "keys: " + strings.Join(s.Keys, " ")
	case s.Key != "":
		if s.Repeat > 1 {
			return fmt.Sprintf("key: %s ×%d", s.Key, s.Repeat)
		}
		return "key: " + s.Key
	case s.Shot != "":
		return "shot: " + s.Shot
	case s.WaitFor != "":
		return "wait: " + s.WaitFor
	case s.Clear:
		return "clear"
	default:
		return "pause"
	}
}

// Run records the given tape and returns its generated Manifest.
func Run(ctx context.Context, t *tape.Tape, opts Options) (*Manifest, error) {
	if opts.OutDir == "" {
		opts.OutDir = filepath.Join("demos", t.Name)
	}
	if opts.SpeedMult <= 0 {
		opts.SpeedMult = 1.0
	}
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "demomaker-tmux-*")
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(tmpDir, 0o700)
	defer os.RemoveAll(tmpDir)

	r := &runner{
		ctx:       ctx,
		t:         t,
		opts:      opts,
		tmuxDir:   tmpDir,
		sock:      fmt.Sprintf("dm-%d-%d", os.Getpid(), time.Now().UnixNano()%10000),
		sess:      "demo",
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
		speedMult: opts.SpeedMult,
	}
	defer func() {
		_, _ = r.tmux("kill-server")
	}()

	cwd := t.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	} else if strings.HasPrefix(cwd, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			cwd = filepath.Join(h, cwd[2:])
		}
	}
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		cwd, _ = os.Getwd()
	}

	shellParts := []string{shellQuote(t.Shell)}
	for _, a := range t.ShellArgs {
		shellParts = append(shellParts, shellQuote(a))
	}
	shellCmd := strings.Join(shellParts, " ")

	r.emit("start", 0, fmt.Sprintf("Recording %s (%dx%d, theme=%s, pace=%s)", t.Name, t.Cols, t.Rows, t.Theme, t.Human.Pace))

	if _, err := r.tmux(
		"new-session", "-d",
		"-s", r.sess,
		"-x", fmt.Sprintf("%d", t.Cols),
		"-y", fmt.Sprintf("%d", t.Rows),
		"-c", cwd,
		"-e", "NO_TMUX=1",
		"-e", "TERM=xterm-256color",
		"-e", "COLORTERM=truecolor",
		"-e", "PROMPT="+t.Prompt,
		"-e", "PS1="+t.Prompt,
		shellCmd,
	); err != nil {
		return nil, fmt.Errorf("tmux new-session failed: %w", err)
	}
	_, _ = r.tmux("set-option", "-g", "status", "off")
	_, _ = r.tmux("set-option", "-g", "escape-time", "10")
	_, _ = r.tmux("set-option", "-g", "history-limit", "5000")
	_, _ = r.tmux("set-option", "-g", "mouse", "off")
	_, _ = r.tmux("set-option", "-g", "destroy-unattached", "off")

	if strings.Contains(t.Shell, "zsh") {
		_, _ = r.tmux("send-keys", "-t", r.sess, "-l", "--", "setopt interactivecomments; clear")
	} else {
		_, _ = r.tmux("send-keys", "-t", r.sess, "-l", "--", "clear")
	}
	r.sendKey("Enter")
	time.Sleep(300 * time.Millisecond)

	castPath := filepath.Join(opts.OutDir, t.Name+".cast")
	attachCmd := fmt.Sprintf("TMUX_TMPDIR=%s tmux -L %s -f /dev/null attach-session -t %s",
		shellQuote(r.tmuxDir), shellQuote(r.sock), shellQuote(r.sess))

	recCmd := exec.Command("asciinema", "rec",
		"--headless", "--overwrite", "--quiet",
		"--window-size", fmt.Sprintf("%dx%d", t.Cols, t.Rows),
		"--idle-time-limit", fmt.Sprintf("%.2f", t.IdleTimeLimit),
		"--output-format", t.CastFormat,
		"--title", t.Title,
		"--command", attachCmd,
		castPath,
	)
	recCmd.Env = r.env()
	r.start = time.Now()
	if err := recCmd.Start(); err != nil {
		return nil, fmt.Errorf("start asciinema: %w", err)
	}
	recDone := make(chan error, 1)
	go func() { recDone <- recCmd.Wait() }()

	if err := r.sleep(t.StartupDelay); err != nil {
		_ = recCmd.Process.Signal(syscall.SIGINT)
		return nil, err
	}

	for i, s := range t.Steps {
		if ctx.Err() != nil {
			_ = recCmd.Process.Signal(syscall.SIGINT)
			return nil, ctx.Err()
		}
		select {
		case <-recDone:
			r.emit("warn", i+1, "asciinema exited early, stopping steps")
			goto finish
		default:
		}
		r.emit("step", i+1, stepSummary(s))
		if err := r.runStep(i+1, s); err != nil {
			_ = recCmd.Process.Signal(syscall.SIGINT)
			return nil, err
		}
	}

	if err := r.sleep(t.EndDelay); err != nil {
		_ = recCmd.Process.Signal(syscall.SIGINT)
		return nil, err
	}

finish:
	_, _ = r.tmux("kill-session", "-t", r.sess)
	select {
	case <-recDone:
	case <-time.After(6 * time.Second):
		_ = recCmd.Process.Signal(syscall.SIGINT)
		select {
		case <-recDone:
		case <-time.After(3 * time.Second):
			_ = recCmd.Process.Kill()
		}
	}

	dur, err := cast.InjectMarkers(castPath, r.markers, true)
	if err != nil {
		r.emit("warn", len(t.Steps), fmt.Sprintf("marker inject failed: %v", err))
	}
	r.emit("cast", len(t.Steps), fmt.Sprintf("%s.cast (%.1fs, %d markers)", t.Name, dur, len(r.markers)))

	doGIF := t.ExportGIF()
	if opts.ForceGIF != nil {
		doGIF = *opts.ForceGIF
	}
	doWebM := t.ExportWebM()
	if opts.ForceWebM != nil {
		doWebM = *opts.ForceWebM
	}
	doMP4 := t.ExportMP4()
	if opts.ForceMP4 != nil {
		doMP4 = *opts.ForceMP4
	}

	gifPath := filepath.Join(opts.OutDir, t.Name+".gif")
	gifName := ""
	if doGIF {
		r.emit("export", len(t.Steps), "rendering GIF via agg...")
		if err := cast.ExportGIF(castPath, gifPath, cast.ExportOptions{
			Theme:     t.Theme,
			Speed:     t.Export.Speed,
			FPS:       t.Export.FPS,
			FontSize:  t.Export.FontSize,
			IdleLimit: t.IdleTimeLimit,
			Cols:      t.Cols,
			Rows:      t.Rows,
		}); err == nil {
			gifName = filepath.Base(gifPath)
			if fi, e := os.Stat(gifPath); e == nil {
				r.emit("export", len(t.Steps), fmt.Sprintf("%s (%d KB)", gifName, fi.Size()/1024))
			}
		} else {
			r.emit("warn", len(t.Steps), err.Error())
		}
	}

	webmName := ""
	if doWebM && gifName != "" {
		webmPath := filepath.Join(opts.OutDir, t.Name+".webm")
		r.emit("export", len(t.Steps), "converting WebM via ffmpeg...")
		if err := cast.ExportVideo(gifPath, webmPath, "webm"); err == nil {
			webmName = filepath.Base(webmPath)
			if fi, e := os.Stat(webmPath); e == nil {
				r.emit("export", len(t.Steps), fmt.Sprintf("%s (%d KB)", webmName, fi.Size()/1024))
			}
		} else {
			r.emit("warn", len(t.Steps), err.Error())
		}
	}

	mp4Name := ""
	if doMP4 && gifName != "" {
		mp4Path := filepath.Join(opts.OutDir, t.Name+".mp4")
		r.emit("export", len(t.Steps), "converting MP4 via ffmpeg...")
		if err := cast.ExportVideo(gifPath, mp4Path, "mp4"); err == nil {
			mp4Name = filepath.Base(mp4Path)
			if fi, e := os.Stat(mp4Path); e == nil {
				r.emit("export", len(t.Steps), fmt.Sprintf("%s (%d KB)", mp4Name, fi.Size()/1024))
			}
		} else {
			r.emit("warn", len(t.Steps), err.Error())
		}
	}

	m := &Manifest{
		Name:        t.Name,
		Title:       t.Title,
		Description: t.Description,
		Cols:        t.Cols,
		Rows:        t.Rows,
		Theme:       t.Theme,
		Duration:    float64(int(dur*100)) / 100,
		Cast:        filepath.Base(castPath),
		GIF:         gifName,
		WebM:        webmName,
		MP4:         mp4Name,
		Markers:     r.markers,
		Shots:       r.shots,
		RecordedAt:  time.Now().Format(time.RFC3339),
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	_ = os.WriteFile(filepath.Join(opts.OutDir, "manifest.json"), append(mb, '\n'), 0o644)
	r.emit("done", len(t.Steps), fmt.Sprintf("Finished %s (%.1fs, %d shots)", t.Name, dur, len(r.shots)))
	return m, nil
}

func (r *runner) runStep(idx int, s tape.Step) error {
	if s.Marker != "" {
		r.markers = append(r.markers, cast.Marker{
			Time:  time.Since(r.start).Seconds(),
			Label: s.Marker,
		})
	}
	if s.Exec != "" {
		_, _ = r.tmux("send-keys", "-t", r.sess, "-l", "--", s.Exec)
		r.sendKey("Enter")
		if err := r.sleep(maxFloat(s.Wait, 0.15)); err != nil {
			return err
		}
	}
	if s.Cmd != "" || s.Type != "" {
		isCmd := s.Cmd != ""
		txt := s.Cmd
		if !isCmd {
			txt = s.Type
		}
		if err := r.typeText(txt, s.Speed, s.TypoRate); err != nil {
			return err
		}
		doEnter := isCmd
		if s.Enter != nil {
			doEnter = *s.Enter
		}
		if doEnter {
			if err := r.sleep(r.randFloat(0.06, 0.13)); err != nil {
				return err
			}
			r.sendKey("Enter")
		}
	}
	if s.Key != "" {
		rep := max(1, s.Repeat)
		gap := s.Gap
		if gap <= 0 {
			gap = r.t.Human.KeyGap
		}
		for i := 0; i < rep; i++ {
			r.sendKey(s.Key)
			if i < rep-1 {
				if err := r.sleep(gap + r.randFloat(-0.02, 0.03)); err != nil {
					return err
				}
			}
		}
	}
	if len(s.Keys) > 0 {
		gap := s.Gap
		if gap <= 0 {
			gap = r.t.Human.KeyGap
		}
		for i, k := range s.Keys {
			r.sendKey(k)
			if i < len(s.Keys)-1 {
				if err := r.sleep(gap + r.randFloat(-0.02, 0.03)); err != nil {
					return err
				}
			}
		}
	}
	if s.Clear {
		r.sendKey("C-l")
		if err := r.sleep(0.18); err != nil {
			return err
		}
	}
	if s.WaitFor != "" {
		r.waitFor(s.WaitFor, s.Timeout, s.Regex)
	}
	if s.Settle > 0 {
		if err := r.sleep(s.Settle); err != nil {
			return err
		}
	}
	if s.Sleep > 0 {
		if err := r.sleep(s.Sleep); err != nil {
			return err
		}
	} else if s.Wait > 0 && s.Exec == "" {
		if err := r.sleep(s.Wait); err != nil {
			return err
		}
	}
	if s.Shot != "" {
		if err := r.takeShot(idx, s); err != nil {
			return err
		}
	}
	// Comprehension hold: keep the view visible in the recording so viewers can read it
	if s.Hold > 0 {
		if err := r.sleep(s.Hold); err != nil {
			return err
		}
	}
	if s.AfterShot > 0 {
		if err := r.sleep(s.AfterShot); err != nil {
			return err
		}
	}
	if s.DelayAfter > 0 {
		if err := r.sleep(s.DelayAfter); err != nil {
			return err
		}
	}
	return nil
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
