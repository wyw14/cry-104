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

type Interlock struct {
	state   *network.State
	mu      sync.Mutex
	pumpMu  sync.Mutex
	valveMu sync.Mutex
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

func (i *Interlock) StagePump(zoneID string, stage int) (network.Zone, error) {
	i.pumpMu.Lock()
	defer i.pumpMu.Unlock()
	candidate, err := i.Snapshot(zoneID)
	if err != nil {
		return network.Zone{}, err
	}
	candidate.PumpStage = stage
	if err := Validate(candidate); err != nil {
		return network.Zone{}, err
	}
	time.Sleep(20 * time.Millisecond)
	return i.state.Update(zoneID, func(zone *network.Zone) error {
		zone.PumpStage = stage
		return nil
	})
}

func (i *Interlock) SetBypass(zoneID string, open bool) (network.Zone, error) {
	i.valveMu.Lock()
	defer i.valveMu.Unlock()
	candidate, err := i.Snapshot(zoneID)
	if err != nil {
		return network.Zone{}, err
	}
	candidate.BypassOpen = open
	if err := Validate(candidate); err != nil {
		return network.Zone{}, err
	}
	time.Sleep(20 * time.Millisecond)
	return i.state.Update(zoneID, func(zone *network.Zone) error {
		zone.BypassOpen = open
		return nil
	})
}
