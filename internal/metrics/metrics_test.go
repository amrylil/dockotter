package metrics

import (
	"context"
	"testing"
	"time"
)

func TestCollectorCollectAndCache(t *testing.T) {
	collector := NewCollector(t.TempDir(), 2*time.Second)
	ctx := context.Background()

	first, err := collector.Collect(ctx)
	if err != nil {
		t.Fatalf("first Collect failed: %v", err)
	}

	if first.CPUCores <= 0 {
		t.Fatalf("expected positive CPUCores, got %d", first.CPUCores)
	}
	if first.Memory.TotalBytes == 0 {
		t.Fatal("expected non-zero Memory.TotalBytes")
	}
	if first.DiskRoot.TotalBytes == 0 {
		t.Fatal("expected non-zero DiskRoot.TotalBytes")
	}
	if first.DiskData.TotalBytes == 0 {
		t.Fatal("expected non-zero DiskData.TotalBytes")
	}
	if first.Hostname == "" {
		t.Fatal("expected non-empty Hostname")
	}

	second, err := collector.Collect(ctx)
	if err != nil {
		t.Fatalf("second Collect failed: %v", err)
	}
	if !first.CollectedAt.Equal(second.CollectedAt) {
		t.Fatalf("expected cached snapshot with identical CollectedAt (%v vs %v)", first.CollectedAt, second.CollectedAt)
	}
}
