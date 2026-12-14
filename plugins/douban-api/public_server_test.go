package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicHandlerExposesAPIAndHidesAdminRoutes(t *testing.T) {
	dir := t.TempDir()
	state, err := openState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	cache, err := openCache(filepath.Join(dir, "cache.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := &application{
		settings: settings{apiPort: defaultAPIPort},
		state:    state,
		cache:    cache,
	}
	handler := app.publicHandler()

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/douban-api/health", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d, body = %s", health.Code, health.Body.String())
	}
	if !strings.Contains(health.Body.String(), `"ok":true`) {
		t.Fatalf("unexpected health body: %s", health.Body.String())
	}

	for _, target := range []string{"/api/douban-api/status", "/api/douban-api/proxy/test", "/api/douban-api/page", "/api/douban-api/logs"} {
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, target, nil))
		if resp.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", target, resp.Code)
		}
	}
}

func TestRouteParamNames(t *testing.T) {
	names := routeParamNames("GET /rexxar/api/v2/subject_collection/{name}/items")
	if len(names) != 1 || names[0] != "name" {
		t.Fatalf("routeParamNames = %#v", names)
	}
	if got := routePath("GET /api/douban-api/health"); got != "/api/douban-api/health" {
		t.Fatalf("routePath = %q", got)
	}
}
