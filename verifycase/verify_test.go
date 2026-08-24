package verifycase

import (
	"testing"

	"heatpulse/internal/api"
	"heatpulse/internal/telemetry"
)

func TestHydraulicDecisionUsesCommonTelemetryWatermark(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stationID := "probe-station"
	for _, sample := range []telemetry.Sample{
		{StationID: stationID, Kind: telemetry.KindSupplyPressure, Watermark: 897, Value: 0.78},
		{StationID: stationID, Kind: telemetry.KindReturnPressure, Watermark: 897, Value: 0.46},
		{StationID: stationID, Kind: telemetry.KindFlow, Watermark: 897, Value: 7.4},
		{StationID: stationID, Kind: telemetry.KindValvePosition, Watermark: 897, Value: 72},
		{StationID: stationID, Kind: telemetry.KindSupplyPressure, Watermark: 901, Value: 1.10},
		{StationID: stationID, Kind: telemetry.KindValvePosition, Watermark: 903, Value: 100},
	} {
		if err := app.Telemetry.Add(sample); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := app.SnapshotsBuilder.Build(stationID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Watermark != 897 {
		t.Fatalf("snapshot used mixed progress and reported watermark %d", snapshot.Watermark)
	}
	balance, err := app.Balancer.Evaluate(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if balance.LeakLikely {
		t.Fatalf("aligned normal samples produced leak ratio %.3f", balance.ImbalanceRatio)
	}
}
