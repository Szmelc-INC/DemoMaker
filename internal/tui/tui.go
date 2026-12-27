package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Szmelc-INC/DemoMaker/internal/cast"
	"github.com/Szmelc-INC/DemoMaker/internal/engine"
	"github.com/Szmelc-INC/DemoMaker/internal/gallery"
	"github.com/Szmelc-INC/DemoMaker/internal/render"
	"github.com/Szmelc-INC/DemoMaker/internal/tape"
	"github.com/Szmelc-INC/DemoMaker/internal/themes"
)

const Version = "1.0.0"

// Config configures paths for the interactive TUI.
type Config struct {
	TapesDir string
	OutDir   string
}

type section int

const (
	secTapes section = iota
	secDemos
	secTools
	secThemes
)

type toolInfo struct {
	Name    string
	Group   string
	Path    string
	Version string
	OK      bool
}

type demoEntry struct {
	Dir      string
	Manifest engine.Manifest
	CastSize int64
	GIFSize  int64
	WebMSize int64
	MP4Size  int64
}

type recEventMsg struct {
	ev engine.Event
}

type recDoneMsg struct {
	err     error
	summary string
}

type toastMsg struct {
	text string
	err  bool
}

type clearToastMsg struct{}

type tickMsg time.Time

type model struct {
	cfg      Config
	w, h     int
	sec      section
	cursor   int
	offset   int
	filter   string
	filtering bool
	showHelp bool

	tapes    []*tape.Tape
	demos    []demoEntry
	tools    []toolInfo
	themeAll []themes.Theme

	toast    string
	toastErr bool

	// Live recording state
	recording   bool
	recTitle    string
	recStep     int
	recTotal    int
	recMsg      string
	recLog      []string
	recStart    time.Time
	recCancel   context.CancelFunc
	recCh       chan recEventMsg
	recDoneCh   chan recDoneMsg
	hostLabel   string
}

var (
	cBg       = lipgloss.Color("#0e1018")
	cSurface  = lipgloss.Color("#151824")
	cAccent   = lipgloss.Color("#5eead4") // Szmelc signature teal
	cAccent2  = lipgloss.Color("#cba6f7") // Mauve
	cBlue     = lipgloss.Color("#7aa2f7")
	cGreen    = lipgloss.Color("#a6e3a1")
	cYellow   = lipgloss.Color("#f9e2af")
	cRed      = lipgloss.Color("#f38ba8")
	cText     = lipgloss.Color("#e6eaf6")
	cMuted    = lipgloss.Color("#6c7086")
	cBorder   = lipgloss.Color("#313244")
	cSelBg    = lipgloss.Color("#134e4a")
	cKeyBg    = lipgloss.Color("#2a2d3d")
)

func hostBadge() string {
	user := os.Getenv("USER")
	if user == "" {
		user = "user"
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "local"
	}
	return user + "@" + host
}

func scanTools() []toolInfo {
	core := []string{"asciinema", "tmux", "agg", "ffmpeg", "zsh", "fc-match"}
	apps := []string{"szmelc", "pipefire", "hyperspace", "agentic", "tesserae", "ultui", "msh", "silkrouter", "termo", "szajs-code", "szmelc-code"}
	var out []toolInfo
	for _, b := range core {
		p, err := exec.LookPath(b)
		out = append(out, toolInfo{Name: b, Group: "core", Path: p, OK: err == nil})
	}
	for _, a := range apps {
		p, err := exec.LookPath(a)
		out = append(out, toolInfo{Name: a, Group: "app", Path: p, OK: err == nil})
	}
	return out
}

func fileSize(p string) int64 {
	fi, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return fi.Size()
}

func scanDemos(outDir string) []demoEntry {
	matches, _ := filepath.Glob(filepath.Join(outDir, "*", "manifest.json"))
	sort.Strings(matches)
	var out []demoEntry
	for _, mf := range matches {
		data, err := os.ReadFile(mf)
		if err != nil {
			continue
		}
		var m engine.Manifest
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		dir := filepath.Dir(mf)
		out = append(out, demoEntry{
			Dir:      dir,
			Manifest: m,
			CastSize: fileSize(filepath.Join(dir, m.Cast)),
			GIFSize:  fileSize(filepath.Join(dir, m.GIF)),
			WebMSize: fileSize(filepath.Join(dir, m.WebM)),
			MP4Size:  fileSize(filepath.Join(dir, m.MP4)),
		})
	}
	return out
}

