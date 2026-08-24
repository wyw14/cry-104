package verifycase

import (
	"context"
	"testing"
	"time"

	"heatpulse/internal/audit"
	"heatpulse/internal/isolation"
	"heatpulse/internal/network"
	"heatpulse/internal/store"
	"heatpulse/internal/valve"
)

func TestLeakIsolationConfirmsReliefBeforeBoundaryClose(t *testing.T) {
	state := network.NewState([]network.Zone{{ID: "east", Phase: network.PhaseActive, PumpStage: 2, BypassOpen: true}})
	topology := network.NewTopology([]network.Section{{
		ID: "east-branch", ZoneID: "east", Upstream: "supply", Downstream: "return",
		BoundaryValves: []string{"east-bv-a", "east-bv-b"}, ReliefValve: "east-rv",
	}})
	relief := valve.NewReliefService(-time.Millisecond)
	boundaries := valve.NewBoundaryService()
	recorder := audit.NewRecorder(store.NewEventLog(t.TempDir() + "/events.jsonl"))
	service := isolation.NewService(topology, state, relief, boundaries, recorder)
	if _, err := service.Isolate(context.Background(), "east-branch", "operator"); err == nil {
		t.Fatal("isolation unexpectedly succeeded with failed relief path")
	}
	if commands := boundaries.Commands(); len(commands) != 0 {
		t.Fatalf("closed %d boundary valves before relief confirmation", len(commands))
	}
	if boundaries.IsClosed("east-bv-a") || boundaries.IsClosed("east-bv-b") {
		t.Fatal("failed relief path left a trapped closed section")
	}
}
