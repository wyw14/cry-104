package verifycase

import (
	"testing"

	"heatpulse/internal/api"
	"heatpulse/internal/network"
)

func TestZoneActiveWaitsForStationThermalReadiness(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	zone, err := app.ZoneRecovery.Begin("west")
	if err != nil {
		t.Fatal(err)
	}
	if zone.Phase != network.PhaseWarming {
		t.Fatalf("recovery started in %s", zone.Phase)
	}
	if _, err := app.ZoneRecovery.OnConnected("west", "nanhu"); err != nil {
		t.Fatal(err)
	}
	zone, err = app.ZoneRecovery.OnConnected("west", "xijiao")
	if err != nil {
		t.Fatal(err)
	}
	if zone.Phase == network.PhaseActive {
		t.Fatal("connectivity alone activated zone before warmup and pressure proofs")
	}
	if zone.Phase != network.PhaseWarming {
		t.Fatalf("zone left warming early: %s", zone.Phase)
	}
}