func newModel(cfg Config) model {
	tapes, _ := tape.ListDir(cfg.TapesDir)
	return model{
		cfg:       cfg,
		w:         114,
		h:         32,
		tapes:     tapes,
		demos:     scanDemos(cfg.OutDir),
		tools:     scanTools(),
		themeAll:  themes.All(),
		hostLabel: hostBadge(),
	}
}

func (m *model) refreshData() {
	m.tapes, _ = tape.ListDir(m.cfg.TapesDir)
	m.demos = scanDemos(m.cfg.OutDir)
	m.tools = scanTools()
}

func (m model) Init() tea.Cmd { return nil }

func (m model) filteredCount() int {
	f := strings.ToLower(strings.TrimSpace(m.filter))
	switch m.sec {
	case secTapes:
		if f == "" {
			return len(m.tapes)
		}
		n := 0
		for _, t := range m.tapes {
			if strings.Contains(strings.ToLower(t.Name+" "+t.Title+" "+t.Description), f) {
				n++
			}
		}
		return n
	case secDemos:
		if f == "" {
			return len(m.demos)
		}
		n := 0
		for _, d := range m.demos {
			if strings.Contains(strings.ToLower(d.Manifest.Name+" "+d.Manifest.Title), f) {
				n++
			}
		}
		return n
	case secTools:
		if f == "" {
			return len(m.tools)
		}
		n := 0
		for _, ti := range m.tools {
			if strings.Contains(strings.ToLower(ti.Name+" "+ti.Group), f) {
				n++
			}
		}
		return n
	case secThemes:
		if f == "" {
			return len(m.themeAll)
		}
		n := 0
		for _, th := range m.themeAll {
			if strings.Contains(strings.ToLower(th.Name), f) {
				n++
			}
		}
		return n
	}
	return 0
}

func (m model) filteredTapes() []*tape.Tape {
	f := strings.ToLower(strings.TrimSpace(m.filter))
	if f == "" {
		return m.tapes
	}
	var out []*tape.Tape
	for _, t := range m.tapes {
		if strings.Contains(strings.ToLower(t.Name+" "+t.Title+" "+t.Description), f) {
			out = append(out, t)
		}
	}
	return out
}

func (m model) filteredDemos() []demoEntry {
	f := strings.ToLower(strings.TrimSpace(m.filter))
	if f == "" {
		return m.demos
	}
	var out []demoEntry
	for _, d := range m.demos {
		if strings.Contains(strings.ToLower(d.Manifest.Name+" "+d.Manifest.Title), f) {
			out = append(out, d)
		}
	}
	return out
}

func (m model) filteredTools() []toolInfo {
	f := strings.ToLower(strings.TrimSpace(m.filter))
	if f == "" {
		return m.tools
	}
	var out []toolInfo
	for _, ti := range m.tools {
		if strings.Contains(strings.ToLower(ti.Name+" "+ti.Group), f) {
			out = append(out, ti)
		}
	}
	return out
}

func (m model) filteredThemes() []themes.Theme {
	f := strings.ToLower(strings.TrimSpace(m.filter))
	if f == "" {
		return m.themeAll
	}
	var out []themes.Theme
	for _, th := range m.themeAll {
		if strings.Contains(strings.ToLower(th.Name), f) {
			out = append(out, th)
		}
	}
	return out
}

func (m model) isRecorded(name string) bool {
	for _, d := range m.demos {
		if d.Manifest.Name == name {
			return true
		}
	}
	return false
}

func (m *model) clampCursor() {
	n := m.filteredCount()
	if n == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	vis := max(5, m.h-9)
	if m.cursor < m.offset {
		m.offset = m.cursor
	} else if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
}

func waitRecEvent(ch <-chan recEventMsg, done <-chan recDoneMsg) tea.Cmd {
	return func() tea.Msg {
		select {
		case ev, ok := <-ch:
			if ok {
				return ev
			}
		case d, ok := <-done:
			if ok {
				return d
			}
		}
		return nil
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func clearToastAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return clearToastMsg{} })
}

