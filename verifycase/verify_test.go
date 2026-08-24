package verifycase

import (
	"context"
	"testing"

	"heatpulse/internal/api"
)

func TestOlderDispatchCannotOverrideManualHold(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := app.Planner.Begin(context.Background(), map[string]float64{"xincheng": 77}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Targets.ManualHold([]string{"xincheng"}, "dispatcher"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Publisher.Publish(plan.ID, "optimizer"); err == nil {
		t.Fatal("stale dispatch result published across manual hold revision")
	}
	item, ok := app.Stations.Get("xincheng")
	if !ok {
		t.Fatal("station missing")
	}
	if !item.Hold || item.TargetCelsius == 77 {
		t.Fatalf("manual hold lost: hold=%v target=%.1f", item.Hold, item.TargetCelsius)
	}
}
