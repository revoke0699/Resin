package metrics

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Resinat/Resin/internal/node"
	"github.com/Resinat/Resin/internal/proxy"
)

func TestTrafficUsage_AttributesRequestBytesToPlatformAndSubscriptions(t *testing.T) {
	repo, err := NewMetricsRepo(filepath.Join(t.TempDir(), "metrics.db"))
	if err != nil {
		t.Fatalf("NewMetricsRepo: %v", err)
	}
	defer repo.Close()

	shared := node.Hash{1}
	single := node.Hash{2}
	mgr := NewManager(ManagerConfig{
		Repo:          repo,
		BucketSeconds: 3600,
		NodeSubscriptions: func(h node.Hash) []string {
			switch h {
			case shared:
				return []string{"sub-a", "sub-b"}
			case single:
				return []string{"sub-a"}
			}
			return nil
		},
	})

	mgr.OnRequestFinished(proxy.RequestFinishedEvent{PlatformID: "p1", NodeHash: shared, IngressBytes: 100, EgressBytes: 10})
	mgr.OnRequestFinished(proxy.RequestFinishedEvent{PlatformID: "p2", NodeHash: single, IngressBytes: 7, EgressBytes: 3})
	// Direct request: no platform, no node.
	mgr.OnRequestFinished(proxy.RequestFinishedEvent{IngressBytes: 999, EgressBytes: 999})

	// Persist one bucket, then add more to the in-progress bucket.
	flushed := mgr.bucket.ForceFlush()
	flushed.BucketStartUnix -= 3600
	if err := repo.WriteBucket(flushed); err != nil {
		t.Fatalf("WriteBucket: %v", err)
	}
	mgr.OnRequestFinished(proxy.RequestFinishedEvent{PlatformID: "p1", NodeHash: single, IngressBytes: 1, EgressBytes: 1})

	from, to := time.Now().Add(-3*time.Hour).Unix(), time.Now().Add(time.Hour).Unix()
	assertUsage := func(scope TrafficScope, want []TrafficUsageRow) {
		t.Helper()
		got, err := mgr.QueryTrafficUsage(scope, from, to)
		if err != nil {
			t.Fatalf("QueryTrafficUsage(%s): %v", scope, err)
		}
		if len(got) != len(want) {
			t.Fatalf("%s usage: got %+v, want %+v", scope, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s usage[%d]: got %+v, want %+v", scope, i, got[i], want[i])
			}
		}
	}
	assertUsage(TrafficScopePlatform, []TrafficUsageRow{
		{ID: "p1", IngressBytes: 101, EgressBytes: 11},
		{ID: "p2", IngressBytes: 7, EgressBytes: 3},
	})
	assertUsage(TrafficScopeSubscription, []TrafficUsageRow{
		{ID: "sub-a", IngressBytes: 108, EgressBytes: 14},
		{ID: "sub-b", IngressBytes: 100, EgressBytes: 10},
	})

	// Outside the range nothing is reported.
	got, err := mgr.QueryTrafficUsage(TrafficScopePlatform, 0, 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("out-of-range usage: %+v, %v", got, err)
	}
}
