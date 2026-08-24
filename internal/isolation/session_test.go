package isolation

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"heatpulse/internal/audit"
	"heatpulse/internal/network"
	"heatpulse/internal/store"
	"heatpulse/internal/valve"
)

func testService(t *testing.T, reliefDelay time.Duration) (*Service, *network.Topology, *network.State, *valve.ReliefService, *valve.BoundaryService) {
	t.Helper()
	topology := network.NewTopology([]network.Section{
		{ID: "east-branch", ZoneID: "east", Upstream: "east-supply", Downstream: "east-return", BoundaryValves: []string{"east-bv-a", "east-bv-b"}, ReliefValve: "east-rv"},
	})
	if err := topology.Validate(); err != nil {
		t.Fatalf("topology validate: %v", err)
	}
	state := network.NewState([]network.Zone{{ID: "east", Name: "东支线", Phase: network.PhaseActive, PumpStage: 2, BypassOpen: true, SupplyPressure: 0.76, ReturnPressure: 0.45}})
	relief := valve.NewReliefService(reliefDelay)
	boundaries := valve.NewBoundaryService()
	recorder := audit.NewRecorder(store.NewEventLog(filepath.Join(t.TempDir(), "events.jsonl")))
	return NewService(topology, state, relief, boundaries, recorder), topology, state, relief, boundaries
}

// TestIsolateOpensReliefBeforeBoundary verifies the corrected isolation
// sequence: the relief channel must be confirmed open before any boundary
// valve closes, so no sealed pressurized segment forms between the two
// boundaries. The operation timestamps record relief-before-boundary.
func TestIsolateOpensReliefBeforeBoundary(t *testing.T) {
	service, _, _, relief, boundaries := testService(t, time.Millisecond)

	session, err := service.Isolate(context.Background(), "east-branch", "leak-protection")
	if err != nil {
		t.Fatalf("isolate: %v", err)
	}
	if !relief.IsOpen("east-rv") {
		t.Fatal("relief valve should be open after isolation")
	}
	if !boundaries.IsClosed("east-bv-a") || !boundaries.IsClosed("east-bv-b") {
		t.Fatal("boundary valves should be closed after isolation")
	}
	if session.Status != StatusCompleted {
		t.Fatalf("status = %s, want %s", session.Status, StatusCompleted)
	}
	if len(session.Boundaries) != 2 {
		t.Fatalf("boundaries = %d, want 2", len(session.Boundaries))
	}
	// Operation record: relief open strictly before every boundary close.
	for _, boundary := range session.Boundaries {
		if !session.Relief.Open {
			t.Fatal("relief proof must be open before boundary closure")
		}
		if session.Relief.At.After(boundary.At) {
			t.Fatalf("relief opened at %s after boundary %s closed at %s", session.Relief.At, boundary.ValveID, boundary.At)
		}
	}
	// Command log order: relief must precede the first boundary.
	commands := boundaries.Commands()
	if len(commands) != 2 {
		t.Fatalf("boundary commands = %d, want 2", len(commands))
	}
	if session.Relief.At.After(commands[0].At) {
		t.Fatalf("relief open recorded after first boundary close: relief=%s first=%s", session.Relief.At, commands[0].At)
	}
}

// TestIsolateReliefFailureLeavesBoundariesOpen verifies that when the relief
// path cannot be established, no boundary valve is closed. A failed relief
// must not allow a sealed, pressurized segment to form.
func TestIsolateReliefFailureLeavesBoundariesOpen(t *testing.T) {
	service, _, _, relief, boundaries := testService(t, -time.Millisecond)

	session, err := service.Isolate(context.Background(), "east-branch", "leak-protection")
	if err == nil {
		t.Fatal("isolate should fail when relief driver unavailable")
	}
	if session.Status != StatusFailed {
		t.Fatalf("status = %s, want %s", session.Status, StatusFailed)
	}
	if relief.IsOpen("east-rv") {
		t.Fatal("relief valve should remain closed on driver failure")
	}
	if boundaries.IsClosed("east-bv-a") || boundaries.IsClosed("east-bv-b") {
		t.Fatal("boundary valves must not close when relief channel is unavailable")
	}
	if len(session.Boundaries) != 0 {
		t.Fatalf("boundaries = %d, want 0 on relief failure", len(session.Boundaries))
	}
}
