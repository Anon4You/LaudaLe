package tui

import (
	"os"
	"strings"
)

// Layout tiers, mirroring the breakpoints used by MovieBox-TUI: the same
// screen has to read well in a 46-column Termux pane and a 200-column desktop.
type tier int

const (
	tierCompact tier = iota // phones, split panes
	tierNormal              // full-width laptop pane
	tierWide                // desktop: two columns
)

func tierFor(w int) tier {
	switch {
	case w < 76:
		return tierCompact
	case w < 110:
		return tierNormal
	}
	return tierWide
}

// basicUI is true on terminals that cannot be trusted with block glyphs or
// colour. Views fall back to plain borders and text-only branding.
var basicUI = func() bool {
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	switch strings.ToLower(os.Getenv("TERM")) {
	case "dumb", "linux":
		return true
	}
	return false
}()

// layout is the geometry for one frame. Computed once per View, then handed to
// the bodies so no view has to guess where it is.
type layout struct {
	w, h int
	tier tier

	body    rect // between header and status bar
	content rect // centred interactive column
	gap     int  // vertical breathing room: 0 on short screens

	panes       bool
	left, right rect
}

// running reports whether any target is live.
func (m *Model) running() bool { return m.eng.Running() > 0 }

func (m *Model) layout() layout {
	l := layout{w: m.width, h: m.height, tier: tierFor(m.width), gap: 1}
	if l.h < 24 {
		l.gap = 0
	}
	l.body = rect{0, 1, l.w, max(l.h-3, 4)}

	cw := min(l.w-2, 78)
	if l.tier == tierWide {
		cw = min(l.w-4, 118)
	}
	if cw < 12 {
		cw = l.w
	}
	l.content = rect{(l.w - cw) / 2, l.body.y, cw, l.body.h}

	l.panes = l.tier == tierWide && l.content.w >= 100
	if l.panes {
		leftW := 40
		l.left = rect{l.content.x, l.content.y, leftW, l.content.h}
		l.right = rect{l.content.x + leftW + 2, l.content.y,
			l.content.w - leftW - 2, l.content.h}
	}
	return l
}

// borderChars returns the drawing set for this terminal. Plain ASCII keeps
// outputs readable on dumb/8-bit terminals instead of showing mojibake.
func borderChars() (tl, tr, bl, br, hz, vt string) {
	if basicUI {
		return "+", "+", "+", "+", "-", "|"
	}
	return "╭", "╮", "╰", "╯", "─", "│"
}
