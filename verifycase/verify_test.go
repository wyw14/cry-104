package verifycase

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"heatpulse/internal/api"
)

func TestConcurrentPumpAndBypassCommandsStayHydraulicallySafe(t *testing.T) {
	app, err := api.NewApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(app.Handler())
	defer server.Close()
	client := server.Client()
	requests := []struct {
		path string
		body map[string]any
	}{
		{"/api/v1/zones/north/pump-stage", map[string]any{"stage": 3, "actor": "operator"}},
		{"/api/v1/zones/north/bypass", map[string]any{"valve_id": "north-bypass", "open": false, "actor": "operator"}},
	}
	start := make(chan struct{})
	statuses := make(chan int, len(requests))
	var wait sync.WaitGroup
	for _, item := range requests {
		item := item
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			body, _ := json.Marshal(item.body)
			response, requestErr := client.Post(server.URL+item.path, "application/json", bytes.NewReader(body))
			if requestErr != nil {
				t.Errorf("request %s: %v", item.path, requestErr)
				return
			}
			defer response.Body.Close()
			statuses <- response.StatusCode
		}()
	}
	close(start)
	wait.Wait()
	close(statuses)
	success := 0
	for status := range statuses {
		if status == http.StatusOK {
			success++
		}
	}
	zone, ok := app.Network.Get("north")
	if !ok {
		t.Fatal("north zone missing")
	}
	if success != 1 {
		t.Fatalf("expected one safe transition, got %d successful responses", success)
	}
	if zone.PumpStage >= 3 && !zone.BypassOpen {
		t.Fatalf("unsafe committed state: stage=%d bypass_open=%v", zone.PumpStage, zone.BypassOpen)
	}
}
