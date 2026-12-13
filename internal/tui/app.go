package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"laudale/internal/api"
	"laudale/internal/engine"
)

// Version is stamped by main; Author is the tool's maker.
var Version = "dev"

const (
	Author     = "Alienkrishn"
	AuthorFull = "Alienkrishn [Anon4You]"
	RepoURL    = "github.com/Anon4You/LaudaLe"
)

type screen int

const (
	scrFire screen = iota
	scrLive
	scrAPIs
	scrHelp
	scrCount
)

var screenNames = [scrCount]string{"FIRE", "LIVE", "APIS", "HELP"}

type modal int

const (
	mdNone modal = iota
	mdTheme
	mdCountry
	mdStop
	mdQuit
	mdDisclaimer
	mdBlocked
	mdAbout
)

type resultMsg engine.Result
type tickMsg time.Time
type countryMsg api.Country // "" when detection failed

const (
	tickEvery   = 500 * time.Millisecond
	statusLife  = 8 * time.Second
	maxLogLines = 2000
)

// Model is the whole UI state. Touch, keyboard and engine feed all land here.
type Model struct {
	bank   []api.Endpoint
	eng    *engine.Engine
	events chan engine.Result

	st        *Styles
	themeIdx  int
	themeBase int // theme when the picker opened, restored on esc

	width, height int
	screen        screen
	modal         modal
	modalSel      int

	input       string
	country     api.Country
	countryAuto bool   // set until the user picks one, so detection may fill it
	countryQ    string // country picker filter
	category    string
	relay       bool
	workers     int

	logs   []engine.Result
	logOff int
	epOff  int
	filter string
	picked int

	status   string
	statusAt time.Time

	hits         []hit
	suppressHits bool

	targets []engine.Stats
	health  []engine.EndpointHealth
	rate    []float64

	seqTotal, seqOk, seqFail int64
	lastTotal                int64
	lastTick                 time.Time
}

// New builds the model. An empty theme name falls back to the saved one.
func New(bank []api.Endpoint, eng *engine.Engine, events chan engine.Result, workers int, themeName string) *Model {
	if themeName == "" {
		themeName = LoadThemeName()
	}
	idx := ThemeIndex(themeName)
	m := &Model{
		bank:     bank,
		eng:      eng,
		events:   events,
		themeIdx: idx,
		st:       NewStyles(Themes[idx]),
		category: "sms",
		country:  api.DefaultCountry,
		workers:  workers,
		lastTick: time.Now(),
	}
	// The country is always the one the IP resolves to; a pick made here
	// holds for the session and is not remembered.
	m.countryAuto = true
	m.health = eng.EndpointHealth()
	// Nothing fires before the terms are read.
	m.modal = mdDisclaimer
	return m
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(waitEvent(m.events), tick(), detectCountry())
}

// detectCountry resolves the country by IP in the background; the UI never
// waits for the network.
func detectCountry() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), api.DetectTimeout)
		defer cancel()
		c, err := api.DetectCountry(ctx)
		if err != nil {
			return countryMsg{}
		}
		return countryMsg(c)
	}
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func waitEvent(ch chan engine.Result) tea.Cmd {
	return func() tea.Msg { return resultMsg(<-ch) }
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case resultMsg:
		m.pushLog(engine.Result(msg))
		return m, waitEvent(m.events)
	case countryMsg:
		m.adoptCountry(api.Country(msg))
		return m, nil
	case tickMsg:
		m.refresh()
		return m, tick()
	case tea.MouseMsg:
		return m, m.onMouse(msg)
	case tea.KeyMsg:
		return m, m.onKey(msg)
	}
	return m, nil
}

// ── state ────────────────────────────────────────────────────────────────────

func (m *Model) pushLog(r engine.Result) {
	m.logs = append(m.logs, r)
	if len(m.logs) > maxLogLines {
		m.logs = m.logs[len(m.logs)-maxLogLines:]
	}
	m.seqTotal++
	if r.Success {
		m.seqOk++
	} else {
		m.seqFail++
	}
	if r.Target != "" && len(m.targets) == 0 {
		m.targets = m.eng.Stats()
	}
}

func (m *Model) refresh() {
	m.targets = m.eng.Stats()
	m.health = m.eng.EndpointHealth()

	var total int64
	for _, s := range m.targets {
		total += s.Total
	}
	now := time.Now()
	if dt := now.Sub(m.lastTick).Seconds(); dt > 0 {
		m.rate = append(m.rate, float64(total-m.lastTotal)/dt)
		if len(m.rate) > 120 {
			m.rate = m.rate[len(m.rate)-120:]
		}
	}
	m.lastTotal = total
	m.lastTick = now

	if m.status != "" && now.Sub(m.statusAt) > statusLife {
		m.status = ""
	}
}

