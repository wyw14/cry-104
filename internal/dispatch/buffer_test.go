package dispatch

import (
	"testing"
)

// enqueue helpers keep the buffered-command construction in one place so the
// assertions below stay readable.
func enqueueBatch(t *testing.T, b *Buffer, stationID string, commands []BufferedCommand) {
	t.Helper()
	for _, c := range commands {
		if _, err := b.Enqueue(stationID, c.Epoch, c.Sequence, c.Celsius); err != nil {
			t.Fatalf("Enqueue(%s, epoch=%d, seq=%d): %v", stationID, c.Epoch, c.Sequence, err)
		}
	}
}

func celsiusOf(commands []BufferedCommand) []float64 {
	values := make([]float64, 0, len(commands))
	for _, c := range commands {
		values = append(values, c.Celsius)
	}
	return values
}

func sequenceOf(commands []BufferedCommand) []uint64 {
	values := make([]uint64, 0, len(commands))
	for _, c := range commands {
		values = append(values, c.Sequence)
	}
	return values
}

// TestBufferDrainRetiresStaleEpoch simulates the滨河站 (binhe) failover replay:
// the old controller queued an 82°C setpoint, the controller failed over to a
// new epoch that queued 68°C, and on reconnect the retired-epoch command must
// not land after the new generation has already taken effect.
func TestBufferDrainRetiresStaleEpoch(t *testing.T) {
	buffer := NewBuffer()
	enqueueBatch(t, buffer, "binhe", []BufferedCommand{
		{Epoch: 1, Sequence: 7, Celsius: 82}, // retired controller, stale setpoint
		{Epoch: 2, Sequence: 3, Celsius: 68}, // new controller, authoritative setpoint
	})

	ready, retired := buffer.Drain("binhe", 2)

	if len(ready) != 1 || ready[0].Celsius != 68 {
		t.Fatalf("ready must contain only the live 68°C command, got ready=%v", celsiusOf(ready))
	}
	if len(retired) != 1 || retired[0].Celsius != 82 {
		t.Fatalf("retired must contain only the stale 82°C command, got retired=%v", celsiusOf(retired))
	}
	if retired[0].Epoch != 1 {
		t.Fatalf("retired command epoch must be the retired generation, got %d", retired[0].Epoch)
	}
	if pending := buffer.Pending("binhe"); len(pending) != 0 {
		t.Fatalf("queue must be drained after reconnect, still pending %d", len(pending))
	}
}

// TestBufferDrainReplaysLiveEpochInSequence verifies that commands still valid
// under the current generation are补发 (replayed) in sequence order so the
// newest valid setpoint wins, matching "仍有效的新代际命令则要按顺序补发".
func TestBufferDrainReplaysLiveEpochInSequence(t *testing.T) {
	buffer := NewBuffer()
	enqueueBatch(t, buffer, "binhe", []BufferedCommand{
		{Epoch: 2, Sequence: 9, Celsius: 70}, // newest, must win
		{Epoch: 2, Sequence: 4, Celsius: 68}, // earlier
		{Epoch: 2, Sequence: 6, Celsius: 69}, // middle
	})

	ready, retired := buffer.Drain("binhe", 2)

	if len(retired) != 0 {
		t.Fatalf("no commands should be retired for the live epoch, got retired=%v", celsiusOf(retired))
	}
	if got := sequenceOf(ready); len(got) != 3 || got[0] != 4 || got[1] != 6 || got[2] != 9 {
		t.Fatalf("ready must be replayed in sequence order 4,6,9, got %v", got)
	}
}

// TestBufferDrainKeepsFutureEpochPending ensures a command from a generation the
// station has not yet reached is neither applied nor dropped: it stays queued so
// a later replay at that epoch can补发 it.
func TestBufferDrainKeepsFutureEpochPending(t *testing.T) {
	buffer := NewBuffer()
	enqueueBatch(t, buffer, "binhe", []BufferedCommand{
		{Epoch: 1, Sequence: 1, Celsius: 82}, // retired
		{Epoch: 2, Sequence: 2, Celsius: 68}, // live
		{Epoch: 3, Sequence: 5, Celsius: 65}, // future generation, not yet reached
	})

	ready, retired := buffer.Drain("binhe", 2)

	if len(ready) != 1 || ready[0].Celsius != 68 {
		t.Fatalf("ready must contain only the live 68°C command, got ready=%v", celsiusOf(ready))
	}
	if len(retired) != 1 || retired[0].Celsius != 82 {
		t.Fatalf("retired must contain only the stale 82°C command, got retired=%v", celsiusOf(retired))
	}
	pending := buffer.Pending("binhe")
	if len(pending) != 1 || pending[0].Epoch != 3 || pending[0].Celsius != 65 {
		t.Fatalf("future-epoch command must remain pending, got pending=%v", pending)
	}
}
