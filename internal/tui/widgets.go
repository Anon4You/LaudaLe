package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// rect is a screen cell region, 0-based, in terminal cells.
type rect struct{ x, y, w, h int }

func (r rect) has(px, py int) bool {
	return px >= r.x && px < r.x+r.w && py >= r.y && py < r.y+r.h
}

// hit binds a tappable region to an action id. Views register them every
// frame; a tap resolves against the most recently drawn frame.
type hit struct {
	id string
	r  rect
}

// seg is one piece of a row: optional action id plus its text.
type seg struct {
	id   string
	text string
}

// frame is a drawing surface with its own origin, so a pane can be laid out
// without knowing where it lands on screen. blit() merges it into the canvas.
type frame struct {
	m     *Model
	x, y  int // absolute origin, used by blit
	w, h  int // size of this surface
	lines []string
	hits  []hit
}

func newFrame(m *Model, r rect) *frame {
	return &frame{m: m, x: r.x, y: r.y, w: r.w, h: r.h}
}

// line appends a row, refusing to grow past the surface: a body that runs
// long must never paint over the status bar or the nav.
func (f *frame) line(s string) {
	if len(f.lines) >= f.h {
		return
	}
	f.lines = append(f.lines, s)
}
func (f *frame) blank() { f.line("") }

// room is how many rows are still free on this surface.
func (f *frame) room() int { return f.h - len(f.lines) }

func (f *frame) at(id string, x, w int) {
	if id == "" || f.m.suppressHits || w <= 0 {
		return
	}
	f.hits = append(f.hits, hit{id, rect{x, len(f.lines) - 1, w, 1}})
}

func (f *frame) atBox(id string, r rect) {
	if id == "" || f.m.suppressHits || r.w <= 0 || r.h <= 0 {
		return
	}
	f.hits = append(f.hits, hit{id, r})
}

// row draws segments side by side, one tap target per segment. Segments that
// would overflow the surface are dropped, never wrapped.
func (f *frame) row(segs ...seg) {
	if len(f.lines) >= f.h {
		return
	}
	x := 0
	y := len(f.lines)
	var b strings.Builder
	for _, s := range segs {
		w := lipgloss.Width(s.text)
		if w == 0 {
			continue
		}
		if x+w > f.w {
			break
		}
		b.WriteString(s.text)
		if s.id != "" && !f.m.suppressHits {
			f.hits = append(f.hits, hit{s.id, rect{x, y, w, 1}})
		}
		x += w
	}
	f.lines = append(f.lines, b.String())
}

// box draws a bordered block. Every line of the box is one tap target.
func (f *frame) box(id string, width int, bd lipgloss.Style, rows ...string) {
	w := min(width, f.w)
	if w < 6 || len(rows) == 0 || len(f.lines)+len(rows)+2 > f.h {
		return
	}
	tl, tr, bl, br, hz, vt := borderChars()
	inner := w - 2
	y := len(f.lines)
	f.line(bd.Render(tl + strings.Repeat(hz, inner) + tr))
	for _, r := range rows {
		f.line(bd.Render(vt) + fitw(r, inner) + bd.Render(vt))
	}
	f.line(bd.Render(bl + strings.Repeat(hz, inner) + br))
	f.atBox(id, rect{0, y, w, len(rows) + 2})
}

// blit merges a surface into a full-width canvas and returns its tap targets
// translated to absolute coordinates.
func blit(canvas []string, w int, f *frame) []hit {
	for i, line := range f.lines {
		row := f.y + i
		if row < 0 || row >= len(canvas) {
			continue
		}
		canvas[row] = splice(canvas[row], fitw(line, f.w), f.x, w)
	}
	for i := range f.hits {
		f.hits[i].r.x += f.x
		f.hits[i].r.y += f.y
	}
	return f.hits
}

// fitw pads or truncates a (possibly styled) string to exactly w cells.
func fitw(s string, w int) string {
	if w <= 0 {
		return ""
	}
	cw := lipgloss.Width(s)
	if cw > w {
		return ansi.Truncate(s, w, "…")
	}
	if cw < w {
		return s + strings.Repeat(" ", w-cw)
	}
	return s
}

func centerw(s string, w int) string {
	cw := lipgloss.Width(s)
	if cw >= w {
		return fitw(s, w)
	}
	left := (w - cw) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", w-cw-left)
}

func gauge(frac float64, w int, fill, track lipgloss.Style) string {
	if w <= 0 {
		return ""
	}
	frac = clamp01(frac)
	n := int(float64(w)*frac + 0.5)
	if n > w {
		n = w
	}
	full, empty := "█", "░"
	if basicUI {
		full, empty = "#", "."
	}
	return fill.Render(strings.Repeat(full, n)) + track.Render(strings.Repeat(empty, w-n))
}

var sparkRamp = []rune("▁▂▃▄▅▆▇█")

func spark(vals []float64, w int) string {
	if w <= 0 || basicUI {
		return strings.Repeat(" ", max(w, 0))
	}
	if len(vals) == 0 {
		return strings.Repeat(" ", w)
	}
	if len(vals) > w {
		vals = vals[len(vals)-w:]
	}
	peak := 0.0
	for _, v := range vals {
		if v > peak {
			peak = v
		}
	}
	var b strings.Builder
	for _, v := range vals {
		i := 0
		if peak > 0 {
			i = int(v / peak * float64(len(sparkRamp)-1))
		}
		b.WriteRune(sparkRamp[clampInt(i, 0, len(sparkRamp)-1)])
	}
	if pad := w - len(vals); pad > 0 {
		b.WriteString(strings.Repeat(" ", pad))
	}
	return b.String()
}

// scrollGlyph is the thumb character for row i of a scrolled list.
func scrollGlyph(i, view, total, off int) string {
	if total <= view || view <= 0 {
		return ""
	}
	thumb := max(1, view*view/total)
	pos := off * (view - thumb) / max(total-view, 1)
	if i >= pos && i < pos+thumb {
		return "█"
	}
	return "░"
}

// splice drops ins into base at column x, cutting the cells it covers.
func splice(base, ins string, x, w int) string {
	if x < 0 {
		return fitw(base, w)
	}
	left := ansi.Truncate(base, x, "")
	if cw := lipgloss.Width(left); cw < x {
		left += strings.Repeat(" ", x-cw)
	}
	right := ansi.Cut(base, x+lipgloss.Width(ins), w)
	return left + ins + right
}

func clamp01(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