func (m *Model) say(s string) {
	m.status = s
	m.statusAt = time.Now()
}

// ── actions ──────────────────────────────────────────────────────────────────

func (m *Model) fire() {
	nums := api.ParseTargets(m.input, m.country)
	if len(nums) == 0 {
		m.say(m.st.Bad.Render("enter a number for " + m.country.Name))
		return
	}
	eps := api.Select(m.bank, m.category, m.relay)
	if len(eps) == 0 {
		m.say(m.st.Bad.Render("no endpoints for " + m.category))
		return
	}
	// A guarded number never starts.
	for _, n := range nums {
		if api.Protected(n) {
			m.modal, m.modalSel = mdBlocked, 0
			return
		}
	}

	started := 0
	for _, n := range nums {
		if err := m.eng.Start(n, m.category, eps); err == nil {
			started++
		}
	}
	m.targets = m.eng.Stats()
	if started == 0 {
		m.say(m.st.Warn.Render("those targets are already firing"))
		return
	}
	m.say(m.st.Ok.Render(fmt.Sprintf("firing %s · %d target(s) · %d endpoints · %d workers",
		m.category, started, len(eps), m.workers)))
	m.screen = scrLive
	m.logOff = 0
}

func (m *Model) stopAll() {
	n := m.eng.Running()
	m.eng.StopAll()
	m.targets = m.eng.Stats()
	if n > 0 {
		m.say(m.st.Warn.Render(fmt.Sprintf("stopped %d target(s) · %d requests sent", n, m.seqTotal)))
	}
}

func (m *Model) setCategory(cat string) {
	m.category = cat
	if n := len(api.Select(m.bank, cat, m.relay)); n > 0 {
		m.say(m.st.Dim.Render(fmt.Sprintf("%s · %d endpoints", cat, n)))
	}
}

// countries is the picker list, narrowed by whatever the user typed.
func (m *Model) countries() []api.Country {
	q := strings.ToLower(strings.TrimSpace(m.countryQ))
	if q == "" {
		return api.Countries
	}
	out := make([]api.Country, 0, len(api.Countries))
	for _, c := range api.Countries {
		if strings.Contains(strings.ToLower(c.Name), q) ||
			strings.Contains(strings.ToLower(c.ISO2), q) ||
			strings.Contains(c.Dial, q) {
			out = append(out, c)
		}
	}
	return out
}

func (m *Model) setCountry(c api.Country) {
	m.country = c
	m.countryAuto = false
	m.say(m.st.Dim.Render(c.Name + "  +" + c.Dial))
}

// adoptCountry applies an IP lookup, but only while the user has not chosen.
func (m *Model) adoptCountry(c api.Country) {
	if !m.countryAuto || c.ISO2 == "" || c.ISO2 == m.country.ISO2 {
		m.countryAuto = false
		return
	}
	m.country = c
	m.countryAuto = false
	m.say(m.st.Dim.Render("country from ip · " + c.Name + "  +" + c.Dial))
}

func (m *Model) openCountry() {
	m.modal = mdCountry
	m.countryQ = ""
	m.modalSel = 0
	for i, c := range api.Countries {
		if c.ISO2 == m.country.ISO2 {
			m.modalSel = i
			break
		}
	}
}

func (m *Model) setWorkers(n int) {
	m.workers = clampInt(n, 1, 64)
	m.eng.SetConcurrency(m.workers)
}

// applyTheme swaps the palette without persisting: the picker previews.
func (m *Model) applyTheme(i int) {
	i = clampInt(i, 0, len(Themes)-1)
	if i == m.themeIdx && m.st != nil {
		return
	}
	m.themeIdx = i
	m.st = NewStyles(Themes[i])
}

// commitTheme is the confirmed pick: preview plus persistence.
func (m *Model) commitTheme(i int) {
	m.applyTheme(i)
	SaveThemeName(Themes[m.themeIdx].Name)
}

// closeModal dismisses the dialog. A theme preview that was never confirmed
// snaps back, so esc really means cancel.
func (m *Model) closeModal() {
	if m.modal == mdTheme && m.themeIdx != m.themeBase {
		m.applyTheme(m.themeBase)
	}
	m.modal = mdNone
}

func (m *Model) scrollBy(d int) {
	switch m.screen {
	case scrLive:
		m.logOff = clampInt(m.logOff-d, 0, len(m.logs))
	case scrAPIs:
		rows := len(m.filtered())
		m.epOff = clampInt(m.epOff+d, 0, max(0, rows-1))
	}
}

