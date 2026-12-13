package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"laudale/internal/api"
	"laudale/internal/engine"
)

// ── screen chrome ────────────────────────────────────────────────────────────

// aboutCandidates is the header's right side, widest first: what this is,
// which build, who made it. The last entry is what a one-line terminal gets.
func (m *Model) aboutCandidates() []string {
	ver := "v" + Version
	state := ""
	if n := m.eng.Running(); n > 0 {
		state = fmt.Sprintf("● %d live  ·  ", n)
	}
	return []string{
		fmt.Sprintf("%s%s  ·  %s  ·  %d endpoints  ", state, ver, Author, len(m.bank)),
		fmt.Sprintf("%s%s  ·  %s  ", state, ver, Author),
		fmt.Sprintf("%s  ·  %s  ", ver, Author),
		ver + "  ",
	}
}

func (m *Model) headerLine(w int) string {
	left := m.st.HeaderBrand.Render("  LAUDALE")
	right := ""
	for _, cand := range m.aboutCandidates() {
		// Two cells of air between the name and the metadata, at least.
		if lipgloss.Width(left)+lipgloss.Width(cand)+2 <= w {
			// Underlined: it is a button, not decoration.
			right = m.st.Chip.Underline(true).Render(cand)
			break
		}
	}
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 0 {
		gap = 0
	}
	if right != "" && !m.suppressHits {
		m.hits = append(m.hits, hit{"about", rect{lipgloss.Width(left) + gap, 0, lipgloss.Width(right), 1}})
	}
	return m.st.Header.Render(left + strings.Repeat(" ", gap) + right)
}

func (m *Model) statusLine(w int) string {
	if m.status != "" && time.Since(m.statusAt) < statusLife {
		return fitw(" "+m.status, w)
	}
	return fitw(" "+m.st.Hint.Render(m.hint()), w)
}

func (m *Model) hint() string {
	if m.running() {
		return "tap any control · [x] stop · [tab] screens"
	}
	switch m.screen {
	case scrLive:
		return "nothing running · tap FIRE"
	case scrAPIs:
		return "type to filter · [esc] clear"
	case scrHelp:
		return "[esc] back"
	}
	if m.width < 34 {
		return "type the number"
	}
	return "type the number · [enter] fire"
}

// navLine draws the bottom bar and registers one tap target per item.
func (m *Model) navLine(w, y int) string {
	cell := w / int(scrCount)
	x := 0
	var b strings.Builder
	for i := 0; i < int(scrCount); i++ {
		cw := cell
		if i == int(scrCount)-1 {
			cw = w - x
		}
		if cw <= 0 {
			break
		}
		style := m.st.NavOff
		if screen(i) == m.screen {
			style = m.st.NavOn
		}
		b.WriteString(style.Width(cw).Align(lipgloss.Center).Render(screenNames[i]))
		if !m.suppressHits {
			m.hits = append(m.hits, hit{"nav:" + strconv.Itoa(i), rect{x, y, cw, 1}})
		}
		x += cw
	}
	return b.String()
}

// disclaimer is shown once at launch, before anything can fire.
const disclaimer = "LaudaLe sends OTP and call requests to third-party " +
	"services. Use it only on numbers you own or may test. Anything else is " +
	"abuse and gets that number blocked. The author takes no responsibility."

// ── view ─────────────────────────────────────────────────────────────────────

func (m *Model) View() string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	m.width, m.height = w, h
	l := m.layout()

	m.hits = m.hits[:0]
	m.suppressHits = m.modal != mdNone

	blank := strings.Repeat(" ", w)
	canvas := make([]string, h)
	for i := range canvas {
		canvas[i] = blank
	}
	canvas[0] = m.headerLine(w)
	if h >= 3 {
		canvas[h-2] = m.statusLine(w)
		canvas[h-1] = m.navLine(w, h-1)
	}

	switch m.screen {
	case scrLive:
		m.liveBody(l, canvas)
	case scrAPIs:
		m.apisBody(l, canvas)
	case scrHelp:
		m.helpBody(l, canvas)
	default:
		m.fireBody(l, canvas)
	}

	if m.modal != mdNone {
		m.overlayModal(canvas)
	}
	return strings.Join(canvas, "\n")
}