func (m *model) startRecording(tapes []*tape.Tape, title string) tea.Cmd {
	if len(tapes) == 0 || m.recording {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	evCh := make(chan recEventMsg, 64)
	doneCh := make(chan recDoneMsg, 1)
	m.recording = true
	m.recTitle = title
	m.recStep = 0
	m.recTotal = 0
	m.recMsg = "Starting..."
	m.recLog = nil
	m.recStart = time.Now()
	m.recCancel = cancel
	m.recCh = evCh
	m.recDoneCh = doneCh

	outDir := m.cfg.OutDir
	go func() {
		defer close(doneCh)
		okCount := 0
		for _, t := range tapes {
			if ctx.Err() != nil {
				doneCh <- recDoneMsg{err: ctx.Err(), summary: "Cancelled"}
				return
			}
			if len(t.MissingDeps()) > 0 && len(tapes) > 1 {
				evCh <- recEventMsg{ev: engine.Event{Kind: "warn", Message: "skip " + t.Name + " (missing deps)"}}
				continue
			}
			_, err := engine.Run(ctx, t, engine.Options{
				OutDir:    filepath.Join(outDir, t.Name),
				SpeedMult: 1.0,
				OnEvent: func(ev engine.Event) {
					select {
					case evCh <- recEventMsg{ev: ev}:
					default:
					}
				},
			})
			if err != nil {
				if ctx.Err() != nil {
					doneCh <- recDoneMsg{err: ctx.Err(), summary: "Cancelled"}
					return
				}
				evCh <- recEventMsg{ev: engine.Event{Kind: "error", Message: t.Name + ": " + err.Error()}}
				continue
			}
			okCount++
		}
		_, _, _ = gallery.Build(outDir)
		doneCh <- recDoneMsg{summary: fmt.Sprintf("Recorded %d/%d demo(s) · gallery rebuilt", okCount, len(tapes))}
	}()

	return tea.Batch(waitRecEvent(evCh, doneCh), tickCmd())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w = msg.Width
		m.h = msg.Height
		m.clampCursor()
		return m, nil

	case tickMsg:
		if m.recording {
			return m, tickCmd()
		}
		return m, nil

	case recEventMsg:
		ev := msg.ev
		if ev.StepTotal > 0 {
			m.recStep = ev.StepIndex
			m.recTotal = ev.StepTotal
		}
		m.recMsg = ev.Message
		prefix := "· "
		switch ev.Kind {
		case "shot":
			prefix = "◆ "
		case "export":
			prefix = "▸ "
		case "done":
			prefix = "✓ "
		case "warn":
			prefix = "! "
		case "error":
			prefix = "✗ "
		}
		m.recLog = append(m.recLog, fmt.Sprintf("%s%s", prefix, ev.Message))
		if len(m.recLog) > 14 {
			m.recLog = m.recLog[len(m.recLog)-14:]
		}
		return m, waitRecEvent(m.recCh, m.recDoneCh)

	case recDoneMsg:
		m.recording = false
		m.recCancel = nil
		m.refreshData()
		m.toast = msg.summary
		m.toastErr = msg.err != nil
		return m, clearToastAfter(4 * time.Second)

	case toastMsg:
		m.toast = msg.text
		m.toastErr = msg.err
		return m, clearToastAfter(3500 * time.Millisecond)

	case clearToastMsg:
		m.toast = ""
		return m, nil

	case tea.KeyMsg:
		k := msg.String()
		if m.recording {
			if k == "ctrl+c" || k == "esc" {
				if m.recCancel != nil {
					m.recCancel()
				}
				m.recMsg = "Cancelling..."
			}
			return m, nil
		}

		if m.showHelp {
			if k == "esc" || k == "?" || k == "f1" || k == "q" {
				m.showHelp = false
			}
			return m, nil
		}

		if m.filtering {
			switch k {
			case "esc":
				m.filter = ""
				m.filtering = false
				m.clampCursor()
			case "enter":
				m.filtering = false
			case "backspace":
				if len(m.filter) > 0 {
					r := []rune(m.filter)
					m.filter = string(r[:len(r)-1])
					m.cursor = 0
					m.clampCursor()
				}
			default:
				if len(msg.Runes) > 0 {
					m.filter += string(msg.Runes)
					m.cursor = 0
					m.clampCursor()
				}
			}
			return m, nil
		}

		switch k {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "?", "f1":
			m.showHelp = true
		case "/":
			m.filtering = true
		case "f9", "1":
			m.sec = secTapes
			m.cursor = 0
			m.offset = 0
		case "f10", "2":
			m.sec = secDemos
			m.cursor = 0
			m.offset = 0
		case "f11", "3":
			m.sec = secTools
			m.cursor = 0
			m.offset = 0
		case "f12", "4":
			m.sec = secThemes
			m.cursor = 0
			m.offset = 0
		case "tab":
			m.sec = (m.sec + 1) % 4
			m.cursor = 0
			m.offset = 0
		case "shift+tab":
			m.sec = (m.sec + 3) % 4
			m.cursor = 0
			m.offset = 0
		case "up", "k":
			m.cursor--
			m.clampCursor()
		case "down", "j":
			m.cursor++
			m.clampCursor()
		case "home", "g":
			if k == "home" {
				m.cursor = 0
				m.clampCursor()
			} else {
				// g rebuilds gallery
				return m, func() tea.Msg {
					out, n, err := gallery.Build(m.cfg.OutDir)
					if err != nil {
						return toastMsg{text: "gallery error: " + err.Error(), err: true}
					}
					return toastMsg{text: fmt.Sprintf("gallery rebuilt (%d demos) → %s", n, filepath.Base(out))}
				}
			}
		case "end", "G":
			m.cursor = max(0, m.filteredCount()-1)
			m.clampCursor()
		case "R":
			m.refreshData()
			m.toast = "refreshed"
			return m, clearToastAfter(2 * time.Second)
		case "r", "enter":
			if m.sec == secTapes {
				list := m.filteredTapes()
				if m.cursor < len(list) {
					t := list[m.cursor]
					return m, m.startRecording([]*tape.Tape{t}, t.Title)
				}
			} else if m.sec == secDemos && k == "r" {
				list := m.filteredDemos()
				if m.cursor < len(list) {
					d := list[m.cursor]
					for _, t := range m.tapes {
						if t.Name == d.Manifest.Name {
							return m, m.startRecording([]*tape.Tape{t}, t.Title)
						}
					}
				}
			}
		case "a":
			if m.sec == secTapes {
				return m, m.startRecording(m.tapes, fmt.Sprintf("Suite (%d tapes)", len(m.tapes)))
			}
		case "s":
			if m.sec == secDemos {
				list := m.filteredDemos()
				if m.cursor < len(list) {
					d := list[m.cursor]
					return m, func() tea.Msg {
						re := 0
						for _, sh := range d.Manifest.Shots {
							if sh.ANSI == "" {
								continue
							}
							ansiBytes, err := os.ReadFile(filepath.Join(d.Dir, sh.ANSI))
							if err != nil {
								continue
							}
							outPNG := filepath.Join(d.Dir, filepath.Join("shots", strings.TrimSuffix(filepath.Base(sh.ANSI), ".ansi")+".png"))
							st := render.DefaultStyle()
							st.Theme = d.Manifest.Theme
							st.Title = d.Manifest.Title
							st.Badge = fmt.Sprintf("%02d", sh.Index)
							st.Caption = sh.Caption
							if err := render.RenderANSI(string(ansiBytes), outPNG, d.Manifest.Cols, d.Manifest.Rows, st); err == nil {
								re++
							}
						}
						return toastMsg{text: fmt.Sprintf("re-rendered %d screenshot(s) for %s", re, d.Manifest.Name)}
					}
				}
			}
		case "e":
			if m.sec == secDemos {
				list := m.filteredDemos()
				if m.cursor < len(list) {
					d := list[m.cursor]
					return m, func() tea.Msg {
						castP := filepath.Join(d.Dir, d.Manifest.Cast)
						gifP := filepath.Join(d.Dir, d.Manifest.Name+".gif")
						if err := cast.ExportGIF(castP, gifP, cast.ExportOptions{Theme: d.Manifest.Theme, Cols: d.Manifest.Cols, Rows: d.Manifest.Rows}); err != nil {
							return toastMsg{text: "export failed: " + err.Error(), err: true}
						}
						webmP := filepath.Join(d.Dir, d.Manifest.Name+".webm")
						_ = cast.ExportVideo(gifP, webmP, "webm")
						return toastMsg{text: "exported GIF & WebM for " + d.Manifest.Name}
					}
				}
			}
		case "o":
			idx := filepath.Join(m.cfg.OutDir, "index.html")
			if _, err := os.Stat(idx); err == nil {
				_ = exec.Command("xdg-open", idx).Start()
				m.toast = "opened " + idx
				return m, clearToastAfter(2 * time.Second)
			}
			m.toast = "no index.html yet — press g to build"
			m.toastErr = true
			return m, clearToastAfter(2500 * time.Millisecond)
		}
	}
	return m, nil
}

