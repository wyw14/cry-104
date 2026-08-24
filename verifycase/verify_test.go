package verifycase

import (
	"testing"

	"heatpulse/internal/api"
)

func TestReconnectRejectsRetiredControllerCommands(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.DispatchBuffer.Enqueue("binhe", 1, 2, 82); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DispatchBuffer.Enqueue("binhe", 2, 1, 68); err != nil {
		t.Fatal(err)
	}
	result, err := app.Reconnector.Reconnect("binhe", 2)
	if err != nil {
		t.Fatal(err)
	}
	item, _ := app.Stations.Get("binhe")
	if item.ControllerEpoch != 2 || item.TargetCelsius != 68 {
		t.Fatalf("reconnect regressed target: epoch=%d target=%.1f", item.ControllerEpoch, item.TargetCelsius)
	}
	if len(result.Applied) != 1 || len(result.Rejected) != 1 {
		t.Fatalf("unexpected replay result: applied=%d rejected=%d", len(result.Applied), len(result.Rejected))
	}
}
