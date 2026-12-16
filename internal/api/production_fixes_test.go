package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The standings query used to join raw fights to entrants, multiplying a
// fighter's wins by the number of categories they entered.
func TestStandingsDoNotMultiplyWinsByEntrants(t *testing.T) {
	srv := seededServer(t)
	var expected int
	if err := srv.Store.QueryRow(`
		SELECT COUNT(*) FROM fights
		WHERE event_id = 'ev-demo'
		  AND ((red_fighter_id = 'f01' AND outcome = 'win_red')
		    OR (blue_fighter_id = 'f01' AND outcome = 'win_blue'))`).Scan(&expected); err != nil {
		t.Fatal(err)
	}
	if expected == 0 {
		t.Fatal("seed should give f01 at least one win for this test to mean anything")
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/demo/standings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("standings = %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Standings []struct {
			FighterID string `json:"fighterId"`
			Wins      int    `json:"wins"`
		} `json:"standings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, row := range body.Standings {
		if row.FighterID != "f01" {
			continue
		}
		rows++
		if row.Wins != expected {
			t.Fatalf("f01 wins = %d, want %d (unique fight wins)", row.Wins, expected)
		}
	}
	if rows == 0 {
		t.Fatal("f01 missing from standings")
	}
}

func TestGeneratePoolsKeepsOtherCategories(t *testing.T) {
	srv := seededServer(t)
	for _, category := range []string{"cat-adult-76", "cat-adult-82"} {
		rec := postJSON(t, srv, "/api/v1/demo/pools/generate", map[string]any{
			"eventId": "ev-demo", "categoryId": category, "targetPoolSize": 4, "maxPools": 2,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("generate %s = %d: %s", category, rec.Code, rec.Body.String())
		}
	}
	var count int
	if err := srv.Store.QueryRow(
		`SELECT COUNT(*) FROM pools WHERE event_id = 'ev-demo' AND category_id = 'cat-adult-76'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Fatal("regenerating cat-adult-82 deleted cat-adult-76 pools")
	}
}

func TestOfficialCannotSelfAssign(t *testing.T) {
	srv := seededAuthServer(t)
	official := sessionToken(t, srv, "u-official-8", "official")
	rec := postAuthenticatedJSON(t, srv, official, "/api/v1/demo/fights/fight-06/officials",
		map[string]any{"userId": "u-official-8", "role": "referee"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("official self-assign = %d, want 403", rec.Code)
	}
	runner := sessionToken(t, srv, "u-runner", "tournament_runner")
	rec = postAuthenticatedJSON(t, srv, runner, "/api/v1/demo/fights/fight-06/officials",
		map[string]any{"userId": "u-official-8", "role": "referee"})
	if rec.Code != http.StatusOK {
		t.Fatalf("runner assign = %d: %s", rec.Code, rec.Body.String())
	}
}

// The setup wizard's venue and per-discipline equipment used to live only in
// the event details JSON, so the event-details page was empty for every newly
// created tournament. They must reach event_info/kit_requirements/rules.
func TestCreatedTournamentPopulatesEventDetails(t *testing.T) {
	srv := seededAuthServer(t)
	runner := sessionToken(t, srv, "u-runner", "tournament_runner")
	created := postAuthenticatedJSON(t, srv, runner, "/api/v1/tournaments", map[string]any{
		"name": "Town Cup", "venue": "Town Hall", "startDate": "2026-12-20", "endDate": "2026-12-20",
		"disciplines": []map[string]any{
			{"name": "Fighting", "requirements": []string{"Mouth guard", "Gi"}},
			{"name": "Kata"},
		},
		"categories":  []map[string]any{{"name": "Adult", "kind": "combined"}},
		"constraints": map[string]any{"cap": 16, "maxPools": 2},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", created.Code, created.Body.String())
	}
	var response struct {
		EventID string `json:"eventId"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/demo/event-config?eventId="+response.EventID, nil)
	req.Header.Set("Authorization", "Bearer "+runner)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("event-config = %d: %s", rec.Code, rec.Body.String())
	}
	var config struct {
		Event struct {
			Venue string `json:"venue"`
		} `json:"event"`
		Kit     []struct{ Item string }       `json:"kit"`
		Rules   []struct{ Name string }       `json:"rules"`
		Formats []struct{ Discipline string } `json:"formats"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &config); err != nil {
		t.Fatal(err)
	}
	if config.Event.Venue != "Town Hall" {
		t.Fatalf("venue = %q, want Town Hall", config.Event.Venue)
	}
	if len(config.Kit) != 2 {
		t.Fatalf("kit = %+v, want Mouth guard and Gi", config.Kit)
	}
	if len(config.Rules) != 2 || len(config.Formats) != 2 {
		t.Fatalf("rules=%d formats=%d, want 2 and 2", len(config.Rules), len(config.Formats))
	}
}

func TestTemplatesRequireAuthentication(t *testing.T) {
	srv := seededAuthServer(t)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/templates", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous templates = %d, want 401", rec.Code)
	}
	runner := sessionToken(t, srv, "u-runner", "tournament_runner")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/templates", nil)
	req.Header.Set("Authorization", "Bearer "+runner)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("runner templates = %d: %s", rec.Code, rec.Body.String())
	}
}

// The generic query API must not bypass the RBAC of the dedicated endpoints.
func TestQueryRespectsTableRBAC(t *testing.T) {
	srv := seededAuthServer(t)
	fighter := sessionToken(t, srv, "u-fighter-01", "fighter")
	get := func(token, path string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	if code := get(fighter, "/api/v1/query?table=users"); code != http.StatusForbidden {
		t.Fatalf("fighter reading users via query = %d, want 403", code)
	}
	if code := get(fighter, "/api/v1/query?table=audit_log"); code != http.StatusForbidden {
		t.Fatalf("fighter reading audit via query = %d, want 403", code)
	}
	runner := sessionToken(t, srv, "u-runner", "tournament_runner")
	if code := get(runner, "/api/v1/query?table=users"); code != http.StatusOK {
		t.Fatalf("runner reading users via query = %d, want 200", code)
	}
}
