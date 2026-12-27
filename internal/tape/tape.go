package tape

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// PacePreset defines snappy typing/nav timing and generous viewer hold defaults.
type PacePreset struct {
	Name    string
	TypeMin float64 // seconds per char (fast end)
	TypeMax float64 // seconds per char (slow end)
	KeyGap  float64 // default gap between repeated nav keys
	Hold    float64 // default comprehension pause on shot/view
}

// Presets gives curated human rhythm profiles.
var Presets = map[string]PacePreset{
	"turbo":     {Name: "turbo", TypeMin: 0.008, TypeMax: 0.022, KeyGap: 0.09, Hold: 1.5},
	"fast":      {Name: "fast", TypeMin: 0.018, TypeMax: 0.044, KeyGap: 0.14, Hold: 2.0},
	"normal":    {Name: "normal", TypeMin: 0.028, TypeMax: 0.064, KeyGap: 0.22, Hold: 2.2},
	"cinematic": {Name: "cinematic", TypeMin: 0.036, TypeMax: 0.078, KeyGap: 0.28, Hold: 2.8},
	"slow":      {Name: "slow", TypeMin: 0.055, TypeMax: 0.110, KeyGap: 0.36, Hold: 3.2},
}

// HumanConfig configures human-like typing & navigation physics.
type HumanConfig struct {
	Pace     string  `toml:"pace" json:"pace"`
	TypeMin  float64 `toml:"type_min" json:"type_min"`
	TypeMax  float64 `toml:"type_max" json:"type_max"`
	KeyGap   float64 `toml:"key_gap" json:"key_gap"`
	Burst    *bool   `toml:"burst" json:"burst"`
	TypoRate float64 `toml:"typo_rate" json:"typo_rate"`
}

// StyleConfig configures screenshot rendering style.
type StyleConfig struct {
	Theme      string  `toml:"theme" json:"theme"`
	FontSize   int     `toml:"font_size" json:"font_size"`
	LineHeight float64 `toml:"line_height" json:"line_height"`
	Chrome     string  `toml:"chrome" json:"chrome"`
	Shadow     *bool   `toml:"shadow" json:"shadow"`
	Watermark  string  `toml:"watermark" json:"watermark"`
}

// ExportConfig configures GIF / WebM / MP4 exports.
type ExportConfig struct {
	GIF      *bool   `toml:"gif" json:"gif"`
	WebM     *bool   `toml:"webm" json:"webm"`
	MP4      *bool   `toml:"mp4" json:"mp4"`
	Speed    float64 `toml:"speed" json:"speed"`
	FPS      int     `toml:"fps" json:"fps"`
	FontSize int     `toml:"font_size" json:"font_size"`
}

// Step represents one action in a demo scenario.
type Step struct {
	Marker     string   `toml:"marker" json:"marker,omitempty"`
	Exec       string   `toml:"exec" json:"exec,omitempty"`
	Cmd        string   `toml:"cmd" json:"cmd,omitempty"`
	Type       string   `toml:"type" json:"type,omitempty"`
	Enter      *bool    `toml:"enter" json:"enter,omitempty"`
	Speed      float64  `toml:"speed" json:"speed,omitempty"`
	TypoRate   *float64 `toml:"typo_rate" json:"typo_rate,omitempty"`
	Key        string   `toml:"key" json:"key,omitempty"`
	Keys       []string `toml:"keys" json:"keys,omitempty"`
	Repeat     int      `toml:"repeat" json:"repeat,omitempty"`
	Gap        float64  `toml:"gap" json:"gap,omitempty"`
	Clear      bool     `toml:"clear" json:"clear,omitempty"`
	WaitFor    string   `toml:"wait_for" json:"wait_for,omitempty"`
	Regex      bool     `toml:"regex" json:"regex,omitempty"`
	Timeout    float64  `toml:"timeout" json:"timeout,omitempty"`
	Sleep      float64  `toml:"sleep" json:"sleep,omitempty"`
	Wait       float64  `toml:"wait" json:"wait,omitempty"`
	Hold       float64  `toml:"hold" json:"hold,omitempty"`
	Settle     float64  `toml:"settle" json:"settle,omitempty"`
	Shot       string   `toml:"shot" json:"shot,omitempty"`
	Caption    string   `toml:"caption" json:"caption,omitempty"`
	Title      string   `toml:"title" json:"title,omitempty"`
	Badge      string   `toml:"badge" json:"badge,omitempty"`
	Trim       bool     `toml:"trim" json:"trim,omitempty"`
	AfterShot  float64  `toml:"after_shot" json:"after_shot,omitempty"`
	DelayAfter float64  `toml:"delay_after" json:"delay_after,omitempty"`
}

