package themes

import (
	"fmt"
	"image/color"
	"sort"
	"strconv"
	"strings"
)

// Theme defines a terminal color palette plus window chrome and backdrop colors.
type Theme struct {
	Name         string
	AggName      string
	Bg           string
	Fg           string
	Cursor       string
	ChromeBg     string
	ChromeBorder string
	TitleFg      string
	MutedFg      string
	BackdropA    string
	BackdropB    string
	Accent       string
	Palette      [16]string
	RedDot       string
	YellowDot    string
	GreenDot     string
}

var registry = map[string]Theme{
	"catppuccin-mocha": {
		Name: "catppuccin-mocha", AggName: "dracula",
		Bg: "#1e1e2e", Fg: "#cdd6f4", Cursor: "#f5e0dc",
		ChromeBg: "#181825", ChromeBorder: "#313244", TitleFg: "#bac2de", MutedFg: "#6c7086",
		BackdropA: "#1b1c36", BackdropB: "#3b2654", Accent: "#cba6f7",
		Palette: [16]string{
			"#45475a", "#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5", "#bac2de",
			"#585b70", "#f38ba8", "#a6e3a1", "#f9e2af", "#89b4fa", "#f5c2e7", "#94e2d5", "#a6adc8",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"tokyo-night": {
		Name: "tokyo-night", AggName: "nord",
		Bg: "#1a1b26", Fg: "#c0caf5", Cursor: "#c0caf5",
		ChromeBg: "#16161e", ChromeBorder: "#2f3549", TitleFg: "#a9b1d6", MutedFg: "#565f89",
		BackdropA: "#0f172a", BackdropB: "#243056", Accent: "#7aa2f7",
		Palette: [16]string{
			"#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6",
			"#414868", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#c0caf5",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"dracula": {
		Name: "dracula", AggName: "dracula",
		Bg: "#282a36", Fg: "#f8f8f2", Cursor: "#f8f8f2",
		ChromeBg: "#21222c", ChromeBorder: "#44475a", TitleFg: "#bd93f9", MutedFg: "#6272a4",
		BackdropA: "#1d1b31", BackdropB: "#42275a", Accent: "#bd93f9",
		Palette: [16]string{
			"#21222c", "#ff5555", "#50fa7b", "#f1fa8c", "#bd93f9", "#ff79c6", "#8be9fd", "#f8f8f2",
			"#6272a4", "#ff6e6e", "#69ff94", "#ffffa5", "#d6acff", "#ff92df", "#a4ffff", "#ffffff",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"gruvbox-dark": {
		Name: "gruvbox-dark", AggName: "gruvbox-dark",
		Bg: "#282828", Fg: "#ebdbb2", Cursor: "#ebdbb2",
		ChromeBg: "#1d2021", ChromeBorder: "#504945", TitleFg: "#d5c4a1", MutedFg: "#928374",
		BackdropA: "#2b211a", BackdropB: "#4a3123", Accent: "#fe8019",
		Palette: [16]string{
			"#282828", "#cc241d", "#98971a", "#d79921", "#458588", "#b16286", "#689d6a", "#a89984",
			"#928374", "#fb4934", "#b8bb26", "#fabd2f", "#83a598", "#d3869b", "#8ec07c", "#ebdbb2",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"nord": {
		Name: "nord", AggName: "nord",
		Bg: "#2e3440", Fg: "#d8dee9", Cursor: "#d8dee9",
		ChromeBg: "#272c36", ChromeBorder: "#434c5e", TitleFg: "#e5e9f0", MutedFg: "#7b88a1",
		BackdropA: "#1d2736", BackdropB: "#31475c", Accent: "#88c0d0",
		Palette: [16]string{
			"#3b4252", "#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#88c0d0", "#e5e9f0",
			"#4c566a", "#bf616a", "#a3be8c", "#ebcb8b", "#81a1c1", "#b48ead", "#8fbcbb", "#eceff4",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"kanagawa": {
		Name: "kanagawa", AggName: "kanagawa",
		Bg: "#1f1f28", Fg: "#dcd7ba", Cursor: "#c8c093",
		ChromeBg: "#16161d", ChromeBorder: "#363646", TitleFg: "#c8c093", MutedFg: "#727169",
		BackdropA: "#161926", BackdropB: "#322e42", Accent: "#7e9cd8",
		Palette: [16]string{
			"#16161d", "#c34043", "#76946a", "#c0a36e", "#7e9cd8", "#957fb8", "#6a9589", "#c8c093",
			"#727169", "#e82424", "#98bb6c", "#e6c384", "#7fb4ca", "#938aa9", "#7aa89f", "#dcd7ba",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"github-dark": {
		Name: "github-dark", AggName: "github-dark",
		Bg: "#0d1117", Fg: "#e6edf3", Cursor: "#58a6ff",
		ChromeBg: "#161b22", ChromeBorder: "#30363d", TitleFg: "#c9d1d9", MutedFg: "#8b949e",
		BackdropA: "#0a0e14", BackdropB: "#1b2a44", Accent: "#58a6ff",
		Palette: [16]string{
			"#484f58", "#ff7b72", "#3fb950", "#d29922", "#58a6ff", "#bc8cff", "#39c5cf", "#b1bac4",
			"#6e7681", "#ffa198", "#56d364", "#e3b341", "#79c0ff", "#d2a8ff", "#56d4dd", "#f0f6fc",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"one-dark": {
		Name: "one-dark", AggName: "monokai",
		Bg: "#282c34", Fg: "#abb2bf", Cursor: "#528bff",
		ChromeBg: "#21252b", ChromeBorder: "#3e4451", TitleFg: "#d7dae0", MutedFg: "#5c6370",
		BackdropA: "#181c24", BackdropB: "#2c3547", Accent: "#61afef",
		Palette: [16]string{
			"#282c34", "#e06c75", "#98c379", "#e5c07b", "#61afef", "#c678dd", "#56b6c2", "#abb2bf",
			"#5c6370", "#e06c75", "#98c379", "#e5c07b", "#61afef", "#c678dd", "#56b6c2", "#ffffff",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"monokai": {
		Name: "monokai", AggName: "monokai",
		Bg: "#272822", Fg: "#f8f8f2", Cursor: "#f8f8f0",
		ChromeBg: "#1e1f1c", ChromeBorder: "#49483e", TitleFg: "#e6db74", MutedFg: "#75715e",
		BackdropA: "#1d1e18", BackdropB: "#3b2c35", Accent: "#a6e22e",
		Palette: [16]string{
			"#272822", "#f92672", "#a6e22e", "#f4bf75", "#66d9ef", "#ae81ff", "#a1efe4", "#f8f8f2",
			"#75715e", "#f92672", "#a6e22e", "#f4bf75", "#66d9ef", "#ae81ff", "#a1efe4", "#f9f8f5",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
	"solarized-dark": {
		Name: "solarized-dark", AggName: "solarized-dark",
		Bg: "#002b36", Fg: "#93a1a1", Cursor: "#93a1a1",
		ChromeBg: "#00212b", ChromeBorder: "#0f414d", TitleFg: "#eee8d5", MutedFg: "#586e75",
		BackdropA: "#001c24", BackdropB: "#0a3b47", Accent: "#2aa198",
		Palette: [16]string{
			"#073642", "#dc322f", "#859900", "#b58900", "#268bd2", "#d33682", "#2aa198", "#eee8d5",
			"#002b36", "#cb4b16", "#586e75", "#657b83", "#839496", "#6c71c4", "#93a1a1", "#fdf6e3",
		},
		RedDot: "#ff5f57", YellowDot: "#febc2e", GreenDot: "#28c840",
	},
}

var aliases = map[string]string{
	"catppuccin": "catppuccin-mocha",
	"mocha":      "catppuccin-mocha",
	"tokyonight": "tokyo-night",
	"gruvbox":    "gruvbox-dark",
	"solarized":  "solarized-dark",
	"github":     "github-dark",
	"onedark":    "one-dark",
}

// Names returns all theme names sorted alphabetically.
func Names() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// All returns all themes sorted by name.
func All() []Theme {
	names := Names()
	out := make([]Theme, 0, len(names))
	for _, n := range names {
		out = append(out, registry[n])
	}
	return out
}

// Get returns a theme by name or alias.
func Get(name string) (Theme, error) {
	if strings.TrimSpace(name) == "" {
		return registry["catppuccin-mocha"], nil
	}
	key := strings.ToLower(strings.TrimSpace(name))
	if t, ok := registry[key]; ok {
		return t, nil
	}
	if real, ok := aliases[key]; ok {
		return registry[real], nil
	}
	return Theme{}, fmt.Errorf("unknown theme %q (available: %s)", name, strings.Join(Names(), ", "))
}

// ParseHex parses #RRGGBB or #RGB to color.RGBA.
func ParseHex(hex string) color.RGBA {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.RGBA{0, 0, 0, 255}
	}
	r, _ := strconv.ParseUint(s[0:2], 16, 8)
	g, _ := strconv.ParseUint(s[2:4], 16, 8)
	b, _ := strconv.ParseUint(s[4:6], 16, 8)
	return color.RGBA{uint8(r), uint8(g), uint8(b), 255}
}

// Blend interpolates linearly between two RGB colors.
func Blend(a, b color.RGBA, t float64) color.RGBA {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return color.RGBA{
		R: uint8(float64(a.R) + (float64(b.R)-float64(a.R))*t),
		G: uint8(float64(a.G) + (float64(b.G)-float64(a.G))*t),
		B: uint8(float64(a.B) + (float64(b.B)-float64(a.B))*t),
		A: 255,
	}
}

// Palette256 builds a full 256-color RGB table from the theme's base 16 colors.
func (t Theme) Palette256() [256]color.RGBA {
	var out [256]color.RGBA
	for i := 0; i < 16; i++ {
		out[i] = ParseHex(t.Palette[i])
	}
	levels := [6]uint8{0, 95, 135, 175, 215, 255}
	idx := 16
	for _, r := range levels {
		for _, g := range levels {
			for _, b := range levels {
				out[idx] = color.RGBA{r, g, b, 255}
				idx++
			}
		}
	}
	for i := 0; i < 24; i++ {
		v := uint8(8 + i*10)
		out[232+i] = color.RGBA{v, v, v, 255}
	}
	return out
}