func (m *Model) rateNow() float64 {
	if len(m.rate) == 0 {
		return 0
	}
	return m.rate[len(m.rate)-1]
}

// tail returns up to n results, honouring the scroll offset.
func (m *Model) tail(n int) []engine.Result {
	if n <= 0 || len(m.logs) == 0 {
		return nil
	}
	end := clampInt(len(m.logs)-m.logOff, 0, len(m.logs))
	start := max(0, end-n)
	return m.logs[start:end]
}

// ── fire ─────────────────────────────────────────────────────────────────────

func (m *Model) fireBody(l layout, canvas []string) {
	if l.panes {
		form := newFrame(m, l.left)
		m.fireForm(form, l.tier)
		m.hits = append(m.hits, blit(canvas, l.w, form)...)

		feed := newFrame(m, l.right)
		m.liveStats(feed)
		m.liveLog(feed)
		m.hits = append(m.hits, blit(canvas, l.w, feed)...)
		return
	}

	f := newFrame(m, l.content)
	m.fireForm(f, l.tier)
	if l.tier == tierCompact {
		// Typing happens on the phone keyboard, so the screen is free for a
		// full-height fire button and the feed underneath it.
		if f.room() >= 3 && len(m.logs) > 0 {
			f.blank()
			m.recentHead(f)
			m.logLines(f)
		}
	} else if f.room() > 3 {
		m.liveStats(f)
		m.liveLog(f)
	}
	m.hits = append(m.hits, blit(canvas, l.w, f)...)
}

func (m *Model) fireForm(f *frame, t tier) {
	// The wordmark is the first thing to go: on a short screen the fire button
	// matters more than branding. 15 rows covers the form without the logo.
	reserve := 15
	if lines, lw := m.logo(f.w); len(lines) > 0 && f.room() >= len(lines)+reserve {
		f.blank()
		for _, line := range lines {
			f.row(seg{"", strings.Repeat(" ", max((f.w-lw)/2, 0))}, seg{"", line})
		}
		f.blank()
	}

	label := m.st.Label.Render(" TARGET")
	chip := m.countryChip(f.w - lipgloss.Width(label) - 2)
	pad := max(f.w-lipgloss.Width(label)-lipgloss.Width(chip)-1, 1)
	f.row(
		seg{"", label},
		seg{"", strings.Repeat(" ", pad)},
		seg{"country", m.st.Chip.Render(chip)},
	)
	f.box("field", f.w, m.st.Border, " "+m.inputField(f.w-4))
	f.blank()

	f.row(seg{"", m.st.Label.Render(" MODE")})
	m.chipRow(f)
	f.blank()

	m.settingsRow(f)
	f.blank()

	btn := "▶  FIRE"
	if m.running() {
		btn = "▶  FIRE ANOTHER"
	}
	if f.w < 56 {
		btn += " · " + shortCat(m.category)
	}
	// Three filled rows, ~90px of thumb target in a Termux pane.
	fill := func(text string) string {
		return m.st.BtnOn.Width(f.w - 2).Align(lipgloss.Center).Render(text)
	}
	f.box("fire", f.w, m.st.BorderFocus, fill(""), fill(btn), fill(""))

	if m.seqTotal > 0 && f.w >= 34 {
		f.blank()
		m.sessionRow(f)
	}
}

func (m *Model) inputField(w int) string {
	caret := m.st.Primary.Render("▏")
	if m.input == "" {
		return m.st.Hint.Render("number") + caret
	}
	text := m.input
	for lipgloss.Width(text) > w && len(text) > 1 {
		text = text[1:]
	}
	return m.st.Field.Render(text) + caret
}

// countryChip is the selected country, sized to what the row can spare.
func (m *Model) countryChip(avail int) string {
	switch {
	case avail >= 24:
		return m.st.Chip.Render(" " + m.country.Name + "  +" + m.country.Dial + " ▾ ")
	case avail >= 8:
		return m.st.Chip.Render(" +" + m.country.Dial + " ▾ ")
	}
	return ""
}

