package valve

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestBoundaryCloseRequiresCurrentReliefProof locks in the interlock that a
// boundary valve cannot close without a current, open relief proof tied to
// the same session. This is the gate that prevents forming a sealed
// pressurized segment before the relief channel is established.
func TestBoundaryCloseRequiresCurrentReliefProof(t *testing.T) {
	service := NewBoundaryService()

	// No relief proof at all: closure must be refused.
	if _, err := service.Close(context.Background(), "east-bv-a", "session-1", ReliefProof{}); err == nil {
		t.Fatal("boundary closure without relief proof should fail")
	}
	if service.IsClosed("east-bv-a") {
		t.Fatal("boundary valve should not close without relief proof")
	}

	// Relief proof for a different session: closure must be refused.
	foreign := ReliefProof{ValveID: "east-rv", SessionID: "other-session", Open: true, At: time.Now().UTC()}
	if _, err := service.Close(context.Background(), "east-bv-a", "session-1", foreign); err == nil {
		t.Fatal("boundary closure with foreign session relief proof should fail")
	}
	if service.IsClosed("east-bv-a") {
		t.Fatal("boundary valve should not close on foreign session proof")
	}

	// Closed relief proof: closure must be refused.
	closedProof := ReliefProof{ValveID: "east-rv", SessionID: "session-1", Open: false, At: time.Now().UTC()}
	if _, err := service.Close(context.Background(), "east-bv-a", "session-1", closedProof); err == nil {
		t.Fatal("boundary closure with closed relief proof should fail")
	}
	if service.IsClosed("east-bv-a") {
		t.Fatal("boundary valve should not close when relief is closed")
	}

	// Valid current relief proof: closure succeeds.
	valid := ReliefProof{ValveID: "east-rv", SessionID: "session-1", Open: true, At: time.Now().UTC()}
	proof, err := service.Close(context.Background(), "east-bv-a", "session-1", valid)
	if err != nil {
		t.Fatalf("boundary close with valid relief proof should succeed: %v", err)
	}
	if !proof.Closed || proof.SessionID != "session-1" {
		t.Fatalf("proof = %+v, want closed for session-1", proof)
	}
	if !service.IsClosed("east-bv-a") {
		t.Fatal("boundary valve should be closed after valid closure")
	}
}

// TestBoundaryCloseContextCancel verifies a boundary closure honors context
// cancellation so a boundary cannot complete after isolation is aborted.
func TestBoundaryCloseContextCancel(t *testing.T) {
	service := NewBoundaryService()
	valid := ReliefProof{ValveID: "east-rv", SessionID: "session-1", Open: true, At: time.Now().UTC()}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Close(ctx, "east-bv-a", "session-1", valid); err == nil {
		t.Fatal("boundary closure should fail on canceled context")
	} else if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if service.IsClosed("east-bv-a") {
		t.Fatal("boundary valve should not close on canceled context")
	}
}
