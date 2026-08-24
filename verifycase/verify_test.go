package verifycase

import (
	"testing"

	"heatpulse/internal/api"
)

func TestAbortedStrokeReleasesValveForProtection(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	operation, err := app.Manual.MoveValve("nanhu", "nanhu-return", 40)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Manual.Cancel(operation.ID); err != nil {
		t.Fatal(err)
	}
	if owner := app.ValveOperations.Owner("nanhu-return"); owner != "" {
		t.Fatalf("canceled operation retained ownership %s", owner)
	}
	if _, err := app.Frost.OpenValve("nanhu", "nanhu-return"); err != nil {
		t.Fatalf("frost protection remained blocked: %v", err)
	}
}