func (m model) renderTopBar() string {
	brand := lipgloss.NewStyle().Foreground(cAccent).Bold(true).Render("▓▒░ ") +
		lipgloss.NewStyle().Foreground(cText).Bold(true).Render("DEMOMAKER ") +
		lipgloss.NewStyle().Foreground(cMuted).Render("v"+Version)

	pill := func(key, label string, active bool) string {
		txt := " " + key + " " + label + " "
		if active {
			return lipgloss.NewStyle().Background(cSelBg).Foreground(cAccent).Bold(true).Render(txt)
		}
		return lipgloss.NewStyle().Background(cKeyBg).Foreground(cMuted).Render(txt)
	}
	nav := strings.Join([]string{
		pill("F9", "◆ TAPES", m.sec == secTapes),
		pill("F10", "▤ DEMOS", m.sec == secDemos),
		pill("F11", "⚙ TOOLS", m.sec == secTools),
		pill("F12", "▣ THEMES", m.sec == secThemes),
	}, "  ")

	left := brand + "   " + nav
	right := lipgloss.NewStyle().Foreground(cMuted).Render(m.hostLabel)
	pad := max(1, m.w-lipgloss.Width(left)-lipgloss.Width(right)-2)
	return " " + left + strings.Repeat(" ", pad) + right
}

