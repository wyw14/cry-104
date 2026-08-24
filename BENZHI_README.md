# HeatPulse

HeatPulse coordinates pumps, valves, heat exchangers, dispatch targets, incident isolation, and recovery for a district-heating network.

Run the service with `go run ./cmd/heatpulse`. The listen address defaults to `127.0.0.1:8080` and can be changed with `HEATPULSE_ADDR`. Runtime state is stored under `HEATPULSE_DATA` or `./data`.

The operator pages are `/network`, `/stations`, `/incidents`, and `/dispatch`. Health is exposed at `/healthz` and JSON APIs use the `/api/v1` prefix.
