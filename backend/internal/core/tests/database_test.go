package tests

import (
	"context"
	"testing"

	"github.com/Marhab404/MiniCRM/backend/internal/core"
)

func TestPingNilPool(t *testing.T) {
	if err := core.Ping(context.Background(), nil); err == nil {
		t.Fatal("expected error when pinging nil pool")
	}
}

func TestWithTxNilPool(t *testing.T) {
	if err := core.WithTx(context.Background(), nil, nil); err == nil {
		t.Fatal("expected error when starting tx with nil pool")
	}
}