func (m model) renderTabStrip() string {
	tabs := []struct {
		s     section
		label string
	}{
		{secTapes, fmt.Sprintf("1 ◆ Tapes (%d)", len(m.tapes))},
		{secDemos, fmt.Sprintf("2 ▤ Demos (%d)", len(m.demos))},
		{secTools, fmt.Sprintf("3 ⚙ Tools (%d)", len(m.tools))},
		{secThemes, fmt.Sprintf("4 ▣ Themes (%d)", len(m.themeAll))},
	}
	var parts []string
	var bar strings.Builder
	for _, tb := range tabs {
		txt := " " + tb.label + " "
		w := lipgloss.Width(txt)
		if tb.s == m.sec {
			parts = append(parts, lipgloss.NewStyle().Foreground(cAccent).Bold(true).Render(txt))
			bar.WriteString(lipgloss.NewStyle().Foreground(cAccent).Render(strings.Repeat("━", w)))
		} else {
			parts = append(parts, lipgloss.NewStyle().Foreground(cMuted).Render(txt))
			bar.WriteString(lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("─", w)))
		}
		parts = append(parts, lipgloss.NewStyle().Foreground(cBorder).Render("│"))
		bar.WriteString(lipgloss.NewStyle().Foreground(cBorder).Render("─"))
	}
	if m.filter != "" || m.filtering {
		fLabel := "  /" + m.filter
		if m.filtering {
			fLabel += "▌"
		}
		parts = append(parts, lipgloss.NewStyle().Foreground(cYellow).Bold(true).Render(fLabel))
	}
	row := " " + strings.Join(parts, "")
	rem := max(0, m.w-lipgloss.Width(bar.String())-1)
	line := lipgloss.NewStyle().Foreground(cBorder).Render("─") + bar.String() + lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("─", rem))
	return row + "\n" + line
}

func keyHint(k, desc string) string {
	return lipgloss.NewStyle().Background(cKeyBg).Foreground(cText).Bold(true).Render(" "+k+" ") +
		lipgloss.NewStyle().Foreground(cMuted).Render(" "+desc)
}

func (m model) renderFooter() string {
	if m.toast != "" {
		col := cGreen
		if m.toastErr {
			col = cRed
		}
		return " " + lipgloss.NewStyle().Foreground(col).Bold(true).Render("• "+m.toast)
	}
	var hints []string
	switch m.sec {
	case secTapes:
		hints = []string{keyHint("r", "record"), keyHint("a", "record all"), keyHint("/", "filter"), keyHint("g", "gallery"), keyHint("?", "help"), keyHint("q", "quit")}
	case secDemos:
		hints = []string{keyHint("r", "re-record"), keyHint("s", "re-render shots"), keyHint("e", "export gif/webm"), keyHint("g", "gallery"), keyHint("o", "open"), keyHint("q", "quit")}
	default:
		hints = []string{keyHint("tab", "switch"), keyHint("/", "filter"), keyHint("R", "refresh"), keyHint("?", "help"), keyHint("q", "quit")}
	}
	return " " + strings.Join(hints, "  ")
}

func truncate(s string, maxW int) string {
	if maxW <= 3 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxW {
		return s
	}
	return string(r[:maxW-1]) + "…"
}

