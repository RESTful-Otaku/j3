package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/restful-otaku/j3/internal/api"
	"github.com/restful-otaku/j3/internal/techniques"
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

func TestContestLocksAfterFinalResult(t *testing.T) {
	srv := okamiAuthServer(t)
	official := sessionToken(t, srv, "u-keeper-1", "official")
	first := postAuthenticatedJSON(t, srv, official, "/api/v1/fights/ok-fight-13/submit", map[string]any{"outcome": "win_red"})
	if first.Code != http.StatusOK {
		t.Fatalf("first submit = %d: %s", first.Code, first.Body.String())
	}
	second := postAuthenticatedJSON(t, srv, official, "/api/v1/fights/ok-fight-13/submit", map[string]any{"outcome": "win_blue"})
	if second.Code != http.StatusConflict {
		t.Fatalf("second submit = %d, want 409 (result locked)", second.Code)
	}
	// Organisers retain correction authority.
	runner := sessionToken(t, srv, "u-tony", "tournament_runner")
	correction := postAuthenticatedJSON(t, srv, runner, "/api/v1/fights/ok-fight-13/submit", map[string]any{"outcome": "win_blue"})
	if correction.Code != http.StatusOK {
		t.Fatalf("organiser correction = %d: %s", correction.Code, correction.Body.String())
	}
}