func (m *Model) chipRow(f *frame) {
	cats := []struct{ id, label string }{
		{"sms", "SMS"}, {"call", "CALL"}, {"whatsapp", "WA"}, {"mix", "MIX"},
	}
	counts := api.CategoryCounts(m.bank)
	segs := []seg{{"", " "}}
	for i, c := range cats {
		label := " " + c.label
		if f.w >= 56 {
			label = fmt.Sprintf(" %s %d", c.label, counts[c.id])
		}
		st := m.st.Chip
		if c.id == m.category {
			st = m.st.ChipOn
		}
		if i > 0 {
			segs = append(segs, seg{"", " "})
		}
		segs = append(segs, seg{"cat:" + c.id, st.Render(label + " ")})
	}
	f.row(segs...)
}

func (m *Model) settingsRow(f *frame) {
	label := " relay off "
	style := m.st.Chip
	if m.relay {
		label = " relay on "
		style = m.st.ChipOn
	}
	// Tap targets stay at least three cells wide even when the labels go.
	minus, plus := m.st.Btn.Render("[ − ]"), m.st.Btn.Render("[ + ]")
	segs := []seg{
		{"", " "},
		{"workers-", minus},
		{"", " "},
		{"", m.st.Text.Render(strconv.Itoa(m.workers))},
		{"", " "},
		{"workers+", plus},
		{"", " "},
		{"", m.st.Hint.Render("workers")},
		{"", "  "},
		{"relay", style.Render(label)},
	}
	if f.w < 40 {
		minus, plus = m.st.Btn.Render(" − "), m.st.Btn.Render(" + ")
		segs = []seg{
			{"", " "},
			{"workers-", minus},
			{"", " " + strconv.Itoa(m.workers) + " "},
			{"workers+", plus},
			{"", " "},
			{"relay", style.Render(label)},
		}
	}
	if m.running() {
		segs = append(segs, seg{"", " "}, seg{"stop", m.st.BtnDanger.Render(" STOP ")})
	}
	f.row(segs...)
}

func (m *Model) sessionRow(f *frame) {
	f.row(
		seg{"", m.st.Dim.Render(" sent ")}, seg{"", m.st.Text.Render(strconv.FormatInt(m.seqTotal, 10))},
		seg{"", m.st.Dim.Render("   ok ")}, seg{"", m.st.Ok.Render(strconv.FormatInt(m.seqOk, 10))},
		seg{"", m.st.Dim.Render("   fail ")}, seg{"", m.st.Bad.Render(strconv.FormatInt(m.seqFail, 10))},
		seg{"", m.st.Accent.Render(fmt.Sprintf("   %.1f/s", m.rateNow()))},
	)
}

// ── live ─────────────────────────────────────────────────────────────────────

func (m *Model) liveBody(l layout, canvas []string) {
	if l.panes {
		stats := newFrame(m, l.left)
		m.liveStats(stats)
		m.hits = append(m.hits, blit(canvas, l.w, stats)...)

		log := newFrame(m, l.right)
		log.row(seg{"", m.st.Head.Render(" LIVE")})
		m.logLines(log)
		m.hits = append(m.hits, blit(canvas, l.w, log)...)
		return
	}

	f := newFrame(m, l.content)
	m.liveStats(f)
	m.liveLog(f)
	m.hits = append(m.hits, blit(canvas, l.w, f)...)
}