func (m model) renderPanes(bodyH int) string {
	leftW := max(30, int(float64(m.w)*0.44))
	rightW := max(32, m.w-leftW-3)
	vis := max(3, bodyH-2)

	var leftLines []string
	var rightTitle, rightBody string

	switch m.sec {
	case secTapes:
		list := m.filteredTapes()
		for i := m.offset; i < len(list) && i < m.offset+vis; i++ {
			t := list[i]
			glyph := "·"
			gCol := cMuted
			if len(t.MissingDeps()) > 0 {
				glyph = "↑"
				gCol = cYellow
			} else if m.isRecorded(t.Name) {
				glyph = "✓"
				gCol = cAccent
			}
			plain := truncate(fmt.Sprintf("%-16s %3dx%-2d  %2d shots", truncate(t.Name, 16), t.Cols, t.Rows, t.ShotCount()), max(10, leftW-5))
			if i == m.cursor {
				icon := lipgloss.NewStyle().Foreground(gCol).Background(cSelBg).Render(glyph)
				txt := lipgloss.NewStyle().Foreground(cText).Background(cSelBg).Bold(true).Render("  " + plain)
				row := lipgloss.NewStyle().Background(cSelBg).Width(leftW).Render(" " + icon + txt)
				leftLines = append(leftLines, row)
			} else {
				icon := lipgloss.NewStyle().Foreground(gCol).Render(glyph)
				leftLines = append(leftLines, " "+icon+"  "+plain)
			}
		}
		if len(list) == 0 {
			leftLines = append(leftLines, lipgloss.NewStyle().Foreground(cMuted).Render("  no matching tapes"))
		}
		if m.cursor < len(list) {
			t := list[m.cursor]
			rightTitle = "◆ " + t.Name
			miss := t.MissingDeps()
			state := lipgloss.NewStyle().Foreground(cGreen).Render("✓ ready")
			if len(miss) > 0 {
				state = lipgloss.NewStyle().Foreground(cYellow).Render("↑ missing: " + strings.Join(miss, ", "))
			}
			var b strings.Builder
			b.WriteString(lipgloss.NewStyle().Foreground(cText).Bold(true).Render(t.Title) + "\n")
			if t.Description != "" {
				b.WriteString(lipgloss.NewStyle().Foreground(cMuted).Render(truncate(t.Description, rightW-4)) + "\n")
			}
			b.WriteString("\n")
			fmt.Fprintf(&b, "%s  %s\n", lipgloss.NewStyle().Foreground(cMuted).Render("State   "), state)
			fmt.Fprintf(&b, "%s  %dx%d · theme %s\n", lipgloss.NewStyle().Foreground(cMuted).Render("Canvas  "), t.Cols, t.Rows, lipgloss.NewStyle().Foreground(cAccent2).Render(t.Theme))
			fmt.Fprintf(&b, "%s  pace=%s · type %.0f–%.0fms · est ~%.0fs\n", lipgloss.NewStyle().Foreground(cMuted).Render("Pacing  "), t.Human.Pace, t.Human.TypeMin*1000, t.Human.TypeMax*1000, t.EstimateDuration())
			fmt.Fprintf(&b, "%s  %d steps · %d screenshots\n\n", lipgloss.NewStyle().Foreground(cMuted).Render("Plan    "), len(t.Steps), t.ShotCount())
			b.WriteString(lipgloss.NewStyle().Foreground(cAccent).Bold(true).Render("Steps") + "\n")
			maxSteps := max(3, bodyH-11)
			for i, s := range t.Steps {
				if i >= maxSteps {
					fmt.Fprintf(&b, "%s\n", lipgloss.NewStyle().Foreground(cMuted).Render(fmt.Sprintf("  … +%d more", len(t.Steps)-maxSteps)))
					break
				}
				tag := "·"
				label := ""
				switch {
				case s.Cmd != "":
					tag = "⌨"
					label = s.Cmd
				case s.Type != "":
					tag = "⌨"
					label = s.Type
				case len(s.Keys) > 0:
					tag = "⇕"
					label = strings.Join(s.Keys, " ")
				case s.Key != "":
					tag = "⇕"
					label = s.Key
				case s.Shot != "":
					tag = "◆"
					label = "shot: " + s.Shot
				case s.WaitFor != "":
					tag = "⌕"
					label = "wait: " + s.WaitFor
				default:
					label = "pause"
				}
				extra := ""
				if s.Shot != "" && (s.Cmd != "" || s.Key != "" || len(s.Keys) > 0) {
					extra += "  [◆ " + s.Shot + "]"
				}
				if s.Hold > 0 {
					extra += fmt.Sprintf("  hold %.1fs", s.Hold)
				}
				fmt.Fprintf(&b, "  %s %s\n", lipgloss.NewStyle().Foreground(cBlue).Render(tag), truncate(label+extra, rightW-8))
			}
			rightBody = b.String()
		}

	case secDemos:
		list := m.filteredDemos()
		for i := m.offset; i < len(list) && i < m.offset+vis; i++ {
			d := list[i]
			line := fmt.Sprintf(" ✓  %-16s %4.1fs  %2d shots", truncate(d.Manifest.Name, 16), d.Manifest.Duration, len(d.Manifest.Shots))
			if i == m.cursor {
				leftLines = append(leftLines, lipgloss.NewStyle().Background(cSelBg).Foreground(cText).Bold(true).Width(leftW).Render(truncate(line, leftW)))
			} else {
				leftLines = append(leftLines, lipgloss.NewStyle().Width(leftW).Render(truncate(line, leftW)))
			}
		}
		if len(list) == 0 {
			leftLines = append(leftLines, lipgloss.NewStyle().Foreground(cMuted).Render("  no recorded demos yet — press F9 and r"))
		}
		if m.cursor < len(list) {
			d := list[m.cursor]
			m0 := d.Manifest
			rightTitle = "▤ " + m0.Name
			var b strings.Builder
			b.WriteString(lipgloss.NewStyle().Foreground(cText).Bold(true).Render(m0.Title) + "\n\n")
			fmt.Fprintf(&b, "%s  %.1fs · %dx%d · %s\n", lipgloss.NewStyle().Foreground(cMuted).Render("Meta    "), m0.Duration, m0.Cols, m0.Rows, m0.Theme)
			fmt.Fprintf(&b, "%s  .cast %d KB  ·  .gif %d KB  ·  .webm %d KB\n", lipgloss.NewStyle().Foreground(cMuted).Render("Exports "), d.CastSize/1024, d.GIFSize/1024, d.WebMSize/1024)
			if d.MP4Size > 0 {
				fmt.Fprintf(&b, "%s  .mp4 %d KB\n", lipgloss.NewStyle().Foreground(cMuted).Render("Video   "), d.MP4Size/1024)
			}
			b.WriteString("\n" + lipgloss.NewStyle().Foreground(cAccent).Bold(true).Render(fmt.Sprintf("Screenshots (%d)", len(m0.Shots))) + "\n")
			maxShots := max(3, bodyH-9)
			for i, s := range m0.Shots {
				if i >= maxShots {
					break
				}
				fmt.Fprintf(&b, "  %s %s  %s\n",
					lipgloss.NewStyle().Foreground(cAccent2).Render(fmt.Sprintf("#%02d", s.Index)),
					lipgloss.NewStyle().Foreground(cMuted).Render(fmt.Sprintf("%4.1fs", s.Timestamp)),
					truncate(s.Caption, rightW-15))
			}
			rightBody = b.String()
		}

	case secTools:
		list := m.filteredTools()
		for i := m.offset; i < len(list) && i < m.offset+vis; i++ {
			ti := list[i]
			glyph := "✓"
			gCol := cGreen
			if !ti.OK {
				glyph = "✗"
				gCol = cRed
			}
			plain := truncate(fmt.Sprintf("%-14s  %s", ti.Name, ti.Group), max(10, leftW-5))
			if i == m.cursor {
				ic := lipgloss.NewStyle().Foreground(gCol).Background(cSelBg).Render(glyph)
				txt := lipgloss.NewStyle().Foreground(cText).Background(cSelBg).Bold(true).Render("  " + plain)
				leftLines = append(leftLines, lipgloss.NewStyle().Background(cSelBg).Width(leftW).Render(" "+ic+txt))
			} else {
				ic := lipgloss.NewStyle().Foreground(gCol).Render(glyph)
				leftLines = append(leftLines, " "+ic+"  "+plain)
			}
		}
		if m.cursor < len(list) {
			ti := list[m.cursor]
			rightTitle = "⚙ " + ti.Name
			st := lipgloss.NewStyle().Foreground(cGreen).Render("✓ installed")
			if !ti.OK {
				st = lipgloss.NewStyle().Foreground(cRed).Render("✗ not found in PATH")
			}
			rightBody = fmt.Sprintf("Group   %s\nState   %s\nPath    %s\n", ti.Group, st, ti.Path)
		}

	case secThemes:
		list := m.filteredThemes()
		for i := m.offset; i < len(list) && i < m.offset+vis; i++ {
			th := list[i]
			plain := truncate(fmt.Sprintf("%-18s  agg:%s", th.Name, th.AggName), max(10, leftW-5))
			if i == m.cursor {
				dot := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Accent)).Background(cSelBg).Render("●")
				txt := lipgloss.NewStyle().Foreground(cText).Background(cSelBg).Bold(true).Render("  " + plain)
				leftLines = append(leftLines, lipgloss.NewStyle().Background(cSelBg).Width(leftW).Render(" "+dot+txt))
			} else {
				dot := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Accent)).Render("●")
				leftLines = append(leftLines, " "+dot+"  "+plain)
			}
		}
		if m.cursor < len(list) {
			th := list[m.cursor]
			rightTitle = "▣ " + th.Name
			var sw strings.Builder
			for i := 0; i < 8; i++ {
				sw.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(th.Palette[i])).Render("   "))
			}
			sw.WriteString("\n")
			for i := 8; i < 16; i++ {
				sw.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(th.Palette[i])).Render("   "))
			}
			preview := lipgloss.NewStyle().
				Background(lipgloss.Color(th.Bg)).
				Foreground(lipgloss.Color(th.Fg)).
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(th.ChromeBorder)).
				Padding(1, 2).
				Render(
					lipgloss.NewStyle().Foreground(lipgloss.Color(th.Accent)).Bold(true).Render("❯ ") +
						"szmelc --help\n" +
						lipgloss.NewStyle().Foreground(lipgloss.Color(th.Palette[2])).Render("✓ ready") + "  " +
						lipgloss.NewStyle().Foreground(lipgloss.Color(th.Palette[4])).Render("catppuccin") + "  " +
						lipgloss.NewStyle().Foreground(lipgloss.Color(th.Palette[1])).Render("error"),
				)
			rightBody = fmt.Sprintf("Bg      %s   Fg %s\nAccent  %s   agg %s\n\nPalette\n%s\n\n%s",
				th.Bg, th.Fg, th.Accent, th.AggName, sw.String(), preview)
		}
	}

	leftBox := lipgloss.NewStyle().Width(leftW).Height(bodyH).Padding(0, 0).Render(strings.Join(leftLines, "\n"))
	titleLine := lipgloss.NewStyle().Foreground(cAccent).Bold(true).Render(rightTitle)
	rightBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cAccent).
		Width(rightW).
		Height(max(4, bodyH-2)).
		Padding(0, 1).
		Render(titleLine + "\n" + rightBody)

	return lipgloss.JoinHorizontal(lipgloss.Top, leftBox, " ", rightBox)
}

