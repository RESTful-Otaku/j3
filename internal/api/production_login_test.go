package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// In production (J3_DEMO unset) there is no second-factor delivery channel,
// so a correct password must yield a session directly instead of an
// undeliverable MFA challenge.
func TestPasswordLoginWithoutMFAInProduction(t *testing.T) {
	srv := seededAuthServer(t)

	bad := postJSON(t, srv, "/api/v1/auth/login", map[string]any{
		"email": "runner@demo.j3", "password": "wrong",
	})
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d, want 401", bad.Code)
	}

	login := postJSON(t, srv, "/api/v1/auth/login", map[string]any{
		"email": "runner@demo.j3", "password": "demo",
	})
	if login.Code != http.StatusOK {
		t.Fatalf("login = %d: %s", login.Code, login.Body.String())
	}
	var session struct {
		Token       string `json:"token"`
		MFARequired bool   `json:"mfaRequired"`
		Role        string `json:"role"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.MFARequired || session.Token == "" || session.Role != "tournament_runner" {
		t.Fatalf("unexpected login response: %+v", session)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/demo/view", nil)
	req.Header.Set("Authorization", "Bearer "+session.Token)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session token rejected: %d %s", rec.Code, rec.Body.String())
	}
}

// When an operator explicitly requires MFA and no channel exists, fail closed
// with an actionable error instead of a silently unusable challenge.
func TestPasswordLoginRequiredMFABlocksWithoutChannel(t *testing.T) {
	t.Setenv("J3_MFA", "required")
	srv := seededAuthServer(t)
	rec := postJSON(t, srv, "/api/v1/auth/login", map[string]any{
		"email": "runner@demo.j3", "password": "demo",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("required MFA without channel = %d, want 503", rec.Code)
	}
}
