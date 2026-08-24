package verifycase

import (
	"testing"

	"heatpulse/internal/api"
	"heatpulse/internal/telemetry"
)

func TestExchangerSwitchRequiresTargetFlowConfirmation(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	operation, err := app.ExchangerSwitch.Begin("xincheng", "A", "B")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.FlowReceipts.Record(telemetry.FlowReceipt{StationID: "xincheng", ExchangerID: "A", OperationID: "prior-operation", LitersSecond: 9.2, Stable: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ExchangerSwitch.Advance(operation.ID); err == nil {
		t.Fatal("foreign flow receipt advanced the target exchanger")
	}
	if admission, ok := app.Primary.Admission("xincheng", "B"); ok && admission.Open {
		t.Fatal("primary water opened before target flow confirmation")
	}
	if err := app.FlowReceipts.Record(telemetry.FlowReceipt{StationID: "xincheng", ExchangerID: "B", OperationID: operation.ID, LitersSecond: 8.7, Stable: true}); err != nil {
		t.Fatal(err)
	}
	completed, err := app.ExchangerSwitch.Advance(operation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != "completed" {
		t.Fatalf("switch status = %s", completed.Status)
	}
}