// Tape describes a complete automated demo scenario.
type Tape struct {
	Name          string            `toml:"name" json:"name"`
	Title         string            `toml:"title" json:"title"`
	Description   string            `toml:"description" json:"description"`
	Cols          int               `toml:"cols" json:"cols"`
	Rows          int               `toml:"rows" json:"rows"`
	Theme         string            `toml:"theme" json:"theme"`
	Shell         string            `toml:"shell" json:"shell"`
	ShellArgs     []string          `toml:"shell_args" json:"shell_args"`
	Prompt        string            `toml:"prompt" json:"prompt"`
	IdleTimeLimit float64           `toml:"idle_time_limit" json:"idle_time_limit"`
	CastFormat    string            `toml:"cast_format" json:"cast_format"`
	StartupDelay  float64           `toml:"startup_delay" json:"startup_delay"`
	EndDelay      float64           `toml:"end_delay" json:"end_delay"`
	Cwd           string            `toml:"cwd" json:"cwd"`
	Env           map[string]string `toml:"env" json:"env"`
	Requires      []string          `toml:"requires" json:"requires"`
	Human         HumanConfig       `toml:"human" json:"human"`
	Style         StyleConfig       `toml:"style" json:"style"`
	Export        ExportConfig      `toml:"export" json:"export"`
	Steps         []Step            `toml:"step" json:"step"`
	Path          string            `toml:"-" json:"-"`
}

