package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// The full wordmark: 5 rows, 42 cells, every row on the same grid.
// Solid block = stroke, shade-free. Kept verbatim so it stays aligned.
var bannerLines = [5]string{
	"█      ███  █   █ ████   ███  █     █████ ",
	"█     █   █ █   █ █   █ █   █ █     █     ",
	"█     █████ █   █ █   █ █████ █     ████  ",
	"█     █   █ █   █ █   █ █   █ █     █     ",
	"█████ █   █  ███  ████  █   █ █████ █████ ",
}

const bannerWidth = 42

// The compact wordmark: the full face is unreadable below ~50 columns, so
// narrow screens get three cells per letter instead.
var bannerMini = [2]string{
	"█   █▀█ █ █ █▀▄ █▀█ █   ██▀",
	"█▄▄ █▀█ █▄█ █▄▀ █▀█ █▄▄ █▄▄",
}

const bannerMiniWidth = 27

// logo picks the wordmark for the current width. Empty on plain terminals,
// where the header brand text has to carry the identity on its own.
func (m *Model) logo(w int) ([]string, int) {
	if basicUI {
		return nil, 0
	}
	switch {
	case w >= bannerWidth+2:
		return m.paintAll(bannerLines[:]), bannerWidth
	case w >= bannerMiniWidth+2:
		return m.paintAll(bannerMini[:]), bannerMiniWidth
	}
	return nil, 0
}

func (m *Model) paintAll(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, paint(line, m.st.Primary))
	}
	return out
}

// paint colours every glyph run in one call so escape sequences stay few.
func paint(line string, block lipgloss.Style) string {
	var b strings.Builder
	var run []rune

	flush := func() {
		if len(run) == 0 {
			return
		}
		b.WriteString(block.Render(string(run)))
		run = run[:0]
	}
	for _, r := range line {
		if r == ' ' {
			flush()
			b.WriteRune(r)
			continue
		}
		run = append(run, r)
	}
	flush()
	return b.String()
}
