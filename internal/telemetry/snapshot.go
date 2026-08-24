package telemetry

import (
	"fmt"
	"time"
)

type HydraulicSnapshot struct {
	StationID     string    `json:"station_id"`
	Watermark     uint64    `json:"watermark"`
	Supply        float64   `json:"supply_pressure"`
	Return        float64   `json:"return_pressure"`
	Flow          float64   `json:"flow"`
	ValvePosition float64   `json:"valve_position"`
	CapturedAt    time.Time `json:"captured_at"`
}

func (s HydraulicSnapshot) DifferentialPressure() float64 {
	return s.Supply - s.Return
}

type SnapshotBuilder struct {
	series *Series
}

func NewSnapshotBuilder(series *Series) *SnapshotBuilder {
	return &SnapshotBuilder{series: series}
}

func (b *SnapshotBuilder) Build(stationID string) (HydraulicSnapshot, error) {
	supply, ok := b.series.Latest(stationID, KindSupplyPressure)
	if !ok {
		return HydraulicSnapshot{}, fmt.Errorf("supply pressure missing")
	}
	ret, ok := b.series.Latest(stationID, KindReturnPressure)
	if !ok {
		return HydraulicSnapshot{}, fmt.Errorf("return pressure missing")
	}
	flow, ok := b.series.Latest(stationID, KindFlow)
	if !ok {
		return HydraulicSnapshot{}, fmt.Errorf("flow missing")
	}
	position, ok := b.series.Latest(stationID, KindValvePosition)
	if !ok {
		return HydraulicSnapshot{}, fmt.Errorf("valve position missing")
	}
	return HydraulicSnapshot{
		StationID: stationID, Watermark: supply.Watermark, Supply: supply.Value, Return: ret.Value,
		Flow: flow.Value, ValvePosition: position.Value, CapturedAt: time.Now().UTC(),
	}, nil
}

func (b *SnapshotBuilder) Ready(stationID string) bool {
	_, err := b.Build(stationID)
	return err == nil
}
