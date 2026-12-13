// Package engine runs parallel endpoint cycles against a target.
package engine

import (
	"context"
	"errors"
	"io"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"regexp"

	"laudale/internal/api"
)

// endpointURL matches anything that would print an endpoint address. Errors from
// net/http quote the request URL, and those errors end up in the log.
var endpointURL = regexp.MustCompile(`https?://[^\s"']+`)

func scrubURLs(s string) string {
	return endpointURL.ReplaceAllString(s, "<endpoint hidden>")
}

// Result is one completed request.
type Result struct {
	Target   string
	Category string
	Name     string
	Status   int
	Err      string
	Latency  time.Duration
	Success  bool
	Relay    bool
	Dead     bool
	At       time.Time
}

// Options configures an Engine.
type Options struct {
	Client        *http.Client
	Concurrency   int
	RefillAfter   time.Duration
	DeadThreshold int
	PauseMin      time.Duration
	PauseMax      time.Duration
	OnResult      func(Result)
}

// Stats is a snapshot for one running target.
type Stats struct {
	Target   string
	Category string
	Total    int64
	Success  int64
	Failed   int64
	Dead     int64
	Running  bool
	Started  time.Time
}

// EndpointHealth is lifetime health for one endpoint, across targets.
type EndpointHealth struct {
	Name     string
	Category string
	Attempts int64
	Success  int64
	Failed   int64
	Dead     int64
}

// Target is one (number, category) campaign.
type Target struct {
	Phone    string // display form, +919876543210
	Number   api.Number
	Category string
	eps      []api.Endpoint
	ctx      context.Context
	cancel   context.CancelFunc

	total   atomic.Int64
	success atomic.Int64
	failed  atomic.Int64
	dead    atomic.Int64

	mu      sync.Mutex
	fails   map[int]int
	deadSet map[int]bool
	started time.Time
}

// Engine owns every running target.
type Engine struct {
	opts Options

	mu      sync.Mutex
	targets map[string]*Target
	wg      sync.WaitGroup

	conc atomic.Int64

	healthMu sync.Mutex
	health   map[string]*EndpointHealth
	healthAt map[string]int64
}

// New builds an Engine and fills in sane defaults.
func New(opts Options) *Engine {
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 8 * time.Second}
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = 15
	}
	if opts.RefillAfter <= 0 {
		opts.RefillAfter = 30 * time.Second
	}
	if opts.DeadThreshold <= 0 {
		opts.DeadThreshold = 2
	}
	if opts.PauseMin <= 0 {
		opts.PauseMin = 30 * time.Millisecond
	}
	if opts.PauseMax < opts.PauseMin {
		opts.PauseMax = 100 * time.Millisecond
	}
	e := &Engine{
		opts:     opts,
		targets:  make(map[string]*Target),
		health:   make(map[string]*EndpointHealth),
		healthAt: make(map[string]int64),
	}
	e.conc.Store(int64(opts.Concurrency))
	return e
}

// SetConcurrency changes the worker count used by targets started later.
func (e *Engine) SetConcurrency(n int) {
	if n > 0 && n <= 128 {
		e.conc.Store(int64(n))
	}
}

func key(n api.Number, category string) string { return category + "|" + n.ID() }

// Start launches workers for one target. A target already running is refused.
func (e *Engine) Start(n api.Number, category string, eps []api.Endpoint) error {
	if len(eps) == 0 {
		return errors.New("no endpoints selected for this category")
	}
	e.mu.Lock()
	if _, busy := e.targets[key(n, category)]; busy {
		e.mu.Unlock()
		return errors.New("target already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t := &Target{
		Phone:    n.E164(),
		Number:   n,
		Category: category,
		eps:      eps,
		ctx:      ctx,
		cancel:   cancel,
		fails:    make(map[int]int),
		deadSet:  make(map[int]bool),
		started:  time.Now(),
	}
	e.targets[key(n, category)] = t
	e.mu.Unlock()

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		e.runTarget(t)
		e.mu.Lock()
		delete(e.targets, key(n, category))
		e.mu.Unlock()
	}()
	return nil
}

// Stop cancels one target.
func (e *Engine) Stop(n api.Number, category string) {
	e.mu.Lock()
	t := e.targets[key(n, category)]
	e.mu.Unlock()
	if t != nil {
		t.cancel()
	}
}

// StopAll cancels everything and waits for the workers to unwind.
func (e *Engine) StopAll() {
	e.mu.Lock()
	all := make([]*Target, 0, len(e.targets))
	for _, t := range e.targets {
		all = append(all, t)
	}
	e.mu.Unlock()
	for _, t := range all {
		t.cancel()
	}
	e.wg.Wait()
}

