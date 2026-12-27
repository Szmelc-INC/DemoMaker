package gallery

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Szmelc-INC/DemoMaker/internal/engine"
)

type entry struct {
	engine.Manifest
	Prefix string `json:"prefix"`
}

// WriteDemoREADME writes a GitHub-ready README.md for a single recorded demo.
func WriteDemoREADME(dir string, m engine.Manifest) error {
	var b strings.Builder
	title := m.Title
	if title == "" {
		title = m.Name
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if m.Description != "" {
		fmt.Fprintf(&b, "%s\n\n", m.Description)
	}
	fmt.Fprintf(&b, "**Terminal:** `%d×%d` · **Theme:** `%s` · **Duration:** `%.1fs`\n\n", m.Cols, m.Rows, m.Theme, m.Duration)
	if m.GIF != "" {
		fmt.Fprintf(&b, "![%s demo](%s)\n\n", m.Name, m.GIF)
	}
	if m.WebM != "" {
		fmt.Fprintf(&b, "<details><summary>HTML5 WebM video embed</summary>\n\n```html\n<video src=%q autoplay loop muted playsinline width=\"100%%\"></video>\n```\n\n</details>\n\n", m.WebM)
	}
	if m.Cast != "" {
		fmt.Fprintf(&b, "<details><summary>asciinema-player embed</summary>\n\n```html\n<div id=\"player\"></div>\n<script>\n  AsciinemaPlayer.create(%q, document.getElementById(\"player\"), { autoPlay: true, loop: true });\n</script>\n```\n\n</details>\n\n", m.Cast)
	}
	var shots []engine.ShotMeta
	for _, s := range m.Shots {
		if s.PNG != "" {
			shots = append(shots, s)
		}
	}
	if len(shots) > 0 {
		b.WriteString("## Screenshots\n\n")
		for i := 0; i < len(shots); i += 2 {
			if i+1 < len(shots) {
				s1, s2 := shots[i], shots[i+1]
				fmt.Fprintf(&b, "| %s | %s |\n| --- | --- |\n| ![%s](%s) | ![%s](%s) |\n\n",
					s1.Caption, s2.Caption, s1.Label, s1.PNG, s2.Label, s2.PNG)
			} else {
				s := shots[i]
				fmt.Fprintf(&b, "### %s\n![%s](%s)\n\n", s.Caption, s.Label, s.PNG)
			}
		}
	}
	return os.WriteFile(filepath.Join(dir, "README.md"), []byte(b.String()), 0o644)
}

// Build scans root for manifest.json files and generates index.html + README.md.
func Build(root string) (string, int, error) {
	var entries []entry
	singleManifest := filepath.Join(root, "manifest.json")
	if data, err := os.ReadFile(singleManifest); err == nil {
		var m engine.Manifest
		if err := json.Unmarshal(data, &m); err == nil {
			entries = append(entries, entry{Manifest: m, Prefix: ""})
			_ = WriteDemoREADME(root, m)
		}
	} else {
		matches, _ := filepath.Glob(filepath.Join(root, "*", "manifest.json"))
		sort.Strings(matches)
		for _, mf := range matches {
			data, err := os.ReadFile(mf)
			if err != nil {
				continue
			}
			var m engine.Manifest
			if err := json.Unmarshal(data, &m); err != nil {
				continue
			}
			rel := filepath.Base(filepath.Dir(mf))
			entries = append(entries, entry{Manifest: m, Prefix: rel + "/"})
			_ = WriteDemoREADME(filepath.Dir(mf), m)
		}
	}

	if len(entries) > 1 || (len(entries) == 1 && entries[0].Prefix != "") {
		var rm strings.Builder
		rm.WriteString("# DemoMaker · CLI & TUI Showcase\n\nGenerated automatically by [`Szmelc-INC/DemoMaker`](https://github.com/Szmelc-INC/DemoMaker).\n\n")
		rm.WriteString("| Demo | Preview | Duration | Shots | Cast |\n| --- | --- | ---: | ---: | --- |\n")
		for _, e := range entries {
			title := e.Title
			if title == "" {
				title = e.Name
			}
			prev := "—"
			if e.GIF != "" {
				prev = fmt.Sprintf("![%s](%s%s)", title, e.Prefix, e.GIF)
			}
			shotsN := 0
			for _, s := range e.Shots {
				if s.PNG != "" {
					shotsN++
				}
			}
			castLink := "—"
			if e.Cast != "" {
				castLink = fmt.Sprintf("[`%s`](%s%s)", e.Cast, e.Prefix, e.Cast)
			}
			fmt.Fprintf(&rm, "| [**%s**](%sREADME.md) | %s | %.1fs | %d | %s |\n",
				title, e.Prefix, prev, e.Duration, shotsN, castLink)
		}
		_ = os.WriteFile(filepath.Join(root, "README.md"), []byte(rm.String()), 0o644)
	}

	payload, _ := json.Marshal(entries)
	payloadStr := strings.ReplaceAll(string(payload), "</", `<\/`)

	html := fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>DemoMaker · Szmelc-INC Showcase</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/asciinema-player@3.9.0/dist/bundle/asciinema-player.css" />
<style>
  :root {
    --bg: #0c0e14; --surface: #151824; --surface-2: #1f2335; --border: #2c3148;
    --text: #e6eaf6; --muted: #8b93b0; --accent: #7aa2f7; --accent-2: #cba6f7;
  }
  * { box-sizing: border-box; }
  body { margin: 0; background: radial-gradient(circle at 12%% 0%%, #191d36 0%%, var(--bg) 52%%); color: var(--text); font: 15px/1.55 system-ui, -apple-system, Segoe UI, Roboto, sans-serif; min-height: 100vh; }
  header { padding: 24px 30px; border-bottom: 1px solid var(--border); display: flex; flex-wrap: wrap; gap: 16px; align-items: center; justify-content: space-between; }
  header h1 { margin: 0; font-size: 20px; letter-spacing: -0.02em; }
  header .sub { color: var(--muted); font-size: 13px; }
  .brand { color: var(--accent-2); font-family: ui-monospace, monospace; margin-right: 8px; }
  .layout { display: grid; grid-template-columns: 270px 1fr; max-width: 1500px; margin: 0 auto; min-height: calc(100vh - 78px); }
  nav { border-right: 1px solid var(--border); padding: 16px 12px; display: flex; flex-direction: column; gap: 6px; }
  .demo-btn { text-align: left; background: transparent; border: 1px solid transparent; color: var(--text); padding: 10px 12px; border-radius: 10px; cursor: pointer; transition: all 0.14s ease; }
  .demo-btn:hover { background: var(--surface); border-color: var(--border); }
  .demo-btn.active { background: linear-gradient(135deg, rgba(122,162,247,0.18), rgba(203,166,247,0.12)); border-color: var(--accent); }
  .demo-btn .name { font-weight: 600; display: block; font-size: 14px; }
  .demo-btn .meta { color: var(--muted); font-size: 12px; }
  main { padding: 26px 32px 64px; min-width: 0; }
  .title-row { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 12px; }
  .title-row h2 { margin: 0; font-size: 24px; }
  .chips { display: flex; flex-wrap: wrap; gap: 8px; margin: 14px 0 18px; }
  .chip { font-size: 12px; padding: 4px 10px; border-radius: 999px; background: var(--surface-2); border: 1px solid var(--border); color: var(--text); text-decoration: none; }
  .chip:hover { border-color: var(--accent); color: var(--accent); }
  .mode-tabs { display: inline-flex; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; padding: 3px; margin-bottom: 14px; }
  .mode-tabs button { background: transparent; border: none; color: var(--muted); padding: 6px 14px; border-radius: 7px; cursor: pointer; font-weight: 500; }
  .mode-tabs button.active { background: var(--surface-2); color: var(--text); }
  .stage { background: var(--surface); border: 1px solid var(--border); border-radius: 14px; padding: 16px; overflow: hidden; min-height: 220px; }
  .stage img, .stage video { width: 100%%; height: auto; border-radius: 8px; display: block; }
  .markers { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 14px; }
  .marker-pill { cursor: pointer; font-size: 12px; background: var(--surface-2); border: 1px solid var(--border); border-radius: 8px; padding: 5px 10px; color: var(--muted); }
  .marker-pill:hover { border-color: var(--accent-2); color: var(--text); }
  .marker-pill b { color: var(--accent-2); margin-right: 5px; }
  h3 { margin: 30px 0 14px; font-size: 16px; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(330px, 1fr)); gap: 18px; }
  .card { background: var(--surface); border: 1px solid var(--border); border-radius: 12px; overflow: hidden; cursor: pointer; transition: transform 0.14s ease, border-color 0.14s ease; }
  .card:hover { transform: translateY(-2px); border-color: var(--accent); }
  .card img { width: 100%%; height: auto; display: block; }
  .card .cap { padding: 10px 12px; font-size: 13px; color: var(--muted); display: flex; justify-content: space-between; gap: 8px; }
  .card .cap .idx { color: var(--accent); font-weight: 600; }
  #lightbox { position: fixed; inset: 0; background: rgba(7,8,14,0.93); display: none; align-items: center; justify-content: center; flex-direction: column; padding: 24px; z-index: 99; }
  #lightbox.open { display: flex; }
  #lightbox img { max-width: 95vw; max-height: 84vh; border-radius: 10px; box-shadow: 0 24px 80px rgba(0,0,0,0.7); }
  #lightbox .lb-cap { margin-top: 12px; color: var(--text); font-size: 14px; }
  @media (max-width: 820px) { .layout { grid-template-columns: 1fr; } nav { flex-direction: row; overflow-x: auto; border-right: none; border-bottom: 1px solid var(--border); } }
</style>
</head>
<body>
<header>
  <div>
    <h1><span class="brand">▓▒░</span>DemoMaker · CLI &amp; TUI Showcase</h1>
    <div class="sub">Szmelc-INC · Human-paced asciinema casts, chapter markers, GIF/WebM &amp; pretty PNG screenshots</div>
  </div>
  <div class="sub">%d demo(s)</div>
</header>
<div class="layout">
  <nav id="nav"></nav>
  <main id="main"></main>
</div>
<div id="lightbox" onclick="closeLb()"><img id="lb-img" alt="" /><div class="lb-cap" id="lb-cap"></div></div>
<script src="https://cdn.jsdelivr.net/npm/asciinema-player@3.9.0/dist/bundle/asciinema-player.min.js"></script>
<script>
const DEMOS = %s;
let activeIdx = 0, activeMode = 'auto', lbShots = [], lbIdx = 0, currentPlayer = null;
function esc(s) { return String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
function renderNav() {
  document.getElementById('nav').innerHTML = DEMOS.map((d, i) =>
    '<button class="demo-btn '+(i===activeIdx?'active':'')+'" onclick="selectDemo('+i+')">'
    + '<span class="name">'+esc(d.title||d.name)+'</span>'
    + '<span class="meta">'+d.duration+'s · '+(d.shots||[]).length+' shots · '+esc(d.cols)+'×'+esc(d.rows)+'</span></button>'
  ).join('');
}
function seekTo(sec) {
  if (currentPlayer && typeof currentPlayer.seek === 'function') { currentPlayer.seek(sec); }
}
function renderMain() {
  const d = DEMOS[activeIdx]; if (!d) return;
  const p = d.prefix || '';
  const hasCast = !!d.cast, hasWebm = !!d.webm, hasGif = !!d.gif;
  let mode = activeMode;
  if (mode === 'auto') mode = (typeof AsciinemaPlayer !== 'undefined' && hasCast) ? 'cast' : (hasWebm ? 'webm' : (hasGif ? 'gif' : 'cast'));
  const dl = [];
  if (hasCast) dl.push('<a class="chip" href="'+esc(p+d.cast)+'" download>⬇ .cast</a>');
  if (hasGif) dl.push('<a class="chip" href="'+esc(p+d.gif)+'" download>⬇ .gif</a>');
  if (hasWebm) dl.push('<a class="chip" href="'+esc(p+d.webm)+'" download>⬇ .webm</a>');
  if (d.mp4) dl.push('<a class="chip" href="'+esc(p+d.mp4)+'" download>⬇ .mp4</a>');
  const shots = (d.shots || []).filter(s => s.png);
  lbShots = shots.map(s => ({ src: p + s.png, cap: s.index + '. ' + (s.caption || s.label) }));
  document.getElementById('main').innerHTML =
    '<div class="title-row"><h2>'+esc(d.title||d.name)+'</h2><span class="sub">'+esc(d.theme)+' · '+d.cols+'×'+d.rows+' · '+d.duration+'s</span></div>'
    + (d.description ? '<p style="color:var(--muted);margin:6px 0 0">'+esc(d.description)+'</p>' : '')
    + '<div class="chips">'+dl.join('')+'</div>'
    + '<div class="mode-tabs">'
    + (hasCast ? '<button class="'+(mode==='cast'?'active':'')+'" onclick="setMode(\'cast\')">asciinema</button>' : '')
    + (hasWebm ? '<button class="'+(mode==='webm'?'active':'')+'" onclick="setMode(\'webm\')">WebM</button>' : '')
    + (hasGif ? '<button class="'+(mode==='gif'?'active':'')+'" onclick="setMode(\'gif\')">GIF</button>' : '')
    + '</div><div class="stage" id="stage"></div>'
    + ((d.markers||[]).length ? '<div class="markers">'+d.markers.map(m => '<button class="marker-pill" onclick="seekTo('+m.time+')"><b>'+m.time+'s</b>'+esc(m.label)+'</button>').join('')+'</div>' : '')
    + (shots.length ? '<h3>Screenshots ('+shots.length+')</h3><div class="grid">'+shots.map((s,i) =>
      '<div class="card" onclick="openLb('+i+')"><img loading="lazy" src="'+esc(p+s.png)+'" alt="'+esc(s.label)+'" />'
      + '<div class="cap"><span>'+esc(s.caption||s.label)+'</span><span class="idx">#'+s.index+'</span></div></div>'
    ).join('')+'</div>' : '');
  const stage = document.getElementById('stage');
  currentPlayer = null;
  if (mode === 'cast' && hasCast) {
    if (typeof AsciinemaPlayer !== 'undefined') {
      currentPlayer = AsciinemaPlayer.create(p + d.cast, stage, { autoPlay: true, loop: true, idleTimeLimit: 3, fit: 'width' });
    } else {
      stage.innerHTML = '<p style="color:var(--muted)">asciinema-player CDN unavailable offline. Use WebM/GIF tab or serve locally. <a href="'+esc(p+d.cast)+'" style="color:var(--accent)">Download '+esc(d.cast)+'</a></p>';
    }
  } else if (mode === 'webm' && hasWebm) {
    stage.innerHTML = '<video src="'+esc(p+d.webm)+'" autoplay loop muted playsinline controls></video>';
  } else if (mode === 'gif' && hasGif) {
    stage.innerHTML = '<img src="'+esc(p+d.gif)+'" alt="'+esc(d.name)+'" />';
  }
}
function selectDemo(i) { activeIdx = i; renderNav(); renderMain(); }
function setMode(m) { activeMode = m; renderMain(); }
function openLb(i) { lbIdx = i; const s = lbShots[i]; if (!s) return; document.getElementById('lb-img').src = s.src; document.getElementById('lb-cap').textContent = s.cap; document.getElementById('lightbox').classList.add('open'); }
function closeLb() { document.getElementById('lightbox').classList.remove('open'); }
document.addEventListener('keydown', e => {
  if (!document.getElementById('lightbox').classList.contains('open')) return;
  if (e.key === 'Escape') closeLb();
  if (e.key === 'ArrowRight') openLb((lbIdx + 1) %% lbShots.length);
  if (e.key === 'ArrowLeft') openLb((lbIdx - 1 + lbShots.length) %% lbShots.length);
});
renderNav(); renderMain();
</script>
</body>
</html>
`, len(entries), payloadStr)

	out := filepath.Join(root, "index.html")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", 0, err
	}
	return out, len(entries), os.WriteFile(out, []byte(html), 0o644)
}
