package render

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/Szmelc-INC/DemoMaker/internal/themes"
)

// Style configures visual styling for rendered terminal PNG screenshots.
type Style struct {
	Theme       string
	FontSize    int
	LineHeight  float64
	PaddingX    int
	PaddingY    int
	MarginX     int
	MarginY     int
	CornerRad   int
	Chrome      string // macos | minimal | none
	Shadow      bool
	Transparent bool
	BoldBright  bool
	TrimBlank   bool
	FontPath    string
	Title       string
	Badge       string
	Caption     string
	Watermark   string
}

// DefaultStyle returns a clean gallery-ready macOS-framed screenshot style.
func DefaultStyle() Style {
	return Style{
		Theme:      "catppuccin-mocha",
		FontSize:   15,
		LineHeight: 1.32,
		PaddingX:   24,
		PaddingY:   20,
		MarginX:    56,
		MarginY:    48,
		CornerRad:  14,
		Chrome:     "macos",
		Shadow:     true,
	}
}

var regularCandidates = []string{
	"/usr/share/fonts/TTF/JetBrainsMonoNerdFontMono-Regular.ttf",
	"/usr/share/fonts/TTF/JetBrainsMonoNerdFont-Regular.ttf",
	"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
	"/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
	"/usr/share/fonts/liberation/LiberationMono-Regular.ttf",
}

var boldCandidates = []string{
	"/usr/share/fonts/TTF/JetBrainsMonoNerdFontMono-Bold.ttf",
	"/usr/share/fonts/TTF/JetBrainsMonoNerdFont-Bold.ttf",
	"/usr/share/fonts/TTF/DejaVuSansMono-Bold.ttf",
	"/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf",
	"/usr/share/fonts/liberation/LiberationMono-Bold.ttf",
}

var italicCandidates = []string{
	"/usr/share/fonts/TTF/JetBrainsMonoNerdFontMono-Italic.ttf",
	"/usr/share/fonts/TTF/JetBrainsMonoNerdFont-Italic.ttf",
	"/usr/share/fonts/TTF/DejaVuSansMono-Oblique.ttf",
}

var fallbackCandidates = []string{
	"/usr/share/fonts/TTF/Hack-Regular.ttf",
	"/usr/share/fonts/Adwaita/AdwaitaMono-Regular.ttf",
	"/usr/share/fonts/TTF/DejaVuSansMono.ttf",
	"/usr/share/fonts/TTF/DejaVuSans.ttf",
	"/usr/share/fonts/noto/NotoSansSymbols-Regular.ttf",
	"/usr/share/fonts/noto/NotoSansSymbols2-Regular.ttf",
}

type cachedFont struct {
	sf *sfnt.Font
}

var (
	fontCacheMu sync.Mutex
	fontCache   = map[string]*cachedFont{}
)

