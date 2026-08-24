package hydraulic

import (
	"fmt"
	"sync"
	"time"

	"heatpulse/internal/network"
)

type Candidate struct {
	PumpStage  int  `json:"pump_stage"`
	BypassOpen bool `json:"bypass_open"`
}

// Interlock serializes every pump/bypass transition for a zone behind a single
// lock. Both device families (pump staging and bypass positioning) mutate the
// same hydraulic envelope, so they must observe one consistent state when
// deciding who may run. The previous design used one mutex per device family
// (pumpMu / valveMu): a stage-up and a bypass-close that arrived together each
// validated against the same stable snapshot, both slept through their actuator
// window, and both committed — leaving the network in the exact combination the
// interlock exists to forbid (stage >= 3 with a closed bypass). Here every
// transition holds one lock across read-validate-actuate-commit, and the
// candidate is revalidated against the live zone state immediately before
// commit, so a concurrent partner can no longer slip in a contradictory change.
type Interlock struct {
	state *network.State
	mu    sync.Mutex
}

func NewInterlock(state *network.State) *Interlock {
	return &Interlock{state: state}
}

func (i *Interlock) Snapshot(zoneID string) (Candidate, error) {
	zone, ok := i.state.Get(zoneID)
	if !ok {
		return Candidate{}, fmt.Errorf("zone %s not found", zoneID)
	}
	return Candidate{PumpStage: zone.PumpStage, BypassOpen: zone.BypassOpen}, nil
}

func Validate(candidate Candidate) error {
	if candidate.PumpStage < 0 || candidate.PumpStage > 4 {
		return fmt.Errorf("pump stage %d outside operating envelope", candidate.PumpStage)
	}
	if candidate.PumpStage >= 3 && !candidate.BypassOpen {
		return fmt.Errorf("hydraulic interlock rejects stage %d with closed bypass", candidate.PumpStage)
	}
	return nil
}

// Transition applies an arbitrary candidate change atomically. The change
// callback receives the live zone state and returns the desired candidate; the
// result is validated against the interlock envelope before it is committed.
// Because the whole sequence runs under i.mu, concurrent transitions cannot
// validate against a snapshot that another transition is about to invalidate.
func (i *Interlock) Transition(zoneID string, change func(Candidate) (Candidate, error)) (network.Zone, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.state.Update(zoneID, func(zone *network.Zone) error {
		current := Candidate{PumpStage: zone.PumpStage, BypassOpen: zone.BypassOpen}
		candidate, err := change(current)
		if err != nil {
			return err
		}
		if err := Validate(candidate); err != nil {
			return err
		}
		zone.PumpStage = candidate.PumpStage
		zone.BypassOpen = candidate.BypassOpen
		return nil
	})
}

// actuate runs the read-validate-actuate-commit cycle for a single-field change
// under the interlock lock. The actuator delay models the physical travel time
// of the device; it is spent while holding the lock so that a partner operation
// for the same zone cannot observe a half-applied state and commit a forbidden
// combination. The candidate is rebuilt from the live zone state right before
// commit, guaranteeing the interlock decides on a consistent state.
func (i *Interlock) actuate(zoneID string, delay time.Duration, apply func(candidate *Candidate)) (network.Zone, error) {
	i.mu.Lock()
	defer i.mu.Unlock()

	zone, ok := i.state.Get(zoneID)
	if !ok {
		return network.Zone{}, fmt.Errorf("zone %s not found", zoneID)
	}

	// Validate the requested change against the consistent snapshot captured
	// under the lock. This catches obviously illegal requests before paying
	// the actuator delay.
	candidate := Candidate{PumpStage: zone.PumpStage, BypassOpen: zone.BypassOpen}
	apply(&candidate)
	if err := Validate(candidate); err != nil {
		return network.Zone{}, err
	}

	// Simulate the physical actuator travel. Held under the lock so a parallel
	// transition for this zone cannot race between validate and commit.
	if delay > 0 {
		time.Sleep(delay)
	}

	// Commit by re-deriving the candidate from the live zone state and
	// revalidating, so the persisted combination is guaranteed legal even if a
	// concurrent transition (or any future writer) changed the zone between the
	// initial snapshot and here.
	return i.state.Update(zoneID, func(zone *network.Zone) error {
		candidate := Candidate{PumpStage: zone.PumpStage, BypassOpen: zone.BypassOpen}
		apply(&candidate)
		if err := Validate(candidate); err != nil {
			return err
		}
		zone.PumpStage = candidate.PumpStage
		zone.BypassOpen = candidate.BypassOpen
		return nil
	})
}

func (i *Interlock) StagePump(zoneID string, stage int) (network.Zone, error) {
	return i.actuate(zoneID, 20*time.Millisecond, func(candidate *Candidate) {
		candidate.PumpStage = stage
	})
}

func (i *Interlock) SetBypass(zoneID string, open bool) (network.Zone, error) {
	return i.actuate(zoneID, 20*time.Millisecond, func(candidate *Candidate) {
		candidate.BypassOpen = open
	})
}