func (m *Model) liveStats(f *frame) {
	f.blank()
	if f.w < 32 {
		f.row(
			seg{"", m.st.Dim.Render(" OK ")}, seg{"", m.st.Ok.Render(strconv.FormatInt(m.seqOk, 10))},
			seg{"", m.st.Dim.Render("  FAIL ")}, seg{"", m.st.Bad.Render(strconv.FormatInt(m.seqFail, 10))},
		)
	} else {
		f.row(
			seg{"", m.st.Dim.Render(" REQ ")}, seg{"", m.st.Text.Render(strconv.FormatInt(m.seqTotal, 10))},
			seg{"", m.st.Dim.Render("  OK ")}, seg{"", m.st.Ok.Render(strconv.FormatInt(m.seqOk, 10))},
			seg{"", m.st.Dim.Render("  FAIL ")}, seg{"", m.st.Bad.Render(strconv.FormatInt(m.seqFail, 10))},
			seg{"", m.st.Dim.Render("  DEAD ")}, seg{"", m.st.Warn.Render(strconv.Itoa(m.deadCount()))},
		)
	}

	frac := 0.0
	if m.seqTotal > 0 {
		frac = float64(m.seqOk) / float64(m.seqTotal)
	}
	barW := max(f.w-16, 6)
	f.row(
		seg{"", m.st.Dim.Render(fmt.Sprintf(" %3.0f%% ", frac*100))},
		seg{"", gauge(frac, barW, m.st.Ok, m.st.Muted)},
		seg{"", m.st.Hint.Render(" ok")},
	)
	f.row(
		seg{"", m.st.Accent.Render(fmt.Sprintf(" %5.1f/s ", m.rateNow()))},
		seg{"", m.st.Primary.Render(spark(m.rate, barW))},
	)

	if m.running() {
		f.blank()
		f.row(seg{"", " "}, seg{"stop", m.st.BtnDanger.Render(" ■  STOP ALL ")})
	}

	if len(m.targets) > 0 {
		f.blank()
		f.row(seg{"", m.st.Head.Render(" TARGETS")})
		for i, s := range m.targets {
			if i >= 4 || f.room() <= 2 {
				break
			}
			f.row(seg{"", m.st.Text.Render(fmt.Sprintf(" %-12s %-4s %5d ok %4d fail",
				s.Target, shortCat(s.Category), s.Success, s.Failed))})
		}
	}
}

func (m *Model) liveLog(f *frame) {
	if f.room() < 3 {
		return
	}
	f.blank()
	m.recentHead(f)
	if m.logOff > 0 {
		f.row(seg{"", m.st.Warn.Render(fmt.Sprintf(" scrolled back %d", m.logOff))})
	}
	m.logLines(f)
}

// recentHead is the feed header: count on the left, a clear button on the
// right so the log can be wiped without leaving the screen.
func (m *Model) recentHead(f *frame) {
	segs := []seg{
		{"", m.st.Head.Render(" LOG")},
		{"", m.st.Hint.Render(fmt.Sprintf("  %d", len(m.logs)))},
	}
	if f.w >= 26 {
		segs = append(segs, seg{"", "  "}, seg{"logs:clear", m.st.Btn.Render(" clear ")})
	}
	f.row(segs...)
}

func (m *Model) logLines(f *frame) {
	lines := m.tail(f.room())
	if len(lines) == 0 {
		f.row(seg{"", m.st.Hint.Render(" waiting for the first response…")})
		return
	}
	for _, r := range lines {
		f.line(" " + m.logLine(r, f.w-1))
	}
}

func (m *Model) logLine(r engine.Result, width int) string {
	tag := m.st.Ok.Render(" ok ")
	note := strconv.Itoa(r.Status)
	switch {
	case r.Err != "":
		tag = m.st.Bad.Render("net ")
		note = shorten(r.Err, 14)
	case r.Dead:
		tag = m.st.Warn.Render("dead")
	case !r.Success:
		tag = m.st.Bad.Render("fail")
	}

	// Build the fixed right-hand side first, then give the name what is left.
	suffix := m.st.Dim.Render(fmt.Sprintf(" %-4s %5dms", note, r.Latency.Milliseconds()))
	if width >= 60 && r.Target != "" {
		suffix += m.st.Muted.Render("  " + r.Target)
	}
	nameW := max(width-5-lipgloss.Width(suffix), 6)
	return tag + " " + fitw(m.st.Text.Render(shorten(r.Name, nameW)), nameW) + suffix
}

func (m *Model) deadCount() int {
	n := 0
	for _, s := range m.targets {
		n += int(s.Dead)
	}
	return n
}

// ── endpoints ────────────────────────────────────────────────────────────────

