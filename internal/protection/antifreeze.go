package protection

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"heatpulse/internal/exchanger"
)

type AntifreezeSession struct {
	ID        string    `json:"id"`
	StationID string    `json:"station_id"`
	Active    bool      `json:"active"`
	StartedAt time.Time `json:"started_at"`
	StoppedAt time.Time `json:"stopped_at,omitempty"`
}

type activeAntifreeze struct {
	session AntifreezeSession
	cancel  context.CancelFunc
	done    chan struct{}
}

// Antifreeze guards station antifreeze circulation. A session is a station
// safety conversation: its lifetime is bound to the application via the root
// context captured in StartBackground, never to the caller's request context.
// When the operator's browser connection drops, the underlying HTTP request is
// cancelled, but the circulation pump keeps running against station state until
// Stop is invoked or the service shuts down via Close.
type Antifreeze struct {
	runner   *exchanger.CirculationRunner
	mu       sync.RWMutex
	active   map[string]*activeAntifreeze
	rootCtx  context.Context
	rootStop context.CancelFunc
}

func NewAntifreeze(runner *exchanger.CirculationRunner) *Antifreeze {
	return &Antifreeze{runner: runner, active: make(map[string]*activeAntifreeze)}
}

// StartBackground captures the application lifecycle context that every session
// derives from. The first call wins; later calls are no-ops. When root is
// cancelled (service shutdown), every running session is halted.
func (a *Antifreeze) StartBackground(root context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rootCtx != nil {
		return
	}
	ctx, cancel := context.WithCancel(root)
	a.rootCtx, a.rootStop = ctx, cancel
}

// background returns the lifecycle context, defaulting to the process background
// when StartBackground was never called so that protection still works.
func (a *Antifreeze) background() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rootCtx == nil {
		ctx, cancel := context.WithCancel(context.Background())
		a.rootCtx, a.rootStop = ctx, cancel
	}
	return a.rootCtx
}

// Start begins an antifreeze circulation session for a station. requestContext
// is the caller's HTTP request context and is used only to refuse starting over
// a request that is already cancelled; it must never become the parent of the
// session. The session derives from the application background context, so a
// dropped browser connection leaves the circulation pump running.
func (a *Antifreeze) Start(requestContext context.Context, stationID string) (AntifreezeSession, error) {
	if err := requestContext.Err(); err != nil {
		return AntifreezeSession{}, err
	}
	background := a.background()
	a.mu.Lock()
	if current := a.active[stationID]; current != nil {
		a.mu.Unlock()
		return current.session, fmt.Errorf("antifreeze already active for %s", stationID)
	}
	session := AntifreezeSession{ID: uuid.NewString(), StationID: stationID, Active: true, StartedAt: time.Now().UTC()}
	ctx, cancel := context.WithCancel(background)
	current := &activeAntifreeze{session: session, cancel: cancel, done: make(chan struct{})}
	a.active[stationID] = current
	a.mu.Unlock()
	started := make(chan struct{})
	go func() {
		defer close(current.done)
		a.runner.Run(ctx, stationID, started)
	}()
	select {
	case <-started:
		return session, nil
	case <-time.After(time.Second):
		// The worker never confirmed startup; tear it down so the station is not
		// left with a phantom session the operator believes is protecting it.
		a.abort(stationID, current, cancel)
		return AntifreezeSession{}, fmt.Errorf("antifreeze circulation did not start")
	}
}

// abort removes a session that is no longer wanted (startup failure or stop) and
// waits for its worker to exit. It is a no-op if the session was already taken
// out of the active map by a concurrent Stop, so cancel only fires once.
func (a *Antifreeze) abort(stationID string, current *activeAntifreeze, cancel context.CancelFunc) {
	a.mu.Lock()
	if live, ok := a.active[stationID]; ok && live == current {
		delete(a.active, stationID)
	}
	a.mu.Unlock()
	cancel()
	<-current.done
}

// Stop ends a station's antifreeze session and waits for the circulation worker
// to exit completely so the pump is guaranteed to be stopped on return.
func (a *Antifreeze) Stop(stationID string) (AntifreezeSession, error) {
	a.mu.Lock()
	current := a.active[stationID]
	if current == nil {
		a.mu.Unlock()
		return AntifreezeSession{}, fmt.Errorf("antifreeze not active for %s", stationID)
	}
	delete(a.active, stationID)
	current.cancel()
	a.mu.Unlock()
	select {
	case <-current.done:
	case <-time.After(time.Second):
		return AntifreezeSession{}, fmt.Errorf("antifreeze worker did not stop")
	}
	current.session.Active = false
	current.session.StoppedAt = time.Now().UTC()
	return current.session, nil
}

func (a *Antifreeze) Session(stationID string) (AntifreezeSession, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	current := a.active[stationID]
	if current == nil {
		return AntifreezeSession{}, false
	}
	return current.session, true
}

func (a *Antifreeze) Running(stationID string) bool {
	return a.runner.Running(stationID)
}

// Close stops every running session and cancels the lifecycle context. It is
// the only path, besides an explicit per-station Stop, that ends protection.
func (a *Antifreeze) Close() {
	a.mu.RLock()
	ids := make([]string, 0, len(a.active))
	for stationID := range a.active {
		ids = append(ids, stationID)
	}
	a.mu.RUnlock()
	for _, stationID := range ids {
		_, _ = a.Stop(stationID)
	}
	a.mu.Lock()
	if a.rootStop != nil {
		a.rootStop()
	}
	a.mu.Unlock()
}