func (m model) renderRecording(bodyH int) string {
	el := time.Since(m.recStart).Seconds()
	pct := 0.0
	if m.recTotal > 0 {
		pct = float64(m.recStep) / float64(m.recTotal)
	}
	barW := max(20, min(60, m.w-16))
	filled := int(pct * float64(barW))
	bar := lipgloss.NewStyle().Foreground(cAccent).Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("░", max(0, barW-filled)))

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Foreground(cAccent).Bold(true).Render("● RECORDING  "+m.recTitle) + "\n\n")
	fmt.Fprintf(&b, "%s  %d / %d  (%.1fs)\n\n", bar, m.recStep, m.recTotal, el)
	b.WriteString(lipgloss.NewStyle().Foreground(cText).Render(m.recMsg) + "\n\n")
	b.WriteString(lipgloss.NewStyle().Foreground(cMuted).Render(strings.Join(m.recLog, "\n")))
	b.WriteString("\n\n" + keyHint("esc", "cancel"))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cAccent2).
		Width(max(40, m.w-4)).
		Height(max(10, bodyH-2)).
		Padding(1, 2).
		Render(b.String())
}

func (m model) renderHelp() string {
	txt := lipgloss.NewStyle().Foreground(cAccent).Bold(true).Render("DemoMaker TUI — Keyboard Shortcuts") + "\n\n" +
		"  F9 / 1       Tapes list\n" +
		"  F10 / 2      Recorded demos & screenshots\n" +
		"  F11 / 3      Tools & dependency check\n" +
		"  F12 / 4      Theme palette preview\n" +
		"  Tab / S-Tab  Cycle sections\n" +
		"  ↑ / ↓ / j / k  Move selection\n" +
		"  /            Filter current list\n" +
		"  r / Enter    Record selected tape\n" +
		"  a            Record all ready tapes\n" +
		"  s            Re-render screenshots from saved .ansi\n" +
		"  e            Export GIF & WebM from .cast\n" +
		"  g            Rebuild HTML gallery & README\n" +
		"  o            Open demos/index.html\n" +
		"  R            Refresh lists\n" +
		"  q / Ctrl+C   Quit\n"
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cAccent).
		Padding(1, 3).
		Margin(2, 4).
		Render(txt)
}

func (m model) View() string {
	if m.showHelp {
		return m.renderTopBar() + "\n" + m.renderTabStrip() + "\n" + m.renderHelp() + "\n" + m.renderFooter()
	}
	bodyH := max(8, m.h-5)
	var body string
	if m.recording {
		body = m.renderRecording(bodyH)
	} else {
		body = m.renderPanes(bodyH)
	}
	return m.renderTopBar() + "\n" + m.renderTabStrip() + "\n" + body + "\n" + m.renderFooter()
}

// Run launches the interactive full-screen DemoMaker TUI.
func Run(cfg Config) error {
	p := tea.NewProgram(newModel(cfg), tea.WithAltScreen())
	_, err := p.Run()
	return err
}
