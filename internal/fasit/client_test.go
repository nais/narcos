package fasit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientEndpointsAnd401Retry(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/api/v1/tenants":
			_ = json.NewEncoder(w).Encode([]Tenant{{
				ID:   "tenant-1",
				Name: "acme",
				Environments: []Environment{
					{ID: "env-1", Tenant: "acme", Name: "dev", Kind: "tenant", Reconcile: true},
				},
			}})
		case "/api/v1/environments":
			if r.Header.Get("Authorization") == "Bearer stale" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid token"}`))
				return
			}
			if r.Header.Get("Authorization") != "Bearer fresh" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode([]Environment{{ID: "env-1", Tenant: "acme", Name: "dev", Kind: "tenant", Reconcile: true}})
		case "/api/v1/assignments":
			if r.URL.Query().Get("feature") != "app-gateway" {
				t.Errorf("feature query = %q, want app-gateway", r.URL.Query().Get("feature"))
			}
			_ = json.NewEncoder(w).Encode([]Assignment{{ID: "a-1", Feature: "app-gateway", Version: "1.0.0"}})
		case "/api/v1/features/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"feature not found"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, func(_ context.Context, forceRefresh bool) (string, error) {
		if forceRefresh {
			return "fresh", nil
		}
		return "stale", nil
	})

	envs, err := client.ListEnvironments(context.Background(), []string{"tenant=acme"})
	if err != nil {
		t.Fatalf("ListEnvironments: %v", err)
	}
	if len(envs) != 1 || envs[0].Tenant != "acme" || calls != 2 {
		t.Errorf("envs=%+v calls=%d, want 1 env after 2 calls", envs, calls)
	}

	client.getToken = func(context.Context, bool) (string, error) { return "fresh", nil }

	tenants, err := client.ListTenants(context.Background())
	if err != nil {
		t.Fatalf("ListTenants: %v", err)
	}
	if len(tenants) != 1 || tenants[0].Name != "acme" || len(tenants[0].Environments) != 1 || tenants[0].Environments[0].Name != "dev" {
		t.Errorf("tenants = %+v", tenants)
	}

	assignments, err := client.ListAssignments(context.Background(), "app-gateway")
	if err != nil {
		t.Fatalf("ListAssignments: %v", err)
	}
	if len(assignments) != 1 || assignments[0].ID != "a-1" {
		t.Errorf("assignments = %+v", assignments)
	}

	_, err = client.GetFeature(context.Background(), "missing")
	if err == nil || !strings.Contains(err.Error(), "feature not found") {
		t.Errorf("err = %v, want feature not found error", err)
	}
}