func boolVal(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// BoolPtr returns a pointer to a bool literal.
func BoolPtr(v bool) *bool { return &v }

// ApplyDefaults fills missing config fields using snappy human pacing presets.
func (t *Tape) ApplyDefaults(stem string) {
	if t.Name == "" {
		t.Name = stem
	}
	if t.Title == "" {
		t.Title = t.Name
	}
	if t.Cols <= 0 {
		t.Cols = 114
	}
	if t.Rows <= 0 {
		t.Rows = 32
	}
	if t.Theme == "" {
		if t.Style.Theme != "" {
			t.Theme = t.Style.Theme
		} else {
			t.Theme = "catppuccin-mocha"
		}
	}
	if t.Shell == "" {
		t.Shell = "/bin/zsh"
	}
	if len(t.ShellArgs) == 0 {
		t.ShellArgs = []string{"-f"}
	}
	if t.Prompt == "" {
		t.Prompt = "%F{magenta}❯%f "
	}
	if t.IdleTimeLimit <= 0 {
		t.IdleTimeLimit = 3.5
	}
	if t.CastFormat == "" {
		t.CastFormat = "asciicast-v3"
	}
	if t.StartupDelay <= 0 {
		t.StartupDelay = 0.45
	}
	if t.EndDelay <= 0 {
		t.EndDelay = 1.0
	}

	preset := Presets["fast"]
	if p, ok := Presets[strings.ToLower(strings.TrimSpace(t.Human.Pace))]; ok {
		preset = p
	}
	if t.Human.TypeMin <= 0 {
		t.Human.TypeMin = preset.TypeMin
	}
	if t.Human.TypeMax <= 0 {
		t.Human.TypeMax = preset.TypeMax
	}
	if t.Human.TypeMax < t.Human.TypeMin {
		t.Human.TypeMax = t.Human.TypeMin
	}
	if t.Human.KeyGap <= 0 {
		t.Human.KeyGap = preset.KeyGap
	}
	if t.Human.Burst == nil {
		t.Human.Burst = BoolPtr(true)
	}

	if t.Style.FontSize <= 0 {
		t.Style.FontSize = 15
	}
	if t.Style.LineHeight <= 0 {
		t.Style.LineHeight = 1.32
	}
	if t.Style.Chrome == "" {
		t.Style.Chrome = "macos"
	}
	if t.Style.Shadow == nil {
		t.Style.Shadow = BoolPtr(true)
	}

	if t.Export.GIF == nil {
		t.Export.GIF = BoolPtr(true)
	}
	if t.Export.WebM == nil {
		t.Export.WebM = BoolPtr(true)
	}
	if t.Export.MP4 == nil {
		t.Export.MP4 = BoolPtr(false)
	}
	if t.Export.Speed <= 0 {
		t.Export.Speed = 1.0
	}
	if t.Export.FPS <= 0 {
		t.Export.FPS = 24
	}
	if t.Export.FontSize <= 0 {
		t.Export.FontSize = t.Style.FontSize
	}
}

// ExportGIF returns whether GIF export is enabled.
func (t *Tape) ExportGIF() bool { return boolVal(t.Export.GIF, true) }

// ExportWebM returns whether WebM export is enabled.
func (t *Tape) ExportWebM() bool { return boolVal(t.Export.WebM, true) }

// ExportMP4 returns whether MP4 export is enabled.
func (t *Tape) ExportMP4() bool { return boolVal(t.Export.MP4, false) }

// StyleShadow returns whether window drop shadow is enabled.
func (t *Tape) StyleShadow() bool { return boolVal(t.Style.Shadow, true) }

// BurstTyping returns whether natural burst acceleration is enabled.
func (t *Tape) BurstTyping() bool { return boolVal(t.Human.Burst, true) }

// Load reads a TOML or JSON tape file from disk.
func Load(path string) (*Tape, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t Tape
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".json" {
		if err := json.Unmarshal(data, &t); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	} else {
		if _, err := toml.Decode(string(data), &t); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	}
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	t.ApplyDefaults(stem)
	t.Path = path
	return &t, nil
}

// ListDir discovers all .toml and .json tapes in a directory.
func ListDir(dir string) ([]*Tape, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".toml" || ext == ".json" {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(paths)
	var out []*Tape
	for _, p := range paths {
		t, err := Load(p)
		if err == nil {
			out = append(out, t)
		}
	}
	return out, nil
}

// MissingDeps returns any binaries listed in requires that aren't found in PATH.
func (t *Tape) MissingDeps() []string {
	var miss []string
	for _, r := range t.Requires {
		if _, err := exec.LookPath(r); err != nil {
			miss = append(miss, r)
		}
	}
	return miss
}

// ShotCount counts steps that capture a screenshot.
func (t *Tape) ShotCount() int {
	n := 0
	for _, s := range t.Steps {
		if s.Shot != "" {
			n++
		}
	}
	return n
}

// EstimateDuration estimates playback duration in seconds.
func (t *Tape) EstimateDuration() float64 {
	avg := (t.Human.TypeMin + t.Human.TypeMax) / 2
	total := t.StartupDelay + t.EndDelay
	for _, s := range t.Steps {
		spd := s.Speed
		if spd <= 0 {
			spd = 1.0
		}
		if s.Cmd != "" {
			total += float64(len(s.Cmd))*avg/spd + 0.12
		} else if s.Type != "" {
			total += float64(len(s.Type))*avg/spd + 0.08
		}
		if s.Key != "" {
			rep := max(1, s.Repeat)
			g := s.Gap
			if g <= 0 {
				g = t.Human.KeyGap
			}
			total += float64(rep-1) * g
		}
		if len(s.Keys) > 1 {
			g := s.Gap
			if g <= 0 {
				g = t.Human.KeyGap
			}
			total += float64(len(s.Keys)-1) * g
		}
		total += s.Settle + s.Sleep + s.Wait + s.Hold + s.AfterShot + s.DelayAfter
	}
	return total
}

// Validate checks a tape for common authoring errors.
func (t *Tape) Validate() []string {
	var errs []string
	if t.Name == "" {
		errs = append(errs, "name is required")
	}
	if len(t.Steps) == 0 {
		errs = append(errs, "tape has no [[step]] entries")
	}
	for i, s := range t.Steps {
		if s.Regex && s.WaitFor != "" {
			if _, err := regexp.Compile(s.WaitFor); err != nil {
				errs = append(errs, fmt.Sprintf("step %d: invalid regex %q: %v", i+1, s.WaitFor, err))
			}
		}
	}
	return errs
}

var slugRE = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// Slugify converts arbitrary text to a clean filename slug.
func Slugify(s string) string {
	out := strings.Trim(strings.ToLower(slugRE.ReplaceAllString(strings.TrimSpace(s), "-")), "-")
	if out == "" {
		return "shot"
	}
	return out
}

// Template returns a crisp starter TOML tape for a new CLI/TUI tool.
func Template(name, title string) string {
	if title == "" {
		title = name
	}
	return fmt.Sprintf(`name = %q
title = %q
description = "Complete automated demo for %s"
cols = 114
rows = 32
theme = "catppuccin-mocha"
idle_time_limit = 3.5
requires = [%q]

[human]
pace = "fast"        # turbo | fast | normal | cinematic | slow
burst = true         # snappy runs with micro-pauses on spaces/flags
typo_rate = 0.0

[style]
font_size = 15
line_height = 1.32
chrome = "macos"     # macos | minimal | none
shadow = true

[export]
gif = true
webm = true
mp4 = false
speed = 1.0
fps = 24

[[step]]
cmd = %q
settle = 0.4
hold = 2.4
shot = "overview"
caption = "%s — main view"

[[step]]
keys = ["Down", "Down", "Down", "Down"]
gap = 0.14
hold = 2.0
shot = "navigation"
caption = "Fast navigation, lingering on result"

[[step]]
key = "Tab"
settle = 0.3
hold = 2.2
shot = "second-tab"
caption = "Switched tab"

[[step]]
key = "q"
sleep = 0.5
`, name, title, name, name, name, name)
}
