package recovery

import (
	"path/filepath"
	"testing"

	"heatpulse/internal/audit"
	"heatpulse/internal/dispatch"
	"heatpulse/internal/station"
	"heatpulse/internal/store"
)

// newReconnector wires the reconnector against an in-memory registry and an
// event log rooted at a per-test temp directory, mirroring the assembly in
// api.NewApp but without the network.
func newReconnector(t *testing.T, stations []station.Station) *Reconnector {
	t.Helper()
	registry := station.NewRegistry(stations)
	buffer := dispatch.NewBuffer()
	commands := station.NewCommandService(registry)
	events := store.NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	recorder := audit.NewRecorder(events)
	return NewReconnector(buffer, registry, commands, recorder)
}

// TestReconnectStaleEpochDoesNotClobberLiveTarget reproduces the滨河站 (binhe)
// failover replay. While the station was offline the old controller queued an
// 82°C setpoint (epoch 1); the controller then failed over to epoch 2 and queued
// 68°C. On reconnect the retired 82°C command must be rejected without touching
// the field, and the live 68°C target must remain in force instead of being
// clobbered back to the stale value.
func TestReconnectStaleEpochDoesNotClobberLiveTarget(t *testing.T) {
	reconnector := newReconnector(t, []station.Station{
		{ID: "binhe", Name: "滨河站", ZoneID: "east", Online: false, TargetCelsius: 66, TargetRevision: 1, ControllerEpoch: 1},
	})
	registry, buffer := reconnector.stations, reconnector.buffer

	// Offline queue: retired-epoch 82°C before the new 68°C, with a higher
	// sequence so that a sequence-only replay would apply it last and win.
	if _, err := buffer.Enqueue("binhe", 1, 7, 82); err != nil {
		t.Fatalf("enqueue stale command: %v", err)
	}
	if _, err := buffer.Enqueue("binhe", 2, 3, 68); err != nil {
		t.Fatalf("enqueue live command: %v", err)
	}

	result, err := reconnector.Reconnect("binhe", 2)
	if err != nil {
		t.Fatalf("Reconnect: %v", err)
	}

	if len(result.Applied) != 1 || result.Applied[0].Celsius != 68 {
		t.Fatalf("only the live 68°C command should be applied, got applied=%+v", result.Applied)
	}
	if len(result.Rejected) != 1 || result.Rejected[0].Celsius != 82 {
		t.Fatalf("the stale 82°C command should be rejected, got rejected=%+v", result.Rejected)
	}
	if result.Rejected[0].Status != "rejected_old_epoch" {
		t.Fatalf("rejected command should be marked rejected_old_epoch, got %q", result.Rejected[0].Status)
	}
	item, ok := registry.Get("binhe")
	if !ok {
		t.Fatalf("station binhe missing after reconnect")
	}
	if item.TargetCelsius != 68 {
		t.Fatalf("field target must hold the live 68°C, not the stale 82°C; got %.1f", item.TargetCelsius)
	}
	if item.ControllerEpoch != 2 {
		t.Fatalf("controller epoch must advance to the live generation 2, got %d", item.ControllerEpoch)
	}
	if !item.Online {
		t.Fatalf("station should be marked online after reconnect")
	}
}

// TestReconnectReplaysLiveEpochInSequence confirms that multiple commands still
// valid under the current generation are补发 (replayed) in sequence order, so
// the newest valid setpoint wins.
func TestReconnectReplaysLiveEpochInSequence(t *testing.T) {
	reconnector := newReconnector(t, []station.Station{
		{ID: "binhe", Name: "滨河站", ZoneID: "east", Online: false, TargetCelsius: 66, TargetRevision: 1, ControllerEpoch: 1},
	})
	registry, buffer := reconnector.stations, reconnector.buffer
	for _, queued := range []struct {
		epoch, sequence uint64
		celsius         float64
	}{
		{2, 9, 70},
		{2, 4, 68},
		{2, 6, 69},
	} {
		if _, err := buffer.Enqueue("binhe", queued.epoch, queued.sequence, queued.celsius); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}

	result, err := reconnector.Reconnect("binhe", 2)
	if err != nil {
		t.Fatalf("Reconnect: %v", err)
	}
	if len(result.Rejected) != 0 {
		t.Fatalf("no commands should be rejected for the live epoch, got %+v", result.Rejected)
	}
	if len(result.Applied) != 3 {
		t.Fatalf("all three live commands should be replayed, got %d", len(result.Applied))
	}
	for i, want := range []uint64{4, 6, 9} {
		if result.Applied[i].Sequence != want {
			t.Fatalf("applied[%d] sequence = %d, want %d", i, result.Applied[i].Sequence, want)
		}
	}
	item, _ := registry.Get("binhe")
	if item.TargetCelsius != 70 {
		t.Fatalf("newest valid setpoint (70°C) must win after ordered replay, got %.1f", item.TargetCelsius)
	}
}
