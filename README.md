# DemoMaker

**Automated, human-paced CLI & TUI demo recorder, pretty PNG visualizer, and showcase generator** — built in **Go** for the [Szmelc-INC](https://github.com/Szmelc-INC) ecosystem.

Run `demomaker` without arguments on a terminal to open the interactive **TUI**, or drive everything from the scriptable **CLI**.

| TUI — Tapes & Timeline | TUI — Live Themes |
| --- | --- |
| ![DemoMaker TUI Tapes](docs/tui-tapes.png) | ![DemoMaker TUI Themes](docs/tui-themes.png) |

| Sample Shot — `szmelc` OS Dashboard | Sample Shot — `szmelc` Hardware |
| --- | --- |
| ![szmelc OS Dashboard](docs/example-szmelc.png) | ![szmelc Hardware](docs/example-hardware.png) |

---

## Features

- **Native Go single binary** — Bubble Tea + Lip Gloss TUI, Cobra CLI, pure-Go VT & PNG renderer (`charmbracelet/x/vt` + `golang.org/x/image/font/opentype`) with **zero Python dependency**.
- **Smart human pacing** — named presets (`turbo`, `fast`, `normal`, `cinematic`, `slow`), **burst typing** (fast through words/flags with natural micro-pauses before spaces/pipes/slashes), optional `typo_rate` + backspace corrections, fast nav bursts, and explicit **`hold`** pauses (2–3s) so viewers actually absorb every screen.
- **Full `asciinema` recordings** — `asciicast-v3` (or `v2`) with **chapter markers** (`"m"` events) injected right at every screenshot.
- **Gallery-ready PNG screenshots** — 24-bit truecolor, 256-color, bold/italic/faint/underline/strikethrough/reverse, pixel-exact block elements, automatic multi-font glyph fallback (`sfnt`), SDF-antialiased rounded corners, macOS traffic lights, diagonal gradient backdrop, soft drop shadow, badge pill, caption, and watermark.
- **10 built-in themes** — `catppuccin-mocha`, `tokyo-night`, `dracula`, `gruvbox-dark`, `nord`, `kanagawa`, `github-dark`, `one-dark`, `monokai`, `solarized-dark`.
- **Exports & Showcase** — GIF (`agg`), WebM / MP4 (`ffmpeg`), per-demo & master `README.md`, `manifest.json`, and standalone `index.html` with `asciinema-player`, **clickable chapter markers**, WebM/GIF tabs, and screenshot lightbox.
- **Isolated & safe** — private `TMUX_TMPDIR` (0700) and `NO_TMUX=1` so recordings never disturb your active tmux session.

---

## Install & Build

```bash
git clone https://github.com/Szmelc-INC/DemoMaker.git
cd DemoMaker
make build
# optional: install to ~/.local/bin
make install
```

Runtime requirements: `asciinema`, `tmux`, optional `agg` (GIF), `ffmpeg` (WebM/MP4).

---

## CLI Usage

```bash
demomaker                         # Open the interactive TUI (F9 Tapes / F10 Demos / F11 Tools / F12 Themes)
demomaker check                   # Audit recorders, fonts, and target apps
demomaker list                    # List tapes with status, pacing, est. duration, and shot count
demomaker validate                # Validate all tape files

demomaker record szmelc           # Record a single demo (full tour!)
demomaker record szmelc --pace cinematic --theme tokyo-night --mp4
demomaker suite                   # Record all ready tapes and build demos/index.html
demomaker suite --only szmelc,agentic,tesserae

demomaker quick "szmelc list --no-color" "agentic status --no-color" --name overview --hold 2.5
szmelc list | demomaker shot -o list.png --trim --title "szmelc list"

demomaker new my-app              # Scaffold a new TOML tape
demomaker export demos/szmelc/szmelc.cast --webm --mp4
demomaker gallery demos/          # Rebuild index.html & README.md
```

### Zsh Integration

```zsh
source /path/to/DemoMaker/demomaker.zsh
```

Aliases: `autodemo`, `pokaz` (`quick`), `demo-rec`, `demo-suite`, `demo-shot`, `demo-pretty`, `demo-list`, `demo-check`, `demo-gallery`.

---

## TUI Key Bindings

| Key | Action |
| --- | --- |
| `F9` / `1` | Tapes list & step timeline preview |
| `F10` / `2` | Recorded demos, export sizes & screenshots |
| `F11` / `3` | Tools & dependency check |
| `F12` / `4` | Live theme palette swatches & preview |
| `Tab` / `S-Tab` | Cycle sections |
| `↑` / `↓` / `j` / `k` | Navigate |
| `/` | Filter current list |
| `r` / `Enter` | Record selected tape (live progress view, `Esc` cancels) |
| `a` | Record all ready tapes |
| `s` | Re-render PNG screenshots from saved `.ansi` (instant) |
| `e` | Export GIF & WebM from `.cast` |
| `g` | Rebuild `index.html` & `README.md` |
| `o` | Open `demos/index.html` |
| `?` / `F1` | Help overlay |
| `q` / `Ctrl+C` | Quit |

---

## Tape Format (`tapes/*.toml`)

```toml
name = "szmelc"
title = "szmelc — Szmelc Core Full Tour"
cols = 118
rows = 34
theme = "catppuccin-mocha"
idle_time_limit = 4.0
requires = ["szmelc"]

[human]
pace = "fast"        # turbo | fast | normal | cinematic | slow
burst = true         # snappy words with micro-pauses on separators
typo_rate = 0.0      # optional typo + backspace simulation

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
cmd = "szmelc"
wait_for = "SZMELC CORE"
settle = 0.5         # brief wait before screenshot
shot = "apps-overview"
caption = "F9 ◆ Apps — installed & available Szmelc software"
hold = 2.4           # keep view visible so viewers can read it!

[[step]]
keys = ["Down", "Down", "Down", "Down"]
gap = 0.13           # fast movement
hold = 2.0           # slow down to inspect
shot = "browse-apps"
caption = "Fast navigation, lingering on result"
```

---

## License

MIT © [Szmelc-INC](https://github.com/Szmelc-INC)
