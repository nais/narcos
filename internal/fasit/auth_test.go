package fasit

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func testJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256"}`))
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	return hdr + "." + base64.RawURLEncoding.EncodeToString(body) + ".sig"
}

func TestAuthenticatorStoreRefreshAndNonInteractive(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	freshJWT := testJWT(t, map[string]any{
		"sub":   "user-123",
		"email": "alice@nais.io",
		"exp":   now.Add(time.Hour).Unix(),
	})

	refreshCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/v2/token" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		if got := r.Form.Get("grant_type"); got != "refresh_token" {
			t.Errorf("grant_type = %q, want refresh_token", got)
		}
		if got := r.Form.Get("refresh_token"); got != "rt-old" {
			t.Errorf("refresh_token = %q, want rt-old", got)
		}
		refreshCalls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  freshJWT,
			"refresh_token": "rt-new",
			"expires_in":    3600,
		})
	}))
	defer srv.Close()

	auth := &Authenticator{
		issuer:     srv.URL,
		clientID:   "client-1",
		tokenPath:  filepath.Join(t.TempDir(), "fasit-token.json"),
		httpClient: srv.Client(),
		now:        func() time.Time { return now },
	}

	// Unauthenticated + non-interactive fails cleanly.
	if _, err := auth.AccessToken(context.Background(), false, false, nil); err == nil {
		t.Fatal("expected error when unauthenticated in non-interactive mode")
	}

	// Expired token with refresh token refreshes silently.
	if err := auth.SaveToken(&StoredToken{
		AccessToken:  "expired-tok",
		RefreshToken: "rt-old",
		ExpiresAt:    now.Add(-time.Minute),
		Issuer:       srv.URL,
	}); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}

	tok, err := auth.AccessToken(context.Background(), false, false, nil)
	if err != nil {
		t.Fatalf("AccessToken: %v", err)
	}
	if tok != freshJWT {
		t.Errorf("token = %q, want %q", tok, freshJWT)
	}
	if refreshCalls != 1 {
		t.Errorf("refreshCalls = %d, want 1", refreshCalls)
	}

	// Second call uses cached fresh token without refreshing again.
	tok, err = auth.AccessToken(context.Background(), false, false, nil)
	if err != nil {
		t.Fatalf("AccessToken cached: %v", err)
	}
	if tok != freshJWT || refreshCalls != 1 {
		t.Errorf("expected cached token without extra refresh (calls=%d)", refreshCalls)
	}

	st, err := auth.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Authenticated || st.Actor != "alice@nais.io" || !st.HasRefreshToken || st.Expired {
		t.Errorf("unexpected status: %+v", st)
	}

	if err := auth.Logout(); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	st, err = auth.Status()
	if err != nil {
		t.Fatalf("Status after logout: %v", err)
	}
	if st.Authenticated {
		t.Errorf("expected unauthenticated after logout, got %+v", st)
	}
}
