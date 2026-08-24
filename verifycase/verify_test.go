package verifycase

import (
	"testing"

	"heatpulse/internal/api"
	"heatpulse/internal/protection"
)

func TestMaintenanceExitPreservesNewerProtectionLatch(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Maintenance.Enter("nanhu"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Latches.Apply(protection.Latches{StationID: "nanhu", Revision: 2, HighReturn: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Maintenance.Exit("nanhu"); err != nil {
		t.Fatal(err)
	}
	latch := app.Latches.Get("nanhu")
	if !latch.HighReturn || latch.Revision != 2 {
		t.Fatalf("maintenance exit lost newer protection latch: %+v", latch)
	}
}
