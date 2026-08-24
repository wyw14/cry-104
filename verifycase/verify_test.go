package verifycase

import (
	"context"
	"testing"
	"time"

	"heatpulse/internal/api"
)

func TestAntifreezeContinuesAfterClientDisconnect(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	requestContext, cancel := context.WithCancel(context.Background())
	if _, err := app.Antifreeze.Start(requestContext, "xincheng"); err != nil {
		t.Fatal(err)
	}
	cancel()
	time.Sleep(35 * time.Millisecond)
	if _, active := app.Antifreeze.Session("xincheng"); !active {
		t.Fatal("domain session stopped after request cancellation")
	}
	if !app.Antifreeze.Running("xincheng") || app.Circulation.Cycles("xincheng") == 0 {
		t.Fatal("circulation stopped while antifreeze session remained active")
	}
	if _, err := app.Antifreeze.Stop("xincheng"); err != nil {
		t.Fatal(err)
	}
	if app.Antifreeze.Running("xincheng") {
		t.Fatal("explicit stop did not join circulation worker")
	}
}
