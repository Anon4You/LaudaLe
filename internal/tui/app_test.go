package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"laudale/internal/api"
	"laudale/internal/engine"
)

func newTestModel(t *testing.T) *Model {
	t.Helper()
	// Theme picks persist to the user config dir; keep tests out of it.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bank, err := api.Load()
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New(engine.Options{Concurrency: 4})
	m := New(bank, eng, make(chan engine.Result, 8), 4, "mocha")
	m.width, m.height = 46, 34
	m.modal = mdNone // the launch terms are covered by TestDisclaimer
	return m
}

// indian is the fixture number used across UI tests.
func indian() api.Number {
	return api.Number{Dial: "91", National: "9876543210"}
}

func key(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func tap(m *Model, x, y int) tea.Cmd {
	return m.onMouse(tea.MouseMsg{
		X: x, Y: y,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
}

// press renders once, finds the region with this id, and taps its centre.
func press(m *Model, t *testing.T, id string) tea.Cmd {
	t.Helper()
	m.View()
	for _, h := range m.hits {
		if h.id == id {
			return tap(m, h.r.x+h.r.w/2, h.r.y)
		}
	}
	t.Fatalf("no tap target %q in view %d (have %d targets)", id, m.screen, len(m.hits))
	return nil
}

func TestBannerGrid(t *testing.T) {
	if len(bannerLines) != 5 {
		t.Fatalf("banner rows = %d, want 5", len(bannerLines))
	}
	for i, line := range bannerLines {
		if w := lipgloss.Width(line); w != bannerWidth {
			t.Fatalf("row %d width = %d, want %d", i, w, bannerWidth)
		}
	}
}

func TestWindowFitsTerminal(t *testing.T) {
	m := newTestModel(t)
	for _, size := range [][2]int{{46, 34}, {30, 20}, {60, 24}, {80, 24}, {120, 40}, {20, 12}} {
		m.width, m.height = size[0], size[1]
		for view := screen(0); view < scrCount; view++ {
			m.screen = view
			out := m.View()
			lines := strings.Split(out, "\n")
			if len(lines) != size[1] {
				t.Fatalf("%dx%d view %d: %d lines", size[0], size[1], view, len(lines))
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w != size[0] {
					t.Fatalf("%dx%d view %d line %d: width %d (%q)", size[0], size[1], view, i, w, line)
				}
			}
			// Every tap target has to land inside the frame, or touches go dead.
			for _, h := range m.hits {
				if h.r.x < 0 || h.r.y < 0 || h.r.x+h.r.w > size[0] || h.r.y+h.r.h > size[1] {
					t.Fatalf("%dx%d view %d: target %q at %+v is off screen",
						size[0], size[1], view, h.id, h.r)
				}
			}
			if len(m.hits) == 0 {
				t.Fatalf("%dx%d view %d: no tap targets", size[0], size[1], view)
			}
		}

		// Dialogs are laid over a live frame; they must fit too.
		for _, mod := range []modal{mdTheme, mdCountry, mdStop, mdQuit, mdDisclaimer, mdBlocked} {
			m.screen = scrFire
			m.modal, m.modalSel = mod, 0
			for i, line := range strings.Split(m.View(), "\n") {
				if w := lipgloss.Width(line); w != size[0] {
					t.Fatalf("%dx%d modal %d line %d: width %d", size[0], size[1], mod, i, w)
				}
			}
		}
		m.modal = mdNone
	}
}

func TestAboutButton(t *testing.T) {
	m := newTestModel(t)
	press(m, t, "about")
	if m.modal != mdAbout {
		t.Fatalf("header button opened modal %d", m.modal)
	}
	out := m.View()
	for _, want := range []string{"ABOUT", "Alienkrishn", "github.com", "endpoints"} {
		if !strings.Contains(out, want) {
			t.Fatalf("about window has no %q", want)
		}
	}
	press(m, t, "modal:0")
	if m.modal != mdNone {
		t.Fatalf("ok left modal %d", m.modal)
	}
}

func TestDisclaimer(t *testing.T) {
	m := newTestModel(t)
	m.modal = mdDisclaimer // as New leaves it

	out := m.View()
	for _, want := range []string{"DISCLAIMER", "accept", "cancel"} {
		if !strings.Contains(out, want) {
			t.Fatalf("frame has no %q", want)
		}
	}
	// Taps on the terms other than the buttons do nothing.
	if len(m.hits) != 3 { // backdrop + two buttons
		t.Fatalf("targets = %d", len(m.hits))
	}

	// Accept closes it and the app stays.
	if cmd := m.onKey(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Fatalf("accept returned a command: %v", cmd())
	}
	if m.modal != mdNone {
		t.Fatalf("accept left modal %d", m.modal)
	}

	// Cancel exits.
	m.modal, m.modalSel = mdDisclaimer, 1
	if cmd := m.modalAct(1); cmd == nil {
		t.Fatal("cancel did not quit")
	}
	// esc is cancel too.
	m.modal = mdDisclaimer
	if cmd := m.onKey(tea.KeyMsg{Type: tea.KeyEsc}); cmd == nil {
		t.Fatal("esc did not quit")
	}
	// A backdrop tap leaves the terms up.
	m.modal = mdDisclaimer
	m.View()
	if cmd := m.act("backdrop"); cmd != nil || m.modal != mdDisclaimer {
		t.Fatalf("backdrop dismissed the terms (modal %d)", m.modal)
	}
}

func TestTypingAndBackspace(t *testing.T) {
	m := newTestModel(t)
	for _, r := range "9876543210" {
		m.onKey(key(string(r)))
	}
	if m.input != "9876543210" {
		t.Fatalf("input = %q", m.input)
	}
	m.onKey(tea.KeyMsg{Type: tea.KeyBackspace})
	if m.input != "987654321" {
		t.Fatalf("after backspace input = %q", m.input)
	}
	m.onKey(tea.KeyMsg{Type: tea.KeyCtrlU})
	if m.input != "" {
		t.Fatalf("ctrl+u left %q", m.input)
	}
}

func TestClearLogsLeavesCounters(t *testing.T) {
	m := newTestModel(t)
	for i := 0; i < 40; i++ {
		m.pushLog(engine.Result{Name: "x", Status: 200, Success: true, Target: "9876543210"})
	}
	m.screen = scrLive
	press(m, t, "logs:clear")
	if len(m.logs) != 0 {
		t.Fatalf("logs = %d, want 0", len(m.logs))
	}
	if m.seqTotal != 40 {
		t.Fatalf("counter reset on clear: %d", m.seqTotal)
	}
	m.onKey(tea.KeyMsg{Type: tea.KeyCtrlL})
	if len(m.logs) != 0 {
		t.Fatal("ctrl+l did not survive an empty log")
	}
}

func TestTapCategoryAndWorkers(t *testing.T) {
	m := newTestModel(t)
	press(m, t, "cat:call")
	if m.category != "call" {
		t.Fatalf("category = %q", m.category)
	}
	before := m.workers
	press(m, t, "workers+")
	if m.workers != before+1 {
		t.Fatalf("workers = %d, want %d", m.workers, before+1)
	}
	press(m, t, "relay")
	if !m.relay {
		t.Fatal("relay did not toggle")
	}
}

func TestTapFireStartsEngine(t *testing.T) {
	m := newTestModel(t)
	for _, r := range "9876543210" {
		m.input += string(r)
	}
	press(m, t, "fire")
	if m.screen != scrLive {
		t.Fatalf("screen = %d, want live", m.screen)
	}
	if m.eng.Running() != 1 {
		t.Fatalf("running = %d, want 1", m.eng.Running())
	}
	m.eng.StopAll()
}

func TestStopModalNeedsConfirm(t *testing.T) {
	m := newTestModel(t)
	if err := m.eng.Start(indian(), "sms", api.Select(m.bank, "sms", false)); err != nil {
		t.Fatal(err)
	}
	m.screen = scrLive

	press(m, t, "stop")
	if m.modal != mdStop {
		t.Fatalf("modal = %d, want stop confirm", m.modal)
	}
	if m.eng.Running() != 1 {
		t.Fatal("engine stopped before confirming")
	}
	m.modalSel = 1 // cancel
	m.modalAct(m.modalSel)
	if m.modal != mdNone || m.eng.Running() != 1 {
		t.Fatal("cancel did not preserve the running target")
	}

	press(m, t, "stop")
	m.modalSel = 0 // confirm
	m.modalAct(m.modalSel)
	if m.eng.Running() != 0 {
		t.Fatal("confirm did not stop the engine")
	}
}

func TestNavAndHelp(t *testing.T) {
	m := newTestModel(t)
	for i := 0; i < int(scrCount); i++ {
		press(m, t, "nav:"+string(rune('0'+i)))
		if int(m.screen) != i {
			t.Fatalf("nav %d → screen %d", i, m.screen)
		}
	}
	press(m, t, "close")
	if m.screen != scrFire {
		t.Fatalf("close → screen %d", m.screen)
	}
}

func TestThemePickerApplies(t *testing.T) {
	m := newTestModel(t)
	press(m, t, "nav:3")
	m.onKey(key("t"))
	if m.modal != mdTheme {
		t.Fatalf("modal = %d, want theme", m.modal)
	}
	m.View()
	press(m, t, "modal:3")
	if m.themeIdx != 3 {
		t.Fatalf("themeIdx = %d, want 3", m.themeIdx)
	}
	if m.st.T.Name != Themes[3].Name {
		t.Fatalf("styles not rebuilt: %q", m.st.T.Name)
	}
}

func TestThemePreviewRevertAndCommit(t *testing.T) {
	m := newTestModel(t)
	start := m.themeIdx

	m.onKey(key("t"))
	m.onKey(tea.KeyMsg{Type: tea.KeyDown})
	if m.themeIdx == start {
		t.Fatal("arrow did not preview a theme")
	}
	if m.st.T.Name != Themes[m.themeIdx].Name {
		t.Fatal("styles did not follow the selection")
	}
	if got := LoadThemeName(); got != "" {
		t.Fatalf("preview was persisted: %q", got)
	}

	m.onKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.modal != mdNone || m.themeIdx != start {
		t.Fatalf("esc left theme %d, want %d", m.themeIdx, start)
	}

	m.onKey(key("t"))
	m.onKey(tea.KeyMsg{Type: tea.KeyDown})
	m.onKey(tea.KeyMsg{Type: tea.KeyEnter})
	if m.modal != mdNone {
		t.Fatal("enter did not close the picker")
	}
	if got, want := LoadThemeName(), Themes[m.themeIdx].Name; got != want {
		t.Fatalf("saved %q, want %q", got, want)
	}
}

func TestCountryFromIPUntilPicked(t *testing.T) {
	m := newTestModel(t)
	// Every launch starts neutral and waits for the lookup, whatever is on disk.
	if !m.countryAuto {
		t.Fatal("fresh model should still accept an ip lookup")
	}
	if m.country.ISO2 != api.DefaultCountry.ISO2 {
		t.Fatalf("fresh model starts at %s, want the default", m.country.ISO2)
	}
	m.Update(countryMsg(api.LookupCountry("GB")))
	if m.country.ISO2 != "GB" {
		t.Fatalf("country = %s", m.country.ISO2)
	}

	// Once the user picks, a later lookup must not overwrite it.
	m.setCountry(api.LookupCountry("JP"))
	m.Update(countryMsg(api.LookupCountry("FR")))
	if m.country.ISO2 != "JP" {
		t.Fatalf("ip lookup overrode a manual pick: %s", m.country.ISO2)
	}
}

func TestCountryPicker(t *testing.T) {
	m := newTestModel(t)
	if m.country.ISO2 != "IN" {
		t.Fatalf("default country = %s", m.country.ISO2)
	}
	press(m, t, "country")
	if m.modal != mdCountry {
		t.Fatalf("modal = %d, want country", m.modal)
	}
	for _, r := range "kingdom" {
		m.onKey(key(string(r)))
	}
	list := m.countries()
	if len(list) == 0 || list[0].ISO2 != "GB" {
		t.Fatalf("filter matched %v", list)
	}
	m.View()
	press(m, t, "modal:0")
	if m.country.ISO2 != "GB" {
		t.Fatalf("country = %s", m.country.ISO2)
	}

	// The number is parsed against the selected country.
	for _, r := range "07911123456" {
		m.onKey(key(string(r)))
	}
	m.fire()
	if m.eng.Running() != 1 {
		t.Fatalf("running = %d", m.eng.Running())
	}
	if got := m.targets; len(got) > 0 && got[0].Target != "+447911123456" {
		t.Fatalf("target = %s", got[0].Target)
	}
	m.eng.StopAll()
}

func TestArrowsMoveScreens(t *testing.T) {
	m := newTestModel(t)
	right := tea.KeyMsg{Type: tea.KeyRight}
	left := tea.KeyMsg{Type: tea.KeyLeft}

	m.onKey(right)
	if m.screen != scrLive {
		t.Fatalf("right -> screen %d, want live", m.screen)
	}
	m.onKey(left)
	if m.screen != scrFire {
		t.Fatalf("left -> screen %d, want fire", m.screen)
	}
	// It wraps both ways, like tab.
	m.onKey(left)
	if m.screen != scrCount-1 {
		t.Fatalf("left from fire -> screen %d, want the last", m.screen)
	}
	m.onKey(right)
	if m.screen != scrFire {
		t.Fatalf("right from the last -> screen %d, want fire", m.screen)
	}
}

func TestEndpointsFilterAndRow(t *testing.T) {
	m := newTestModel(t)
	m.screen = scrAPIs
	for _, r := range "rapido" {
		m.onKey(key(string(r)))
	}
	if got := len(m.filtered()); got == 0 || got == len(m.bank) {
		t.Fatalf("filter matched %d of %d", got, len(m.bank))
	}
	m.View()
	if len(m.hits) == 0 {
		t.Fatal("no tap targets on the endpoints screen")
	}
	press(m, t, "row:0")
	if m.status == "" {
		t.Fatal("tapping a row reported nothing")
	}
	m.onKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.filter != "" {
		t.Fatalf("esc left filter %q", m.filter)
	}
}

func TestScrollDoesNotPanic(t *testing.T) {
	m := newTestModel(t)
	for i := 0; i < 300; i++ {
		m.pushLog(engine.Result{Name: "x", Status: 200, Success: true, Target: "9876543210"})
	}
	m.screen = scrLive
	m.View()
	m.onMouse(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	if m.logOff != 3 {
		t.Fatalf("logOff = %d, want 3", m.logOff)
	}
	for i := 0; i < 500; i++ {
		m.onMouse(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	}
	if m.logOff != 0 {
		t.Fatalf("logOff = %d, want 0", m.logOff)
	}
	m.View()
}

func TestQuitStopsEngine(t *testing.T) {
	m := newTestModel(t)
	if err := m.eng.Start(indian(), "sms", api.Select(m.bank, "sms", false)); err != nil {
		t.Fatal(err)
	}
	cmd := m.onKey(key("q"))
	if m.modal != mdQuit {
		t.Fatalf("q while running should confirm, modal = %d", m.modal)
	}
	m.modalSel = 0
	if cmd := m.modalAct(0); cmd == nil {
		t.Fatal("confirm quit returned no command")
	}
	if m.eng.Running() != 0 {
		t.Fatal("engine still running after quit")
	}
	_ = cmd
}