func (m *Model) filtered() []api.Endpoint {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	if q == "" {
		return m.bank
	}
	out := make([]api.Endpoint, 0, len(m.bank))
	for _, e := range m.bank {
		if strings.Contains(strings.ToLower(e.Name), q) || strings.Contains(strings.ToLower(e.Category), q) {
			out = append(out, e)
		}
	}
	return out
}

// ── input: keys ──────────────────────────────────────────────────────────────

func (m *Model) onKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	if m.modal != mdNone {
		return m.modalKey(msg)
	}

	switch k {
	case "ctrl+c":
		m.eng.StopAll()
		return tea.Quit
	case "q":
		if m.eng.Running() > 0 {
			m.modal, m.modalSel = mdQuit, 0
			return nil
		}
		m.eng.StopAll()
		return tea.Quit
	case "esc":
		if m.screen == scrAPIs {
			m.filter, m.epOff = "", 0
		}
	case "tab", "right":
		m.screen = (m.screen + 1) % scrCount
	case "shift+tab", "left":
		m.screen = (m.screen + scrCount - 1) % scrCount
	case "?", "h":
		m.screen = scrHelp
	case "t":
		m.modal, m.modalSel, m.themeBase = mdTheme, m.themeIdx, m.themeIdx
	case "C":
		m.openCountry()
	case "enter":
		if m.screen == scrAPIs {
			return nil
		}
		m.fire()
	case "x":
		if m.eng.Running() > 0 {
			m.modal, m.modalSel = mdStop, 0
		}
	case "s":
		m.setCategory("sms")
	case "c":
		m.setCategory("call")
	case "w":
		m.setCategory("whatsapp")
	case "m":
		m.setCategory("mix")
	case "r":
		m.relay = !m.relay
		m.setCategory(m.category)
	case "[":
		m.setWorkers(m.workers - 1)
	case "]":
		m.setWorkers(m.workers + 1)
	case "up", "k":
		m.scrollBy(-1)
	case "down", "j":
		m.scrollBy(1)
	case "pgup":
		m.scrollBy(-10)
	case "pgdown":
		m.scrollBy(10)
	case "backspace", "ctrl+h":
		m.delDigit()
	case "ctrl+u":
		m.input = ""
	case "ctrl+l":
		m.clearLogs()
	default:
		if m.screen == scrAPIs {
			if len(msg.Runes) > 0 {
				m.filter += string(msg.Runes)
				m.epOff = 0
			}
			return nil
		}
		if m.screen == scrHelp {
			return nil
		}
		for _, r := range msg.Runes {
			if isNumberRune(r) {
				m.input += string(r)
			}
		}
	}
	return nil
}

func isNumberRune(r rune) bool {
	return r >= '0' && r <= '9' || r == '+' || r == '-' || r == ' ' || r == ',' || r == ';'
}

// clearLogs drops the feed. Session counters stay: they are the run's totals,
// the feed is just the window onto it.
func (m *Model) clearLogs() {
	if len(m.logs) == 0 {
		return
	}
	m.logs = m.logs[:0]
	m.logOff = 0
	m.say(m.st.Dim.Render("log cleared"))
}

func (m *Model) delDigit() {
	switch {
	case m.screen == scrAPIs && m.filter != "":
		rs := []rune(m.filter)
		m.filter = string(rs[:len(rs)-1])
	case m.input != "":
		rs := []rune(m.input)
		m.input = string(rs[:len(rs)-1])
	}
}

func (m *Model) modalKey(msg tea.KeyMsg) tea.Cmd {
	k := msg.String()
	n := m.modalCount()

	// The country list is long, so typing narrows it. Letters never reach the
	// shortcuts while this dialog is open.
	if m.modal == mdCountry {
		switch {
		case k == "backspace", k == "ctrl+h":
			if rs := []rune(m.countryQ); len(rs) > 0 {
				m.countryQ = string(rs[:len(rs)-1])
				m.modalSel = 0
			}
			return nil
		case len(msg.Runes) > 0:
			m.countryQ += string(msg.Runes)
			m.modalSel = 0
			return nil
		}
	}

	if m.modal == mdDisclaimer {
		switch k {
		case "esc", "q", "ctrl+c":
			m.eng.StopAll()
			return tea.Quit
		case "up", "k", "down", "j":
			m.modalSel = 1 - m.modalSel
		case "enter", " ":
			return m.modalAct(m.modalSel)
		}
		return nil
	}

	switch k {
	case "esc", "q":
		m.closeModal()
		return nil
	case "ctrl+c":
		m.closeModal()
		m.eng.StopAll()
		return tea.Quit
	case "up", "k":
		if n > 0 {
			m.moveSelection(-1)
		}
	case "down", "j":
		if n > 0 {
			m.moveSelection(1)
		}
	case "enter", " ":
		return m.modalAct(m.modalSel)
	}
	return nil
}

