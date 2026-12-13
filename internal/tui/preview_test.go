package tui

import (
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"laudale/internal/engine"
)

var ansiSeq = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TestPreview prints the frames for eyeballing. Run with PREVIEW=1.
func TestPreview(t *testing.T) {
	if os.Getenv("PREVIEW") == "" {
		t.Skip("set PREVIEW=1 to dump frames")
	}
	Version = "1.0"

	sizes := [][2]int{{46, 34}, {80, 24}, {124, 40}, {30, 20}}
	for _, size := range sizes {
		m := newTestModel(t)
		m.width, m.height = size[0], size[1]

		for i := 0; i < 60; i++ {
			r := engine.Result{
				Name:     []string{"BigBasket_SMS", "Croma_Call", "1mg_SMS", "Rapido_SMS", "Zepto_SMS"}[i%5],
				Category: "sms", Target: "9876543210", Status: 200, Success: true,
				Latency: time.Duration(90+i*7) * time.Millisecond,
			}
			if i%7 == 0 {
				r.Success, r.Status = false, 404
				r.Dead = true
			}
			m.pushLog(r)
		}
		m.rate = []float64{3, 8, 12, 9, 15, 18, 14, 11, 16, 20, 17, 13, 19, 22, 18}

		dump := func(label string) {
			out := m.View()
			if os.Getenv("RAW") == "" {
				out = ansiSeq.ReplaceAllString(out, "")
			}
			fmt.Printf("\n=== %s %dx%d ===\n%s\n", label, size[0], size[1], out)
		}

		m.input = "9876543210"
		m.screen = scrFire
		dump("fire")
		m.screen = scrLive
		dump("live")
		m.screen = scrAPIs
		m.filter = "rapido"
		dump("apis")
		m.screen = scrHelp
		dump("help")
		m.screen = scrFire
		m.input = ""
		m.modal, m.modalSel = mdTheme, 5
		dump("theme")
		m.modal, m.modalSel = mdAbout, 0
		dump("about")
		m.modal, m.modalSel = mdDisclaimer, 0
		dump("disclaimer")
		m.countryQ = "united"
		m.modal, m.modalSel = mdCountry, 1
		dump("country")
	}
}