func loadSFNT(path string) (*sfnt.Font, error) {
	fontCacheMu.Lock()
	defer fontCacheMu.Unlock()
	if c, ok := fontCache[path]; ok {
		return c.sf, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sf, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	fontCache[path] = &cachedFont{sf: sf}
	return sf, nil
}

func firstExisting(custom string, list []string) string {
	if custom != "" {
		if _, err := os.Stat(custom); err == nil {
			return custom
		}
	}
	for _, p := range list {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

type faceEntry struct {
	sf   *sfnt.Font
	face font.Face
}

type fontPicker struct {
	reg       faceEntry
	bold      faceEntry
	italic    faceEntry
	fallbacks []faceEntry
	cache     map[rune]font.Face
	buf       sfnt.Buffer
}

func newFace(path string, size float64) (faceEntry, error) {
	sf, err := loadSFNT(path)
	if err != nil {
		return faceEntry{}, err
	}
	f, err := opentype.NewFace(sf, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return faceEntry{}, err
	}
	return faceEntry{sf: sf, face: f}, nil
}

func newFontPicker(size float64, custom string) *fontPicker {
	fp := &fontPicker{cache: map[rune]font.Face{}}
	regPath := firstExisting(custom, regularCandidates)
	if regPath != "" {
		if fe, err := newFace(regPath, size); err == nil {
			fp.reg = fe
		}
	}
	if fp.reg.face == nil {
		fp.reg.face = basicfont.Face7x13
	}
	if bp := firstExisting("", boldCandidates); bp != "" {
		if fe, err := newFace(bp, size); err == nil {
			fp.bold = fe
		}
	}
	if fp.bold.face == nil {
		fp.bold = fp.reg
	}
	if ip := firstExisting("", italicCandidates); ip != "" {
		if fe, err := newFace(ip, size); err == nil {
			fp.italic = fe
		}
	}
	if fp.italic.face == nil {
		fp.italic = fp.reg
	}
	for _, p := range fallbackCandidates {
		if p == regPath {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if fe, err := newFace(p, size); err == nil {
			fp.fallbacks = append(fp.fallbacks, fe)
		}
	}
	return fp
}

func (fp *fontPicker) close() {
	seen := map[font.Face]bool{}
	for _, fe := range append([]faceEntry{fp.reg, fp.bold, fp.italic}, fp.fallbacks...) {
		if fe.face != nil && !seen[fe.face] && fe.face != basicfont.Face7x13 {
			seen[fe.face] = true
			_ = fe.face.Close()
		}
	}
}

func (fp *fontPicker) hasRune(fe faceEntry, r rune) bool {
	if fe.sf == nil {
		return true
	}
	idx, err := fe.sf.GlyphIndex(&fp.buf, r)
	return err == nil && idx != 0
}

func (fp *fontPicker) pick(s string, bold, italic bool) font.Face {
	base := fp.reg
	if bold {
		base = fp.bold
	} else if italic {
		base = fp.italic
	}
	runes := []rune(s)
	if len(runes) != 1 {
		return base.face
	}
	r := runes[0]
	if r < 0x00FF || (r >= 0x2500 && r <= 0x257F) {
		return base.face
	}
	if fp.hasRune(base, r) {
		return base.face
	}
	if cached, ok := fp.cache[r]; ok {
		return cached
	}
	for _, fb := range fp.fallbacks {
		if fp.hasRune(fb, r) {
			fp.cache[r] = fb.face
			return fb.face
		}
	}
	fp.cache[r] = base.face
	return base.face
}

// resolveColor converts an ultraviolet cell color into RGBA using the theme palette.
func resolveColor(c color.Color, fallback color.RGBA, pal [256]color.RGBA, isFg, bold, boldBright bool) color.RGBA {
	if c == nil {
		return fallback
	}
	// Check indexed colors from x/ansi if exposed via interface
	if idx, ok := c.(interface{ Index() uint8 }); ok {
		i := idx.Index()
		if isFg && bold && boldBright && i < 8 {
			i += 8
		}
		return pal[i]
	}
	r, g, b, a := c.RGBA()
	if a == 0 {
		return fallback
	}
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
}

func fillRect(dst *image.RGBA, x, y, w, h int, c color.RGBA) {
	rect := image.Rect(x, y, x+w, y+h).Intersect(dst.Bounds())
	if rect.Empty() {
		return
	}
	draw.Draw(dst, rect, &image.Uniform{c}, image.Point{}, draw.Src)
}

func blendRectOver(dst *image.RGBA, x, y, w, h int, c color.RGBA) {
	rect := image.Rect(x, y, x+w, y+h).Intersect(dst.Bounds())
	if rect.Empty() {
		return
	}
	draw.Draw(dst, rect, &image.Uniform{c}, image.Point{}, draw.Over)
}

// drawBlockElement draws block characters with zero seams.
func drawBlockElement(dst *image.RGBA, r rune, x, y, cw, ch int, fg color.RGBA) bool {
	switch {
	case r == '█':
		fillRect(dst, x, y, cw, ch, fg)
		return true
	case r == '▀':
		fillRect(dst, x, y, cw, ch/2, fg)
		return true
	case r == '▄':
		fillRect(dst, x, y+ch/2, cw, ch-ch/2, fg)
		return true
	case r == '▌':
		fillRect(dst, x, y, cw/2, ch, fg)
		return true
	case r == '▐':
		fillRect(dst, x+cw/2, y, cw-cw/2, ch, fg)
		return true
	case r >= 0x2581 && r <= 0x2587: // ▁..▇
		bh := int(math.Round(float64(ch) * float64(r-0x2580) / 8.0))
		if bh < 1 {
			bh = 1
		}
		fillRect(dst, x, y+ch-bh, cw, bh, fg)
		return true
	case r >= 0x2589 && r <= 0x258F: // ▉..▏
		bw := int(math.Round(float64(cw) * float64(0x2590-r) / 8.0))
		if bw < 1 {
			bw = 1
		}
		fillRect(dst, x, y, bw, ch, fg)
		return true
	}
	return false
}

// signedDistRoundedRect returns signed distance to a rounded box centered at origin.
func signedDistRoundedRect(px, py, hw, hh, r float64) float64 {
	ax := math.Abs(px) - (hw - r)
	ay := math.Abs(py) - (hh - r)
	ox := math.Max(ax, 0)
	oy := math.Max(ay, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(ax, ay), 0) - r
}

func makeGradientBackdrop(w, h int, th themes.Theme) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	c1 := themes.ParseHex(th.BackdropA)
	c2 := themes.ParseHex(th.BackdropB)
	fw := float64(max(1, w-1))
	fh := float64(max(1, h-1))
	for y := 0; y < h; y++ {
		ty := float64(y) / fh
		rowOff := y * img.Stride
		for x := 0; x < w; x++ {
			t := 0.55*(float64(x)/fw) + 0.45*ty
			c := themes.Blend(c1, c2, t)
			i := rowOff + x*4
			img.Pix[i] = c.R
			img.Pix[i+1] = c.G
			img.Pix[i+2] = c.B
			img.Pix[i+3] = 255
		}
	}
	return img
}

func drawAACircle(dst *image.RGBA, cx, cy, r float64, c color.RGBA) {
	x0 := int(math.Floor(cx - r - 2))
	x1 := int(math.Ceil(cx + r + 2))
	y0 := int(math.Floor(cy - r - 2))
	y1 := int(math.Ceil(cy + r + 2))
	b := dst.Bounds()
	for y := y0; y <= y1; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := x0; x <= x1; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			d := math.Hypot(float64(x)-cx, float64(y)-cy) - r
			if d >= 1 {
				continue
			}
			cov := 1.0
			if d > -1 {
				cov = 0.5 - d*0.5
			}
			if cov <= 0 {
				continue
			}
			srcA := float64(c.A) / 255.0 * cov
			invA := 1.0 - srcA
			i := dst.PixOffset(x, y)
			dst.Pix[i] = uint8(float64(c.R)*srcA + float64(dst.Pix[i])*invA)
			dst.Pix[i+1] = uint8(float64(c.G)*srcA + float64(dst.Pix[i+1])*invA)
			dst.Pix[i+2] = uint8(float64(c.B)*srcA + float64(dst.Pix[i+2])*invA)
			dst.Pix[i+3] = uint8(math.Min(255, srcA*255+float64(dst.Pix[i+3])*invA))
		}
	}
}

func drawPill(dst *image.RGBA, x, y, w, h int, rad float64, fill, border color.RGBA) {
	hw := float64(w) / 2
	hh := float64(h) / 2
	cx := float64(x) + hw
	cy := float64(y) + hh
	for py := y - 1; py <= y+h; py++ {
		for px := x - 1; px <= x+w; px++ {
			if px < 0 || py < 0 || px >= dst.Bounds().Max.X || py >= dst.Bounds().Max.Y {
				continue
			}
			d := signedDistRoundedRect(float64(px)-cx+0.5, float64(py)-cy+0.5, hw, hh, rad)
			if d > 1 {
				continue
			}
			var col color.RGBA
			if d > -1.2 {
				col = border
			} else {
				col = fill
			}
			cov := 1.0
			if d > -0.5 {
				cov = math.Max(0, 0.5-d)
			}
			srcA := float64(col.A) / 255.0 * cov
			invA := 1.0 - srcA
			i := dst.PixOffset(px, py)
			dst.Pix[i] = uint8(float64(col.R)*srcA + float64(dst.Pix[i])*invA)
			dst.Pix[i+1] = uint8(float64(col.G)*srcA + float64(dst.Pix[i+1])*invA)
			dst.Pix[i+2] = uint8(float64(col.B)*srcA + float64(dst.Pix[i+2])*invA)
			dst.Pix[i+3] = 255
		}
	}
}

func drawText(dst *image.RGBA, f faceEntry, text string, x, y int, col color.RGBA) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: f.face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

func measureText(f font.Face, text string) int {
	return font.MeasureString(f, text).Ceil()
}

// RenderANSI parses raw ANSI terminal text through charmbracelet/x/vt and writes a crisp PNG.
func RenderANSI(ansiText, outPath string, cols, rows int, st Style) error {
	if cols <= 0 {
		cols = 110
	}
	if rows <= 0 {
		rows = 32
	}
	if st.FontSize <= 0 {
		st.FontSize = 15
	}
	if st.LineHeight <= 0 {
		st.LineHeight = 1.32
	}
	if st.Chrome == "" {
		st.Chrome = "macos"
	}
	th, err := themes.Get(st.Theme)
	if err != nil {
		return err
	}
	pal := th.Palette256()
	defBg := themes.ParseHex(th.Bg)
	defFg := themes.ParseHex(th.Fg)
	chromeBg := themes.ParseHex(th.ChromeBg)
	chromeBorder := themes.ParseHex(th.ChromeBorder)
	titleFg := themes.ParseHex(th.TitleFg)
	mutedFg := themes.ParseHex(th.MutedFg)

	// Strip trailing line endings emitted by tmux capture-pane so row 0 isn't scrolled off.
	trimmed := strings.TrimRight(ansiText, "\r\n")
	norm := strings.ReplaceAll(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n", "\r\n")

	emu := vt.NewSafeEmulator(cols, rows)
	_, _ = emu.Write([]byte(norm))

	usedCols, usedRows := cols, rows
	if st.TrimBlank {
		lastRow := -1
		maxCol := 0
		for r := 0; r < rows; r++ {
			rowLast := -1
			for c := 0; c < cols; c++ {
				cell := emu.CellAt(c, r)
				if cell == nil {
					continue
				}
				if (cell.Content != "" && cell.Content != " ") || cell.Style.Bg != nil {
					rowLast = c
				}
			}
			if rowLast >= 0 {
				lastRow = r
				if rowLast+1 > maxCol {
					maxCol = rowLast + 1
				}
			}
		}
		if lastRow >= 0 {
			usedRows = min(rows, lastRow+1)
			usedCols = max(min(cols, maxCol+2), min(cols, 42))
		} else {
			usedRows = 1
			usedCols = min(cols, 42)
		}
	}

	picker := newFontPicker(float64(st.FontSize), st.FontPath)
	defer picker.close()
	uiPicker := newFontPicker(math.Max(12, float64(st.FontSize)*0.85), st.FontPath)
	defer uiPicker.close()
	capPicker := newFontPicker(math.Max(12, float64(st.FontSize)*0.86), st.FontPath)
	defer capPicker.close()

	cw := max(1, int(math.Round(float64(picker.reg.face.Metrics().Height.Ceil())*0.50)))
	if adv, ok := picker.reg.face.GlyphAdvance('M'); ok {
		cw = max(1, int(math.Round(float64(adv)/64.0)))
	}
	ascent := picker.reg.face.Metrics().Ascent.Ceil()
	descent := picker.reg.face.Metrics().Descent.Ceil()
	naturalH := ascent + descent
	ch := max(naturalH, int(math.Round(float64(st.FontSize)*st.LineHeight)))
	baselineY := (ch-naturalH)/2 + ascent

	termW := usedCols*cw + st.PaddingX*2
	termH := usedRows*ch + st.PaddingY*2

	headerH := 0
	switch st.Chrome {
	case "macos":
		headerH = max(38, int(math.Round(float64(st.FontSize)*2.45)))
	case "minimal":
		headerH = max(28, int(math.Round(float64(st.FontSize)*1.8)))
	}

	winW := termW
	winH := headerH + termH
	win := image.NewRGBA(image.Rect(0, 0, winW, winH))
	fillRect(win, 0, 0, winW, winH, defBg)

	if headerH > 0 {
		fillRect(win, 0, 0, winW, headerH, chromeBg)
		fillRect(win, 0, headerH-1, winW, 1, chromeBorder)

		uiAsc := uiPicker.bold.face.Metrics().Ascent.Ceil()
		uiDesc := uiPicker.bold.face.Metrics().Descent.Ceil()
		titleY := (headerH-(uiAsc+uiDesc))/2 + uiAsc

		if st.Chrome == "macos" {
			dotR := math.Max(5.2, float64(st.FontSize)*0.36)
			dotY := float64(headerH) / 2.0
			dotX0 := float64(max(18, st.PaddingX-2))
			dotGap := dotR*3.0 + 2.0
			drawAACircle(win, dotX0, dotY, dotR, themes.ParseHex(th.RedDot))
			drawAACircle(win, dotX0+dotGap, dotY, dotR, themes.ParseHex(th.YellowDot))
			drawAACircle(win, dotX0+dotGap*2, dotY, dotR, themes.ParseHex(th.GreenDot))
			if st.Title != "" {
				tw := measureText(uiPicker.bold.face, st.Title)
				tx := max(int(dotX0+dotGap*3+8), (winW-tw)/2)
				drawText(win, uiPicker.bold, st.Title, tx, titleY, titleFg)
			}
		} else if st.Title != "" {
			drawText(win, uiPicker.bold, st.Title, st.PaddingX, titleY, titleFg)
		}

		if st.Badge != "" {
			bw := measureText(capPicker.reg.face, st.Badge)
			bh := capPicker.reg.face.Metrics().Ascent.Ceil() + capPicker.reg.face.Metrics().Descent.Ceil()
			px, py := 10, 4
			pw := bw + px*2
			ph := bh + py*2
			bx0 := winW - st.PaddingX - pw
			by0 := (headerH - ph) / 2
			pillFill := defBg
			pillFill.A = 230
			drawPill(win, bx0, by0, pw, ph, float64(ph)/2, pillFill, chromeBorder)
			drawText(win, capPicker.reg, st.Badge, bx0+px, by0+py+capPicker.reg.face.Metrics().Ascent.Ceil(), mutedFg)
		}
	}

	ox := st.PaddingX
	oy := headerH + st.PaddingY

	// Pass 1: cell backgrounds
	for r := 0; r < usedRows; r++ {
		y := oy + r*ch
		for c := 0; c < usedCols; c++ {
			cell := emu.CellAt(c, r)
			if cell == nil {
				continue
			}
			bold := cell.Style.Attrs&uv.AttrBold != 0
			rev := cell.Style.Attrs&uv.AttrReverse != 0
			fg := resolveColor(cell.Style.Fg, defFg, pal, true, bold, st.BoldBright)
			bg := resolveColor(cell.Style.Bg, defBg, pal, false, false, false)
			if rev {
				fg, bg = bg, fg
			}
			_ = fg
			if bg != defBg {
				fillRect(win, ox+c*cw, y, cw, ch, bg)
			}
		}
	}

	// Pass 2: glyphs, blocks, underline, strikethrough
	for r := 0; r < usedRows; r++ {
		y := oy + r*ch
		for c := 0; c < usedCols; c++ {
			cell := emu.CellAt(c, r)
			if cell == nil || cell.Width == 0 {
				continue
			}
			g := cell.Content
			if g == "" || g == " " {
				continue
			}
			bold := cell.Style.Attrs&uv.AttrBold != 0
			faint := cell.Style.Attrs&uv.AttrFaint != 0
			ital := cell.Style.Attrs&uv.AttrItalic != 0
			rev := cell.Style.Attrs&uv.AttrReverse != 0
			strike := cell.Style.Attrs&uv.AttrStrikethrough != 0

			fg := resolveColor(cell.Style.Fg, defFg, pal, true, bold, st.BoldBright)
			bg := resolveColor(cell.Style.Bg, defBg, pal, false, false, false)
			if rev {
				fg, bg = bg, fg
			}
			if faint {
				fg = themes.Blend(fg, bg, 0.45)
			}

			x := ox + c*cw
			runes := []rune(g)
			if len(runes) == 1 && drawBlockElement(win, runes[0], x, y, cw, ch, fg) {
				// drawn pixel-exact
			} else {
				face := picker.pick(g, bold, ital)
				dr := &font.Drawer{
					Dst:  win,
					Src:  image.NewUniform(fg),
					Face: face,
					Dot:  fixed.P(x, y+baselineY),
				}
				dr.DrawString(g)
			}

			if cell.Style.Underline != uv.UnderlineNone {
				uy := y + ch - max(2, st.FontSize/8)
				fillRect(win, x, uy, cw, 1, fg)
			}
			if strike {
				fillRect(win, x, y+ch/2, cw, 1, fg)
			}
		}
	}

	// Build outer canvas with gradient backdrop, soft drop shadow, rounded window mask & hairline border
	capH := 0
	if st.Caption != "" {
		capH = max(34, int(math.Round(float64(st.FontSize)*2.15)))
	}

	canvasW := winW + st.MarginX*2
	canvasH := winH + st.MarginY*2 + capH
	var canvas *image.RGBA
	if st.MarginX > 0 || st.MarginY > 0 || st.Shadow || capH > 0 {
		if st.Transparent {
			canvas = image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
		} else {
			canvas = makeGradientBackdrop(canvasW, canvasH, th)
		}
	} else {
		canvas = image.NewRGBA(image.Rect(0, 0, winW, winH))
		canvasW, canvasH = winW, winH
	}

	wx, wy := st.MarginX, st.MarginY
	rad := float64(st.CornerRad)
	hw, hh := float64(winW)/2.0, float64(winH)/2.0

	// Soft analytic SDF drop shadow
	if st.Shadow && (st.MarginX > 0 || st.MarginY > 0) {
		shOffY := 14.0
		shSpread := 30.0
		cx := float64(wx) + hw
		cy := float64(wy) + hh + shOffY
		for y := max(0, wy-int(shSpread)); y < min(canvasH, wy+winH+int(shSpread+shOffY)); y++ {
			for x := max(0, wx-int(shSpread)); x < min(canvasW, wx+winW+int(shSpread)); x++ {
				d := signedDistRoundedRect(float64(x)-cx+0.5, float64(y)-cy+0.5, hw, hh, rad)
				if d > shSpread {
					continue
				}
				var a float64
				if d <= 0 {
					a = 0.56
				} else {
					t := 1.0 - d/shSpread
					a = 0.56 * t * t * t
				}
				inv := 1.0 - a
				i := canvas.PixOffset(x, y)
				canvas.Pix[i] = uint8(float64(canvas.Pix[i]) * inv)
				canvas.Pix[i+1] = uint8(float64(canvas.Pix[i+1]) * inv)
				canvas.Pix[i+2] = uint8(float64(canvas.Pix[i+2]) * inv)
				canvas.Pix[i+3] = uint8(math.Min(255, a*255+float64(canvas.Pix[i+3])*inv))
			}
		}
	}

	// Composite rounded window + crisp 1px border over canvas
	for y := 0; y < winH; y++ {
		for x := 0; x < winW; x++ {
			d := signedDistRoundedRect(float64(x)-hw+0.5, float64(y)-hh+0.5, hw, hh, rad)
			if d > 1.0 {
				continue
			}
			cov := 1.0
			if d > -0.5 {
				cov = math.Max(0, 0.5-d)
			}
			si := win.PixOffset(x, y)
			r, g, b := float64(win.Pix[si]), float64(win.Pix[si+1]), float64(win.Pix[si+2])
			// subtle 1px inner border
			if rad > 0 && d > -1.3 && d <= 0.4 {
				bt := 0.85
				r = r*(1-bt) + float64(chromeBorder.R)*bt
				g = g*(1-bt) + float64(chromeBorder.G)*bt
				b = b*(1-bt) + float64(chromeBorder.B)*bt
			}
			di := canvas.PixOffset(wx+x, wy+y)
			inv := 1.0 - cov
			canvas.Pix[di] = uint8(r*cov + float64(canvas.Pix[di])*inv)
			canvas.Pix[di+1] = uint8(g*cov + float64(canvas.Pix[di+1])*inv)
			canvas.Pix[di+2] = uint8(b*cov + float64(canvas.Pix[di+2])*inv)
			canvas.Pix[di+3] = uint8(math.Min(255, cov*255+float64(canvas.Pix[di+3])*inv))
		}
	}

	if st.Caption != "" {
		cwText := measureText(capPicker.reg.face, st.Caption)
		cAsc := capPicker.reg.face.Metrics().Ascent.Ceil()
		cDesc := capPicker.reg.face.Metrics().Descent.Ceil()
		cx := (canvasW - cwText) / 2
		cy := wy + winH + (capH-(cAsc+cDesc))/2 + cAsc + 2
		drawText(canvas, capPicker.reg, st.Caption, cx, cy, titleFg)
	}

	if st.Watermark != "" {
		ww := measureText(capPicker.reg.face, st.Watermark)
		drawText(canvas, capPicker.reg, st.Watermark, canvasW-st.MarginX-ww, canvasH-max(14, st.MarginY/2), mutedFg)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, canvas); err != nil {
		return fmt.Errorf("encode png: %w", err)
	}
	return nil
}