func TestUndoRevertsHoldState(t *testing.T) {
	srv := okamiAuthServer(t)
	official := sessionToken(t, srv, "u-keeper-1", "official")
	hold := postAuthenticatedJSON(t, srv, official, "/api/v1/fights/ok-fight-11/hold", map[string]any{"corner": "red", "seconds": 20})
	if hold.Code != http.StatusOK {
		t.Fatalf("hold = %d: %s", hold.Code, hold.Body.String())
	}
	var state api.FightStateView
	if err := json.Unmarshal(hold.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.HoldSeconds != 20 || state.HoldCorner != "red" {
		t.Fatalf("hold state = %+v", state)
	}
	undo := postAuthenticatedJSON(t, srv, official, "/api/v1/fights/ok-fight-11/undo", map[string]any{})
	if undo.Code != http.StatusOK {
		t.Fatalf("undo = %d: %s", undo.Code, undo.Body.String())
	}
	if err := json.Unmarshal(undo.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.HoldSeconds != 0 || state.HoldCorner != "" {
		t.Fatalf("undo left the hold running: %+v", state)
	}
}

func TestCatalogueSelectionIsAuthoritative(t *testing.T) {
	srv := seededServer(t)
	var submission techniques.Technique
	for _, item := range techniques.All() {
		if item.Kind == "submission" {
			submission = item
			break
		}
	}
	if submission.ID == "" {
		t.Fatal("catalogue has no submission")
	}
	// kind omitted on purpose: the catalogue must decide it.
	rec := postJSON(t, srv, "/api/v1/fights/fight-03/event", map[string]any{
		"corner": "red", "techniqueId": submission.ID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("catalogue event = %d: %s", rec.Code, rec.Body.String())
	}
	var state api.FightStateView
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	last := state.Events[len(state.Events)-1]
	if last.Kind != "submission" {
		t.Fatalf("catalogue submission recorded as %q, want submission", last.Kind)
	}
	bad := postJSON(t, srv, "/api/v1/fights/fight-03/event", map[string]any{
		"corner": "red", "techniqueId": "not-a-real-technique", "points": 99,
	})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("unknown technique = %d, want 400", bad.Code)
	}
}

func TestKataAdvanceDoesNotDuplicate(t *testing.T) {
	srv := okamiAuthServer(t)
	runner := sessionToken(t, srv, "u-tony", "tournament_runner")
	var fighter string
	var round int
	if err := srv.Store.QueryRow(`
		SELECT fighter_id, round_number FROM kata_performances
		WHERE event_id = 'ev-okami' AND status = 'complete'
		ORDER BY round_number DESC LIMIT 1`).Scan(&fighter, &round); err != nil {
		t.Skipf("Okami seed has no completed kata: %v", err)
	}
	// Simulate a fighter already promoted into the next round.
	if _, err := srv.Store.Exec(`
		INSERT INTO kata_performances (id, event_id, fighter_id, kata_name, panel_size, round_number, status, total, kata_type)
		SELECT 'test-kata-existing', event_id, fighter_id, kata_name, panel_size, round_number + 1, 'complete', total, kata_type
		FROM kata_performances WHERE fighter_id = ? AND round_number = ? LIMIT 1`, fighter, round); err != nil {
		t.Fatal(err)
	}
	rec := postAuthenticatedJSON(t, srv, runner, "/api/v1/demo/kata/advance", map[string]any{"advanceCount": 8})
	if rec.Code != http.StatusOK {
		t.Fatalf("advance = %d: %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := srv.Store.QueryRow(`
		SELECT COUNT(*) FROM kata_performances
		WHERE event_id = 'ev-okami' AND fighter_id = ? AND round_number = ?`, fighter, round+1).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("fighter duplicated in round %d: %d rows", round+1, count)
	}
}

func TestListsDefaultToActiveEvent(t *testing.T) {
	srv := okamiAuthServer(t)
	var okamiPools, okamiStages int
	if err := srv.Store.QueryRow(`SELECT COUNT(*) FROM pools WHERE event_id = 'ev-okami'`).Scan(&okamiPools); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.QueryRow(`SELECT COUNT(*) FROM bracket_stages WHERE event_id = 'ev-okami'`).Scan(&okamiStages); err != nil {
		t.Fatal(err)
	}
	if okamiPools == 0 && okamiStages == 0 {
		t.Skip("Okami seed has no pools or bracket stages")
	}
	token := sessionToken(t, srv, "u-tony", "tournament_runner")
	var pools struct {
		Pools []struct{ ID string } `json:"pools"`
	}
	if err := json.Unmarshal(getJSONPath(t, srv, "/api/v1/demo/pools", token).Body.Bytes(), &pools); err != nil {
		t.Fatal(err)
	}
	if len(pools.Pools) != okamiPools {
		t.Fatalf("pools defaulted to %d entries, want the active event's %d", len(pools.Pools), okamiPools)
	}
	var stages struct {
		Stages []struct{ ID string } `json:"stages"`
	}
	if err := json.Unmarshal(getJSONPath(t, srv, "/api/v1/demo/brackets", token).Body.Bytes(), &stages); err != nil {
		t.Fatal(err)
	}
	if len(stages.Stages) != okamiStages {
		t.Fatalf("brackets defaulted to %d stages, want the active event's %d", len(stages.Stages), okamiStages)
	}
}

func TestAnonymousFightFeedHidesPhysicalStats(t *testing.T) {
	srv := seededAuthServer(t)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/demo/fights", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("anonymous fights = %d", rec.Code)
	}
	var body struct {
		Fights []struct {
			Red  struct{ HeightCm, WeightKg float64 } `json:"red"`
			Blue struct{ HeightCm, WeightKg float64 } `json:"blue"`
		} `json:"fights"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, fight := range body.Fights {
		if fight.Red.HeightCm != 0 || fight.Red.WeightKg != 0 || fight.Blue.HeightCm != 0 || fight.Blue.WeightKg != 0 {
			t.Fatalf("anonymous feed exposed physical stats: %+v", fight)
		}
	}
	token := sessionToken(t, srv, "u-runner", "tournament_runner")
	authed := getJSONPath(t, srv, "/api/v1/demo/fights", token)
	if err := json.Unmarshal(authed.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	visible := false
	for _, fight := range body.Fights {
		if fight.Red.HeightCm != 0 || fight.Red.WeightKg != 0 || fight.Blue.HeightCm != 0 || fight.Blue.WeightKg != 0 {
			visible = true
		}
	}
	if !visible {
		t.Fatal("authenticated users lost access to fighter stats")
	}
}

func TestManualMedalOverrideReplacesAutoPodium(t *testing.T) {
	srv := seededServer(t)
	// Make sure the derived podium exists before overriding it.
	if rec := postJSON(t, srv, "/api/v1/demo/medals/recompute", map[string]any{}); rec.Code != http.StatusOK {
		t.Fatalf("initial recompute = %d: %s", rec.Code, rec.Body.String())
	}
	var category, discipline, eventType, autoFighter string
	if err := srv.Store.QueryRow(`
		SELECT category_id, discipline_id, event_type, fighter_id FROM medals
		WHERE source = 'auto' AND kind = 'gold' AND category_id IS NOT NULL AND discipline_id IS NOT NULL
		LIMIT 1`).Scan(&category, &discipline, &eventType, &autoFighter); err != nil {
		t.Skipf("seed has no auto gold: %v", err)
	}
	var manualFighter string
	if err := srv.Store.QueryRow(`SELECT id FROM fighters WHERE id <> ? ORDER BY id LIMIT 1`, autoFighter).Scan(&manualFighter); err != nil {
		t.Fatal(err)
	}
	rec := postJSON(t, srv, "/api/v1/demo/medals/award", map[string]any{
		"gold": manualFighter, "category": category, "discipline": discipline, "eventType": eventType,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("manual award = %d: %s", rec.Code, rec.Body.String())
	}
	rec = postJSON(t, srv, "/api/v1/demo/medals/recompute", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("recompute = %d: %s", rec.Code, rec.Body.String())
	}
	var golds int
	var winner string
	if err := srv.Store.QueryRow(`
		SELECT COUNT(*), COALESCE(MAX(fighter_id),'') FROM medals
		WHERE category_id = ? AND discipline_id = ? AND event_type = ? AND kind = 'gold'`,
		category, discipline, eventType).Scan(&golds, &winner); err != nil {
		t.Fatal(err)
	}
	if golds != 1 || winner != manualFighter {
		t.Fatalf("gold medals = %d (winner %q), want exactly the manual override %q", golds, winner, manualFighter)
	}
}
