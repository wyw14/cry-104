package dispatch

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Buffer struct {
	mu       sync.Mutex
	commands map[string][]BufferedCommand
	accepted map[string]uint64
}

func NewBuffer() *Buffer {
	return &Buffer{commands: make(map[string][]BufferedCommand), accepted: make(map[string]uint64)}
}

func (b *Buffer) Enqueue(stationID string, epoch, sequence uint64, celsius float64) (BufferedCommand, error) {
	if stationID == "" || epoch == 0 || sequence == 0 {
		return BufferedCommand{}, fmt.Errorf("buffered command identity is incomplete")
	}
	command := BufferedCommand{
		StationID: stationID, CommandID: uuid.NewString(), Epoch: epoch,
		Sequence: sequence, Celsius: celsius, QueuedAt: time.Now().UTC(),
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.commands[stationID] = append(b.commands[stationID], command)
	return command, nil
}

func (b *Buffer) AcceptEpoch(stationID string, epoch uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if epoch > b.accepted[stationID] {
		b.accepted[stationID] = epoch
	}
}

// Drain partitions the offline queue for a station coming back at currentEpoch.
//
// A controller failover advances the controller epoch while a station is offline,
// so the queue may hold commands from both the retired epoch (the old controller,
// e.g. an 82°C setpoint) and the live epoch (the new controller, e.g. 68°C). The
// replay must never let a retired-epoch command land on site after the new
// generation has already taken effect: it would briefly honour the new value and
// then be clobbered back by the stale one, driving supply temperature high.
//
// To prevent that, commands are partitioned by epoch rather than only ordered by
// sequence:
//   - Epoch == currentEpoch is still authoritative and is replayed in sequence
//     order so the newest valid setpoint wins.
//   - Epoch < currentEpoch belongs to a controller that has already been retired
//     and is routed to retired, where the reconnector rejects it without applying.
//   - Epoch > currentEpoch belongs to a generation the station has not yet reached;
//     it is kept pending for a later replay instead of being dropped or applied
//     out of order.
func (b *Buffer) Drain(stationID string, currentEpoch uint64) (ready, retired []BufferedCommand) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if currentEpoch > b.accepted[stationID] {
		b.accepted[stationID] = currentEpoch
	}
	var pending []BufferedCommand
	for _, command := range b.commands[stationID] {
		switch {
		case command.Epoch < currentEpoch:
			retired = append(retired, command)
		case command.Epoch == currentEpoch:
			ready = append(ready, command)
		default:
			pending = append(pending, command)
		}
	}
	sort.Slice(ready, func(i, j int) bool {
		return ready[i].Sequence < ready[j].Sequence
	})
	sort.Slice(retired, func(i, j int) bool {
		return retired[i].Sequence < retired[j].Sequence
	})
	if len(pending) == 0 {
		delete(b.commands, stationID)
	} else {
		b.commands[stationID] = pending
	}
	return ready, retired
}

func (b *Buffer) Pending(stationID string) []BufferedCommand {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]BufferedCommand(nil), b.commands[stationID]...)
}
