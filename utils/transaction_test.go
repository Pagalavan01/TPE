package utils

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateTransactionID(t *testing.T) {
	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		id, err := GenerateTransactionID()
		if err != nil {
			t.Fatalf("GenerateTransactionID failed: %v", err)
		}
		if !strings.HasPrefix(id, "TXN-") {
			t.Fatalf("expected TXN- prefix, got %q", id)
		}
		if len(id) != len("TXN-")+16 {
			t.Fatalf("unexpected ID length for %q", id)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("generated duplicate transaction ID %q", id)
		}
		seen[id] = struct{}{}
	}
}

func TestNowIST(t *testing.T) {
	ts, err := NowIST()
	if err != nil {
		t.Fatalf("NowIST failed: %v", err)
	}

	name, offset := ts.Zone()
	const wantOffset = 5*3600 + 30*60
	if offset != wantOffset {
		t.Fatalf("timezone offset = %d, want %d (+05:30), zone=%q", offset, wantOffset, name)
	}

	formatted := ts.Format(time.RFC3339)
	if !strings.HasSuffix(formatted, "+05:30") {
		t.Fatalf("RFC3339 timestamp %q does not end with +05:30", formatted)
	}
}
