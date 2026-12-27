package cast

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Szmelc-INC/DemoMaker/internal/themes"
)

// Marker represents a chapter marker timestamp and label.
type Marker struct {
	Time  float64 `json:"time"`
	Label string  `json:"label"`
}

type event struct {
	time float64
	kind string
	data string
}

// InjectMarkers injects chapter markers ("m" events) into an asciicast v2 or v3 file,
// optionally strips trailing tmux [exited]/[detached] noise, and returns total duration.
func InjectMarkers(castPath string, markers []Marker, stripExitNoise bool) (float64, error) {
	f, err := os.Open(castPath)
	if err != nil {
		return 0, err
	}
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln != "" {
			lines = append(lines, ln)
		}
	}
	f.Close()
	if err := sc.Err(); err != nil {
		return 0, err
	}
	if len(lines) == 0 {
		return 0, nil
	}

	var header map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		return 0, fmt.Errorf("parse cast header: %w", err)
	}
	version := 2
	if v, ok := header["version"].(float64); ok {
		version = int(v)
	}

	var events []event
	var absTime float64
	for _, ln := range lines[1:] {
		var raw []json.RawMessage
		if err := json.Unmarshal([]byte(ln), &raw); err != nil || len(raw) < 3 {
			continue
		}
		var ts float64
		var kind, data string
		_ = json.Unmarshal(raw[0], &ts)
		_ = json.Unmarshal(raw[1], &kind)
		_ = json.Unmarshal(raw[2], &data)
		if version == 3 {
			absTime += ts
			events = append(events, event{time: absTime, kind: kind, data: data})
		} else {
			events = append(events, event{time: ts, kind: kind, data: data})
		}
	}

	if stripExitNoise {
		for len(events) > 0 && events[len(events)-1].kind == "o" {
			d := events[len(events)-1].data
			if strings.Contains(d, "[exited]") || strings.Contains(d, "[detached (from session") {
				events = events[:len(events)-1]
			} else {
				break
			}
		}
	}

	for _, m := range markers {
		t := m.Time
		if t < 0 {
			t = 0
		}
		events = append(events, event{time: t, kind: "m", data: m.Label})
	}

	sort.SliceStable(events, func(i, j int) bool {
		if events[i].time != events[j].time {
			return events[i].time < events[j].time
		}
		return events[i].kind == "o" && events[j].kind != "o"
	})

	var total float64
	if len(events) > 0 {
		total = events[len(events)-1].time
	}

	var b strings.Builder
	hdrBytes, _ := json.Marshal(header)
	b.Write(hdrBytes)
	b.WriteByte('\n')

	var prev float64
	for _, ev := range events {
		outTime := ev.time
		if version == 3 {
			dt := ev.time - prev
			if dt < 0 {
				dt = 0
			}
			prev = ev.time
			outTime = dt
		}
		outTime = math.Round(outTime*1000) / 1000
		row, _ := json.Marshal([]any{outTime, ev.kind, ev.data})
		b.Write(row)
		b.WriteByte('\n')
	}

	return total, os.WriteFile(castPath, []byte(b.String()), 0o644)
}

// ExportOptions controls GIF / WebM / MP4 export settings.
type ExportOptions struct {
	Theme     string
	Speed     float64
	FPS       int
	FontSize  int
	IdleLimit float64
	Cols      int
	Rows      int
}

// ExportGIF renders a .cast file to .gif using agg.
func ExportGIF(castPath, gifPath string, opts ExportOptions) error {
	if _, err := exec.LookPath("agg"); err != nil {
		return fmt.Errorf("agg not installed")
	}
	th, err := themes.Get(opts.Theme)
	if err != nil {
		th, _ = themes.Get("catppuccin-mocha")
	}
	if opts.Speed <= 0 {
		opts.Speed = 1.0
	}
	if opts.FPS <= 0 {
		opts.FPS = 24
	}
	if opts.FontSize <= 0 {
		opts.FontSize = 15
	}
	if opts.IdleLimit <= 0 {
		opts.IdleLimit = 2.0
	}
	if err := os.MkdirAll(filepath.Dir(gifPath), 0o755); err != nil {
		return err
	}
	args := []string{
		"--quiet",
		"--theme", th.AggName,
		"--font-size", strconv.Itoa(opts.FontSize),
		"--speed", strconv.FormatFloat(opts.Speed, 'f', 2, 64),
		"--fps-cap", strconv.Itoa(opts.FPS),
		"--idle-time-limit", strconv.FormatFloat(opts.IdleLimit, 'f', 2, 64),
		"--last-frame-duration", "2.5",
	}
	if opts.Cols > 0 {
		args = append(args, "--cols", strconv.Itoa(opts.Cols))
	}
	if opts.Rows > 0 {
		args = append(args, "--rows", strconv.Itoa(opts.Rows))
	}
	args = append(args, castPath, gifPath)
	cmd := exec.Command("agg", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("agg failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ExportVideo converts a .gif to .webm (VP9) or .mp4 (H.264) using ffmpeg.
func ExportVideo(gifPath, outPath, format string) error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg not installed")
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	var args []string
	if strings.ToLower(format) == "webm" {
		args = []string{
			"-y", "-loglevel", "error",
			"-i", gifPath,
			"-c:v", "libvpx-vp9",
			"-crf", "32", "-b:v", "0",
			"-pix_fmt", "yuv420p",
			"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
			"-an", outPath,
		}
	} else {
		args = []string{
			"-y", "-loglevel", "error",
			"-i", gifPath,
			"-movflags", "+faststart",
			"-pix_fmt", "yuv420p",
			"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
			"-c:v", "libx264", "-crf", "22", "-preset", "medium",
			"-an", outPath,
		}
	}
	cmd := exec.Command("ffmpeg", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
