package api

import (
	"net/http"
	"testing"
)

func TestAPIContract_PlatformDomainRoutes(t *testing.T) {
	srv, _, _ := newControlPlaneTestServer(t)

	targetID := mustCreatePlatform(t, srv, "route-target")

	rec := doJSONRequest(t, srv, http.MethodPost, "/api/v1/platforms", map[string]any{
		"name":          "route-entry",
		"domain_routes": []string{"  .Example.COM   route-target "},
	}, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status: got %d, body=%s", rec.Code, rec.Body.String())
	}
	body := decodeJSONMap(t, rec)
	entryID, _ := body["id"].(string)
	routes, _ := body["domain_routes"].([]any)
	if len(routes) != 1 || routes[0] != ".example.com route-target" {
		t.Fatalf("domain_routes: got %v", body["domain_routes"])
	}

	for name, rules := range map[string][]string{
		"unknown target": {"a.com nope"},
		"self target":    {"a.com route-entry"},
		"bad syntax":     {"a.com"},
	} {
		rec = doJSONRequest(t, srv, http.MethodPatch, "/api/v1/platforms/"+entryID, map[string]any{
			"domain_routes": rules,
		}, true)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: got %d, want 400, body=%s", name, rec.Code, rec.Body.String())
		}
	}

	rec = doJSONRequest(t, srv, http.MethodDelete, "/api/v1/platforms/"+targetID, nil, true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete referenced target: got %d, want 409, body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, srv, http.MethodPatch, "/api/v1/platforms/"+targetID, map[string]any{
		"name": "route-target-renamed",
	}, true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("rename referenced target: got %d, want 409, body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, srv, http.MethodPatch, "/api/v1/platforms/"+entryID, map[string]any{
		"domain_routes": []string{},
	}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear routes: got %d, body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, srv, http.MethodDelete, "/api/v1/platforms/"+targetID, nil, true)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete unreferenced target: got %d, body=%s", rec.Code, rec.Body.String())
	}
}