// Refill returns the configured dead-endpoint revival interval.
func (e *Engine) Refill() time.Duration { return e.opts.RefillAfter }

// Running reports how many targets are live.
func (e *Engine) Running() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.targets)
}

// Stats snapshots every live target, sorted by phone.
func (e *Engine) Stats() []Stats {
	e.mu.Lock()
	targets := make([]*Target, 0, len(e.targets))
	for _, t := range e.targets {
		targets = append(targets, t)
	}
	e.mu.Unlock()

	out := make([]Stats, 0, len(targets))
	for _, t := range targets {
		out = append(out, Stats{
			Target:   t.Phone,
			Category: t.Category,
			Total:    t.total.Load(),
			Success:  t.success.Load(),
			Failed:   t.failed.Load(),
			Dead:     t.dead.Load(),
			Running:  t.ctx.Err() == nil,
			Started:  t.started,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}

// EndpointHealth returns lifetime per-endpoint counters, sorted by name.
func (e *Engine) EndpointHealth() []EndpointHealth {
	e.healthMu.Lock()
	defer e.healthMu.Unlock()
	out := make([]EndpointHealth, 0, len(e.health))
	for _, h := range e.health {
		out = append(out, *h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (e *Engine) runTarget(t *Target) {
	q := make(chan int, 256)
	go e.feed(t, q)

	var wg sync.WaitGroup
	for i := 0; i < int(e.conc.Load()); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-t.ctx.Done():
					return
				case idx, ok := <-q:
					if !ok {
						return
					}
					e.fire(t, idx)
				}
			}
		}()
	}
	wg.Wait()
}

// feed keeps the queue full for as long as the target lives: one pass over
// every non-dead endpoint, then breathe, then start over.
func (e *Engine) feed(t *Target, q chan<- int) {
	defer close(q)
	const breathe = 100 * time.Millisecond
	for {
		sent := 0
		for i := range t.eps {
			if t.isDead(i) {
				continue
			}
			select {
			case <-t.ctx.Done():
				return
			case q <- i:
				sent++
			}
		}
		if sent == 0 {
			select {
			case <-t.ctx.Done():
				return
			case <-time.After(e.opts.RefillAfter):
				t.resetDead()
			}
			continue
		}
		select {
		case <-t.ctx.Done():
			return
		case <-time.After(breathe):
		}
	}
}

func (e *Engine) fire(t *Target, idx int) {
	ep := t.eps[idx]
	res := Result{
		Target:   t.Phone,
		Category: t.Category,
		Name:     ep.Name,
		Relay:    ep.Relay,
		At:       time.Now(),
	}
	start := time.Now()

	req, err := ep.Request(t.ctx, t.Number)
	if err != nil {
		res.Err = scrubURLs(err.Error())
	} else if resp, err := e.opts.Client.Do(req); err != nil {
		if t.ctx.Err() != nil {
			return // cancelled mid-flight: not a real failure
		}
		res.Err = scrubURLs(err.Error())
	} else {
		res.Status = resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		res.Success = api.IsSuccess(resp.StatusCode)
		if !res.Success && api.IsDeadCode(resp.StatusCode) {
			res.Dead = t.markFail(idx, e.opts.DeadThreshold)
		}
	}
	res.Latency = time.Since(start)

	t.total.Add(1)
	if res.Success {
		t.success.Add(1)
	} else {
		t.failed.Add(1)
	}
	e.record(res)
	if e.opts.OnResult != nil {
		e.opts.OnResult(res)
	}
	if !res.Success {
		e.pause()
	}
}

func (e *Engine) pause() {
	spread := int64(e.opts.PauseMax - e.opts.PauseMin)
	d := e.opts.PauseMin
	if spread > 0 {
		d += time.Duration(rand.Int63n(spread))
	}
	time.Sleep(d)
}

func (e *Engine) record(res Result) {
	e.healthMu.Lock()
	defer e.healthMu.Unlock()
	h, ok := e.health[res.Name]
	if !ok {
		h = &EndpointHealth{Name: res.Name, Category: res.Category}
		e.health[res.Name] = h
	}
	h.Attempts++
	if res.Success {
		h.Success++
	} else {
		h.Failed++
	}
	if res.Dead {
		h.Dead++
	}
}

func (t *Target) isDead(idx int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.deadSet[idx]
}

func (t *Target) markFail(idx, threshold int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.deadSet[idx] {
		return false
	}
	t.fails[idx]++
	if t.fails[idx] >= threshold {
		t.deadSet[idx] = true
		t.dead.Add(1)
		return true
	}
	return false
}

func (t *Target) resetDead() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fails = make(map[int]int)
	t.deadSet = make(map[int]bool)
}
