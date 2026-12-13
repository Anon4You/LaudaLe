package engine

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"laudale/internal/api"
)

// indian is the fixture number used across engine tests.
func indian() api.Number {
	return api.Number{Dial: "91", National: "9876543210"}
}

// TestEngineCycle runs the real worker/feeder path against a local server:
// one endpoint accepts, one is permanently gone, one errors.
func TestEngineCycle(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"sent":true}`))
		case "/gone":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	eps := []api.Endpoint{
		{Name: "ok", URL: srv.URL + "/ok", Method: "POST", Body: `{"p":"{phone}"}`, Category: "sms", Headers: map[string]string{}},
		{Name: "gone", URL: srv.URL + "/gone", Method: "GET", Category: "sms", Headers: map[string]string{}},
		{Name: "boom", URL: srv.URL + "/boom", Method: "GET", Category: "sms", Headers: map[string]string{}},
	}

	var accepted, dead atomic.Int64
	eng := New(Options{
		Concurrency:   4,
		RefillAfter:   time.Hour, // keep the dead endpoint dead for this test
		DeadThreshold: 1,
		PauseMin:      time.Millisecond,
		PauseMax:      2 * time.Millisecond,
		OnResult: func(r Result) {
			if r.Success {
				accepted.Add(1)
			}
			if r.Dead {
				dead.Add(1)
			}
		},
	})

	if err := eng.Start(indian(), "sms", eps); err != nil {
		t.Fatal(err)
	}
	if eng.Running() != 1 {
		t.Fatalf("expected 1 running target, got %d", eng.Running())
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if accepted.Load() >= 5 && dead.Load() >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	stats := eng.Stats()
	eng.StopAll()

	if accepted.Load() < 5 {
		t.Fatalf("accepted %d, expected >= 5 (hits=%d)", accepted.Load(), hits.Load())
	}
	if dead.Load() != 1 {
		t.Fatalf("dead %d, expected exactly 1", dead.Load())
	}
	if len(stats) != 1 || stats[0].Success < 5 || stats[0].Dead < 1 {
		t.Fatalf("bad stats snapshot: %+v", stats)
	}
	if eng.Running() != 0 {
		t.Fatalf("target not removed after stop: %d", eng.Running())
	}
	if len(eng.EndpointHealth()) != 3 {
		t.Fatalf("health missing endpoints: %+v", eng.EndpointHealth())
	}
}

// TestStopHaltsTraffic proves stop actually stops the feeder.
func TestStopHaltsTraffic(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	eps := []api.Endpoint{{Name: "ok", URL: srv.URL, Method: "GET", Category: "sms"}}
	eng := New(Options{Concurrency: 8, RefillAfter: time.Hour})
	if err := eng.Start(indian(), "sms", eps); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	eng.StopAll()
	after := hits.Load()
	time.Sleep(300 * time.Millisecond)
	if hits.Load() != after {
		t.Fatalf("traffic continued after stop: %d -> %d", after, hits.Load())
	}
}