func (m *Model) apisBody(l layout, canvas []string) {
	f := newFrame(m, l.content)
	rows := m.filtered()

	field := m.st.Hint.Render("filter…")
	if m.filter != "" {
		field = m.st.Field.Render(m.filter)
	}
	f.blank()
	f.row(
		seg{"", " "},
		seg{"filter", m.st.Label.Render("FILTER ")},
		seg{"", field + m.st.Primary.Render("▏")},
		seg{"", "   "},
		seg{"scroll:up", m.st.Btn.Render(" ▲ ")},
		seg{"", " "},
		seg{"scroll:down", m.st.Btn.Render(" ▼ ")},
	)
	f.blank()

	health := make(map[string]engine.EndpointHealth, len(m.health))
	for _, h := range m.health {
		health[h.Name] = h
	}

	visible := max(f.room(), 1)
	start := clampInt(m.epOff, 0, max(0, len(rows)-1))
	bar := len(rows) > visible
	lineW := f.w
	if bar {
		lineW--
	}

	wide := lineW >= 58
	nameW := max(lineW-13, 8)
	head := fmt.Sprintf(" %-*s %6s", nameW, "ENDPOINT", "OK/REQ")
	if wide {
		head = fmt.Sprintf(" %-28s %-5s %6s %6s %6s", "ENDPOINT", "MODE", "REQ", "OK", "FAIL")
	}
	f.line(m.st.Head.Render(fitw(head, lineW)))

	shown := 0
	for i := start; i < len(rows) && shown < visible-1; i++ {
		e := rows[i]
		h := health[e.Name]
		var line string
		if wide {
			line = fmt.Sprintf(" %-28s %-5s %6d %6d %6d",
				shorten(e.Name, 28), shortCat(e.Category), h.Attempts, h.Success, h.Failed)
		} else {
			line = fmt.Sprintf(" %-*s %6s", nameW, shorten(e.Name, nameW),
				fmt.Sprintf("%d/%d", h.Success, h.Attempts))
		}
		if e.Relay {
			line = shorten(line, lineW-2) + " *"
		}
		style := m.st.Text
		if i == m.picked {
			style = m.st.Sel
		}
		text := style.Render(fitw(line, lineW))
		if bar {
			text += m.st.Muted.Render(scrollGlyph(shown, visible-1, len(rows), start))
		}
		f.line(text)
		f.at("row:"+strconv.Itoa(i), 0, f.w)
		shown++
	}
	if len(rows) == 0 {
		f.row(seg{"", m.st.Hint.Render(" no endpoint matches that filter")})
	}

	m.hits = append(m.hits, blit(canvas, l.w, f)...)
}

// ── help ─────────────────────────────────────────────────────────────────────

func (m *Model) helpBody(l layout, canvas []string) {
	f := newFrame(m, l.content)

	if lines, lw := m.logo(f.w); len(lines) > 0 && f.room() > len(lines)+12 {
		f.blank()
		for _, line := range lines {
			f.row(seg{"", strings.Repeat(" ", max((f.w-lw)/2, 0))}, seg{"", line})
		}
		f.blank()
	}

	f.row(seg{"", m.st.Head.Render(" CONTROLS")})
	keys := [][2]string{
		{"type digits", "the target number"},
		{"enter", "fire"},
		{"s c w m", "sms · call · wa · mix"},
		{"[ ]", "workers"},
		{"r", "relay endpoints"},
		{"x", "stop"},
		{"tab ← →", "switch screen"},
		{"↑ ↓ wheel", "scroll"},
		{"ctrl+l", "clear the log"},
		{"C", "country code"},
		{"t", "theme"},
		{"q", "quit"},
	}
	stacked := f.w < 38
	for _, k := range keys {
		if f.room() <= 3 {
			break
		}
		if stacked {
			// Two rows per key beats one truncated row on a narrow pane.
			f.row(seg{"", " "}, seg{"", m.st.Primary.Render(k[0])})
			if f.room() <= 3 {
				break
			}
			f.row(seg{"", "   "}, seg{"", m.st.Dim.Render(k[1])})
			continue
		}
		f.row(
			seg{"", " "},
			seg{"", m.st.Primary.Render(fmt.Sprintf("%-12s", k[0]))},
			seg{"", m.st.Dim.Render(k[1])},
		)
	}

	f.blank()
	counts := api.CategoryCounts(m.bank)
	summary := fmt.Sprintf("%d endpoints", len(m.bank))
	if f.w >= 38 {
		summary = fmt.Sprintf("%d eps · %d sms · %d call · %d wa",
			len(m.bank), counts["sms"], counts["call"], counts["whatsapp"])
	}
	if f.w >= 56 {
		summary = fmt.Sprintf("%d endpoints · %d sms · %d call · %d wa · %d relay",
			len(m.bank), counts["sms"], counts["call"], counts["whatsapp"], m.relayCount())
	}
	f.row(seg{"", " "}, seg{"", m.st.Dim.Render(summary)})
	f.row(seg{"", " "}, seg{"", m.st.Dim.Render(fmt.Sprintf("laudale v%s · %s", Version, AuthorFull))})
	f.blank()
	f.row(seg{"", " "}, seg{"close", m.st.BtnOn.Render("  back to fire  ")})

	m.hits = append(m.hits, blit(canvas, l.w, f)...)
}

