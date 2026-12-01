package routing

import (
	"errors"
	"testing"
	"time"

	"github.com/Resinat/Resin/internal/model"
	"github.com/Resinat/Resin/internal/platform"
)

func TestRouteRequest_DomainRoutesRedirectToTargetPlatform(t *testing.T) {
	pool := newRouterTestPool()
	entry := platform.NewPlatform("plat-entry", "Entry", nil, nil)
	entry.StickyTTLNs = int64(time.Hour)
	target := platform.NewPlatform("plat-target", "Target", nil, nil)
	target.StickyTTLNs = int64(time.Hour)
	routes, err := platform.CompileDomainRoutes([]string{".routed.example Target", "gone.example Missing"})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	entry.DomainRoutes = routes
	// The target's own rules must not be applied to redirected requests.
	back, _ := platform.CompileDomainRoutes([]string{".routed.example Entry"})
	target.DomainRoutes = back
	pool.addPlatform(entry)
	pool.addPlatform(target)

	h, e := newRoutableEntry(t, `{"id":"n1"}`, "198.51.100.10")
	pool.addEntry(h, e)
	pool.rebuildPlatformView(entry)
	pool.rebuildPlatformView(target)

	router := newTestRouter(pool, nil)

	res, err := router.RouteRequest("Entry", "acct", "api.routed.example:443")
	if err != nil {
		t.Fatalf("routed request: %v", err)
	}
	if res.PlatformID != target.ID || res.PlatformName != target.Name {
		t.Fatalf("routed platform: got %s/%s, want %s", res.PlatformID, res.PlatformName, target.ID)
	}
	if router.ReadLease(model.LeaseKey{PlatformID: target.ID, Account: "acct"}) == nil {
		t.Fatal("lease should be created under target platform")
	}
	if router.ReadLease(model.LeaseKey{PlatformID: entry.ID, Account: "acct"}) != nil {
		t.Fatal("lease must not be created under entry platform")
	}

	res, err = router.RouteRequest("Entry", "", "other.example:443")
	if err != nil {
		t.Fatalf("unmatched request: %v", err)
	}
	if res.PlatformID != entry.ID {
		t.Fatalf("unmatched platform: got %s, want %s", res.PlatformID, entry.ID)
	}

	if _, err := router.RouteRequest("Entry", "", "gone.example:443"); !errors.Is(err, ErrPlatformNotFound) {
		t.Fatalf("missing target: got %v, want ErrPlatformNotFound", err)
	}
}