// moveSelection walks the open dialog's list. In the theme picker the move
// applies the palette immediately: you see the theme, not its name.
func (m *Model) moveSelection(d int) {
	n := m.modalCount()
	if n == 0 {
		return
	}
	m.modalSel = (m.modalSel + d + n) % n
	if m.modal == mdTheme {
		m.applyTheme(m.modalSel)
	}
}

func (m *Model) modalCount() int {
	switch m.modal {
	case mdTheme:
		return len(Themes)
	case mdCountry:
		return len(m.countries())
	case mdStop, mdQuit, mdDisclaimer:
		return 2
	case mdBlocked, mdAbout:
		return 1
	}
	return 0
}

func (m *Model) modalAct(i int) tea.Cmd {
	switch m.modal {
	case mdTheme:
		m.commitTheme(i)
		m.modal = mdNone
		m.say(m.st.Dim.Render("theme · " + Themes[m.themeIdx].Name))
	case mdCountry:
		list := m.countries()
		if i >= 0 && i < len(list) {
			m.setCountry(list[i])
		}
		m.modal = mdNone
	case mdStop:
		if i == 0 {
			m.stopAll()
		}
		m.modal = mdNone
	case mdQuit:
		if i == 0 {
			m.eng.StopAll()
			return tea.Quit
		}
		m.modal = mdNone
	case mdBlocked, mdAbout:
		m.modal = mdNone
	case mdDisclaimer:
		if i == 0 {
			m.modal = mdNone
			return nil
		}
		m.eng.StopAll()
		return tea.Quit
	}
	return nil
}

// ── input: mouse / touch ─────────────────────────────────────────────────────

func (m *Model) onMouse(msg tea.MouseMsg) tea.Cmd {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if m.modal != mdNone {
			m.moveSelection(-1)
			return nil
		}
		m.scrollBy(-3)
		return nil
	case tea.MouseButtonWheelDown:
		if m.modal != mdNone {
			m.moveSelection(1)
			return nil
		}
		m.scrollBy(3)
		return nil
	case tea.MouseButtonRight:
		if m.modal != mdNone {
			m.closeModal()
		} else if m.screen == scrAPIs {
			m.filter, m.epOff = "", 0
		}
		return nil
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return nil
	}
	for i := len(m.hits) - 1; i >= 0; i-- {
		if m.hits[i].r.has(msg.X, msg.Y) {
			return m.act(m.hits[i].id)
		}
	}
	return nil
}

func (m *Model) act(id string) tea.Cmd {
	switch {
	case id == "":
		return nil
	case id == "backdrop":
		if m.modal != mdDisclaimer {
			m.closeModal()
		}
	case strings.HasPrefix(id, "modal:"):
		i, err := strconv.Atoi(strings.TrimPrefix(id, "modal:"))
		if err != nil {
			return nil
		}
		return m.modalAct(i)
	case id == "fire":
		m.fire()
	case id == "stop":
		if m.eng.Running() > 0 {
			m.modal, m.modalSel = mdStop, 0
		}
	case id == "about":
		if m.modal == mdNone {
			m.modal, m.modalSel = mdAbout, 0
		}
	case id == "country":
		if m.modal == mdNone {
			m.openCountry()
		}
	case id == "relay":
		m.relay = !m.relay
		m.setCategory(m.category)
	case id == "workers-":
		m.setWorkers(m.workers - 1)
	case id == "workers+":
		m.setWorkers(m.workers + 1)
	case id == "logs:clear":
		m.clearLogs()
	case id == "clear":
		if m.screen == scrAPIs {
			m.filter, m.epOff = "", 0
		} else {
			m.input = ""
		}
	case id == "close":
		m.screen = scrFire
	case strings.HasPrefix(id, "nav:"):
		if i, err := strconv.Atoi(strings.TrimPrefix(id, "nav:")); err == nil {
			m.screen = screen(clampInt(i, 0, int(scrCount)-1))
		}
	case strings.HasPrefix(id, "cat:"):
		m.setCategory(strings.TrimPrefix(id, "cat:"))
	case strings.HasPrefix(id, "row:"):
		i, err := strconv.Atoi(strings.TrimPrefix(id, "row:"))
		if err != nil {
			return nil
		}
		rows := m.filtered()
		if i >= 0 && i < len(rows) {
			m.picked = i
			e := rows[i]
			m.say(m.st.Dim.Render(e.Name) + " " + m.st.Muted.Render(shortCat(e.Category)+" · "+e.Method))
		}
	case strings.HasPrefix(id, "scroll:"):
		switch strings.TrimPrefix(id, "scroll:") {
		case "up":
			m.scrollBy(-5)
		case "down":
			m.scrollBy(5)
		}
	}
	return nil
}