func (m *Model) relayCount() int {
	n := 0
	for _, e := range m.bank {
		if e.Relay {
			n++
		}
	}
	return n
}

// ── modal ────────────────────────────────────────────────────────────────────

func (m *Model) overlayModal(canvas []string) {
	boxW := min(m.width-4, 50)
	if boxW < 16 {
		boxW = m.width
	}
	innerW := boxW - 2

	type item struct {
		text string
		id   string
	}
	var title, footer string
	var body []string
	var items []item

	switch m.modal {
	case mdTheme:
		title = "THEME"
		for i, t := range Themes {
			mark := "  "
			if i == m.themeIdx {
				mark = "● "
			}
			items = append(items, item{" " + mark + t.Name, "modal:" + strconv.Itoa(i)})
		}
		footer = "↑↓ preview · enter set · esc"
		if innerW < 30 {
			footer = "↑↓ · enter · esc"
		}
	case mdCountry:
		title = "COUNTRY"
		list := m.countries()
		for i, c := range list {
			mark := "  "
			if c.ISO2 == m.country.ISO2 {
				mark = "● "
			}
			dial := fmt.Sprintf("%6s", "+"+c.Dial)
			prefixW := 1 + lipgloss.Width(mark)
			nameW := max(innerW-prefixW-lipgloss.Width(dial)-1, 8)
			items = append(items, item{
				" " + mark + fitw(shorten(c.Name, nameW), nameW) + " " + dial,
				"modal:" + strconv.Itoa(i),
			})
		}
		if m.countryQ != "" {
			footer = "filter: " + m.countryQ
		} else {
			footer = "type to filter · ↑↓ · enter"
		}
		if len(items) == 0 {
			items = append(items, item{"  no country matches that", ""})
		}
	case mdDisclaimer:
		title = "DISCLAIMER"
		body = wrapText(disclaimer, max(innerW-2, 10))
		for i, b := range []string{"accept", "cancel and quit"} {
			mark := "  "
			if i == m.modalSel {
				mark = "● "
			}
			items = append(items, item{" " + mark + b, "modal:" + strconv.Itoa(i)})
		}
		footer = "esc cancels and exits"
	case mdAbout:
		title = "ABOUT"
		counts := api.CategoryCounts(m.bank)
		by := "by " + AuthorFull
		if lipgloss.Width(by)+2 > innerW {
			by = "by " + Author
		}
		body = []string{"laudale v" + Version, by, ""}
		body = append(body, wrapText(fmt.Sprintf("%d endpoints · %d sms · %d call · %d wa · %d relay",
			len(m.bank), counts["sms"], counts["call"], counts["whatsapp"], m.relayCount()), max(innerW-2, 10))...)
		body = append(body, "", repoLine(innerW))
		items = []item{{" ok", "modal:0"}}
		footer = "enter or esc closes"
	case mdBlocked:
		title = "PROTECTED NUMBER"
		body = wrapText("That number is on the do-not-target list. It cannot be used from here.", max(innerW-2, 10))
		items = []item{{" ok", "modal:0"}}
		footer = "enter or esc closes"
	case mdStop:
		title = "STOP EVERYTHING?"
		items = []item{{" ■  stop all targets", "modal:0"}, {" cancel", "modal:1"}}
		footer = fmt.Sprintf("%d requests sent so far", m.seqTotal)
	case mdQuit:
		title = "QUIT LAUDALE?"
		items = []item{{" quit", "modal:0"}, {" cancel", "modal:1"}}
		footer = "running targets will stop"
	}

	bd := m.st.ModalBox
	tl, tr, bl, br, hz, vt := borderChars()
	lines := []string{bd.Render(tl + strings.Repeat(hz, innerW) + tr)}
	lines = append(lines, bd.Render(vt)+m.st.ModalTitle.Render(fitw(" "+title, innerW))+bd.Render(vt))
	lines = append(lines, bd.Render(vt)+m.st.Muted.Render(strings.Repeat(hz, innerW))+bd.Render(vt))
	// Body text is laid out first; it pushes the list down and eats rows.
	if maxBody := m.height - 9; len(body) > maxBody {
		body = append(body[:max(maxBody-1, 1)], "…")
	}
	for _, ln := range body {
		lines = append(lines, bd.Render(vt)+m.st.Muted.Render(fitw(" "+ln, innerW))+bd.Render(vt))
	}
	if len(body) > 0 {
		lines = append(lines, bd.Render(vt)+m.st.Muted.Render(strings.Repeat(" ", innerW))+bd.Render(vt))
	}

	// Window the list when the terminal is shorter than the item count.
	first, vis := 0, len(items)
	if room := m.height - 6 - len(body) - 1; room > 1 && len(items) > room {
		vis = room
		first = clampInt(m.modalSel-vis/2, 0, len(items)-vis)
	}
	for i, it := range items[first : first+vis] {
		style := m.st.ModalItem
		if i == m.modalSel {
			style = m.st.ModalItemOn
		}
		lines = append(lines, bd.Render(vt)+style.Render(fitw(it.text, innerW))+bd.Render(vt))
	}
	lines = append(lines, bd.Render(vt)+m.st.Muted.Render(strings.Repeat(hz, innerW))+bd.Render(vt))
	lines = append(lines, bd.Render(vt)+fitw(" "+m.st.Hint.Render(footer), innerW)+bd.Render(vt))
	lines = append(lines, bd.Render(bl+strings.Repeat(hz, innerW)+br))

	x := (m.width - boxW) / 2
	y := max((m.height-len(lines))/2, 0)
	m.hits = append(m.hits, hit{"backdrop", rect{0, 0, m.width, m.height}})
	for i, line := range lines {
		row := y + i
		if row < 0 || row >= len(canvas) {
			continue
		}
		// Clear the whole row first: content behind a dialog reads as noise.
		canvas[row] = splice(strings.Repeat(" ", m.width), line, x, m.width)
	}
	itemY := 3 + len(body)
	if len(body) > 0 {
		itemY++
	}
	for i, it := range items[first : first+vis] {
		m.hits = append(m.hits, hit{it.id, rect{x + 1, y + itemY + i, boxW - 2, 1}})
	}
}

// ── text helpers ─────────────────────────────────────────────────────────────

func shortCat(c string) string {
	if c == "whatsapp" {
		return "wa"
	}
	return c
}

// repoLine is the shortest form of the repo address that still fits.
func repoLine(innerW int) string {
	for _, r := range []string{RepoURL, "github.com/Alienkrishn", "github.com"} {
		if lipgloss.Width(r)+2 <= innerW {
			return r
		}
	}
	return "github.com"
}

// wrapText breaks plain text into lines of at most w cells on word breaks.
func wrapText(s string, w int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case lipgloss.Width(line)+1+lipgloss.Width(word) <= w:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// shorten truncates plain text to n cells with an ellipsis.
func shorten(s string, n int) string {
	if n <= 1 || lipgloss.Width(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
