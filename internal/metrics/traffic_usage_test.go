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

func TestTrafficUsage_RestartInSameBucketAccumulates(t *testing.T) {
	repo, err := NewMetricsRepo(filepath.Join(t.TempDir(), "metrics.db"))
	if err != nil {
		t.Fatalf("NewMetricsRepo: %v", err)
	}
	defer repo.Close()

	key := TrafficScopeKey{Scope: TrafficScopePlatform, ID: "p1"}
	for _, bytes := range []int64{100, 5} {
		// Each write stands for one process lifetime flushing the same bucket.
		data := &BucketFlushData{BucketStartUnix: 7200, ScopedTraffic: map[TrafficScopeKey]trafficAccum{
			key: {IngressBytes: bytes, EgressBytes: bytes},
		}}
		if err := repo.WriteBucket(data); err != nil {
			t.Fatalf("WriteBucket: %v", err)
		}
	}

	rows, err := repo.QueryTrafficUsage(TrafficScopePlatform, 0, 10000)
	if err != nil {
		t.Fatalf("QueryTrafficUsage: %v", err)
	}
	want := TrafficUsageRow{ID: "p1", IngressBytes: 105, EgressBytes: 105}
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
}

func TestTrafficUsage_IncludesBucketOverlappingRangeStart(t *testing.T) {
	repo, err := NewMetricsRepo(filepath.Join(t.TempDir(), "metrics.db"))
	if err != nil {
		t.Fatalf("NewMetricsRepo: %v", err)
	}
	defer repo.Close()
	mgr := NewManager(ManagerConfig{Repo: repo, BucketSeconds: 3600})

	current := mgr.bucket.CurrentBucketStartUnix()
	data := &BucketFlushData{BucketStartUnix: current - 3600, ScopedTraffic: map[TrafficScopeKey]trafficAccum{
		{Scope: TrafficScopePlatform, ID: "p1"}: {IngressBytes: 40, EgressBytes: 2},
	}}
	if err := repo.WriteBucket(data); err != nil {
		t.Fatalf("WriteBucket: %v", err)
	}

	// The range starts in the middle of the previous bucket.
	rows, err := mgr.QueryTrafficUsage(TrafficScopePlatform, current-1800, current+3600)
	if err != nil {
		t.Fatalf("QueryTrafficUsage: %v", err)
	}
	want := TrafficUsageRow{ID: "p1", IngressBytes: 40, EgressBytes: 2}
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("got %+v, want %+v", rows, want)
	}
}
