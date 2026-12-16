package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/restful-otaku/j3/internal/auth"
)

// requireRole enforces RBAC from the authenticated session identity only.
// Client-supplied role/actor headers are never trusted.
func (s *Server) requireRole(w http.ResponseWriter, r *http.Request, action auth.Action) bool {
	identity, ok := auth.FromContext(r.Context())
	if !ok || !auth.Can(identity.Role, action) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "your role cannot perform this action"})
		return false
	}
	return true
}

// requireAssigned enforces role and per-contest assignment in one place.
// The runner is the event owner and may override assignment; officials must be
// assigned to the contest they are scoring.
func (s *Server) requireAssigned(w http.ResponseWriter, r *http.Request, action auth.Action, fightID string) bool {
	identity, ok := auth.FromContext(r.Context())
	if !ok || !auth.Can(identity.Role, action) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "your role cannot perform this action"})
		return false
	}
	if identity.Role != auth.RoleAdmin && identity.Role != auth.RoleTournamentRunner &&
		!s.isAssigned(r, fightID, identity.UserID) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "user is not assigned to this contest"})
		return false
	}
	return true
}

// contestLocked stops officials from mutating a contest whose result is final.
// Organisers may still correct it (their actions are audited).
func (s *Server) contestLocked(w http.ResponseWriter, r *http.Request, fightID string) bool {
	if identity, ok := auth.FromContext(r.Context()); ok &&
		(identity.Role == auth.RoleAdmin || identity.Role == auth.RoleTournamentRunner) {
		return false
	}
	var state string
	if err := s.Store.QueryRowContext(r.Context(), `SELECT state FROM fights WHERE id = ?`, fightID).Scan(&state); err != nil {
		return false
	}
	if state == "complete" || state == "forfeit" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "contest is already complete"})
		return true
	}
	return false
}

type liveEvent struct {
	Type    string `json:"type"`
	FightID string `json:"fightId"`
	Payload any    `json:"payload"`
}

// LiveHub fans out authoritative state changes to every open display.
type LiveHub struct {
	mu   sync.Mutex
	subs map[chan liveEvent]bool
	max  int
}

func newLiveHub() *LiveHub {
	return &LiveHub{subs: map[chan liveEvent]bool{}, max: envInt("J3_SSE_MAX_CONNECTIONS", 512)}
}

// subscribe returns ok=false when the connection cap is reached, so a public
// stream cannot be used to exhaust goroutines and memory.
func (h *LiveHub) subscribe() (chan liveEvent, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.max > 0 && len(h.subs) >= h.max {
		return nil, false
	}
	ch := make(chan liveEvent, 32)
	h.subs[ch] = true
	return ch, true
}

func (h *LiveHub) unsubscribe(ch chan liveEvent) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
	close(ch)
}

func (h *LiveHub) broadcast(event liveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- event:
		default: // slow displays skip frames rather than blocking the venue server
		}
	}
}

// broadcastState tells every open view that a non-score dataset changed. Score
// frames keep their authoritative fight payload; this is only an invalidation
// nudge for brackets, contest lists, kata, medals, standings and schedule.
func (s *Server) broadcastState(kind string) {
	if s == nil || s.Hub == nil {
		return
	}
	s.Hub.broadcast(liveEvent{Type: "state.changed", Payload: map[string]string{"kind": kind}})
}

type scoreEventView struct {
	Seq       int    `json:"seq"`
	Kind      string `json:"kind"`
	Corner    string `json:"corner"`
	Points    int    `json:"points"`
	Technique string `json:"technique"`
	Card      string `json:"card"`
	Actor     string `json:"actor"`
	CreatedAt string `json:"createdAt"`
}

type FightStateView struct {
	FightID           string           `json:"fightId"`
	State             string           `json:"state"`
	Outcome           string           `json:"outcome"`
	Running           bool             `json:"running"`
	Seconds           int              `json:"seconds"`
	Round             int              `json:"round"`
	RedScore          int              `json:"redScore"`
	BlueScore         int              `json:"blueScore"`
	RedPenalty        int              `json:"redPenalty"`
	BluePenalty       int              `json:"bluePenalty"`
	RedPenaltyPoints  int              `json:"redPenaltyPoints"`
	BluePenaltyPoints int              `json:"bluePenaltyPoints"`
	HoldSeconds       int              `json:"holdSeconds"`
	HoldCorner        string           `json:"holdCorner"`
	Events            []scoreEventView `json:"events"`
}

func (s *Server) fightState(ctx context.Context, fightID string) (FightStateView, error) {
	view := FightStateView{FightID: fightID, Events: []scoreEventView{}}
	var running int
	var endsAt string
	err := s.Store.QueryRowContext(ctx, `
		SELECT f.state, f.outcome, COALESCE(fs.running,0), COALESCE(fs.seconds_remaining,180),
		       COALESCE(fs.round,1), COALESCE(fs.hold_seconds,0), COALESCE(fs.hold_corner,''),
		       COALESCE(fs.ends_at, '')
		FROM fights f LEFT JOIN fight_state fs ON fs.fight_id = f.id
		WHERE f.id = ?`, fightID).
		Scan(&view.State, &view.Outcome, &running, &view.Seconds, &view.Round,
			&view.HoldSeconds, &view.HoldCorner, &endsAt)
	if err != nil {
		return view, err
	}
	view.Running = running == 1
	if view.Running && endsAt != "" {
		if deadline, err := time.Parse("2006-01-02T15:04:05.999Z", endsAt); err == nil {
			remaining := int(time.Until(deadline).Seconds() + 0.999)
			if remaining < 0 {
				remaining = 0
			}
			view.Seconds = remaining
			view.Running = remaining > 0
		}
	}
	rows, err := s.Store.QueryContext(ctx, `
		SELECT seq, kind, corner, points, technique, card, actor_user_id, created_at
		FROM score_events WHERE fight_id = ? ORDER BY seq`, fightID)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	for rows.Next() {
		var event scoreEventView
		if err := rows.Scan(&event.Seq, &event.Kind, &event.Corner, &event.Points,
			&event.Technique, &event.Card, &event.Actor, &event.CreatedAt); err != nil {
			return view, err
		}
		view.Events = append(view.Events, event)
		if event.Kind == "score" && event.Corner == "red" {
			view.RedScore += event.Points
		}
		if event.Kind == "score" && event.Corner == "blue" {
			view.BlueScore += event.Points
		}
		if event.Kind == "penalty" {
			if event.Corner == "red" {
				view.RedPenalty++
				view.RedPenaltyPoints += event.Points
			}
			if event.Corner == "blue" {
				view.BluePenalty++
				view.BluePenaltyPoints += event.Points
			}
		}
	}
	return view, rows.Err()
}

func (s *Server) broadcastFight(r *http.Request, fightID, kind string) {
	state, err := s.fightState(r.Context(), fightID)
	if err != nil {
		return
	}
	s.Hub.broadcast(liveEvent{Type: kind, FightID: fightID, Payload: state})
}

func (s *Server) getFightState(w http.ResponseWriter, r *http.Request) {
	state, err := s.fightState(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) streamEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, fmt.Errorf("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	if origin := allowedCORSOrigin(r); origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
	}
	// Disable intermediary buffering; SSE must reach displays immediately.
	w.Header().Set("X-Accel-Buffering", "no")
	ch, ok := s.Hub.subscribe()
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "too many live connections; try again shortly"})
		return
	}
	defer s.Hub.unsubscribe(ch)
	fmt.Fprint(w, "retry: 3000\ndata: {\"type\":\"connected\"}\n\n")
	flusher.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case event := <-ch:
			data, _ := json.Marshal(event)
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-heartbeat.C:
			// Comment frame: keeps proxies and mobile NATs from dropping an
			// idle stream without inventing a fake state event.
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

type timerRequest struct {
	Seconds int `json:"seconds"`
	Round   int `json:"round"`
}

func (s *Server) startFight(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.requireAssigned(w, r, auth.ActionScoreFight, id) {
		return
	}
	if s.contestLocked(w, r, id) {
		return
	}
	var body timerRequest
	_ = decodeJSON(r, &body)
	seconds := body.Seconds
	if seconds < 10 || seconds > 3600 {
		seconds = 180
	}
	_, err := s.Store.ExecContext(r.Context(), `
		INSERT INTO fight_state (fight_id, seconds_remaining, running, round, ends_at)
		VALUES (?, ?, 1, ?, strftime('%Y-%m-%dT%H:%M:%fZ','now', ?))
		ON CONFLICT(fight_id) DO UPDATE SET running = 1,
		  seconds_remaining = excluded.seconds_remaining,
		  ends_at = strftime('%Y-%m-%dT%H:%M:%fZ','now', ?),
		  round = excluded.round`,
		id, seconds, max(1, body.Round), fmt.Sprintf("+%d seconds", seconds),
		fmt.Sprintf("+%d seconds", seconds))
	if err != nil {
		writeError(w, err)
		return
	}
	_, _ = s.Store.ExecContext(r.Context(), `UPDATE fights SET state='live', outcome='' WHERE id=?`, id)
	s.audit(r, "fight.start", "fight", id, fmt.Sprintf(`{"seconds":%d}`, seconds))
	s.broadcastFight(r, id, "fight.started")
	s.getFightState(w, r)
}

func (s *Server) pauseFight(w http.ResponseWriter, r *http.Request) {
	s.setRunning(w, r, 0, "fight.pause")
}

func (s *Server) resumeFight(w http.ResponseWriter, r *http.Request) {
	s.setRunning(w, r, 1, "fight.resume")
}

func (s *Server) setRunning(w http.ResponseWriter, r *http.Request, value int, action string) {
	id := r.PathValue("id")
	if !s.requireAssigned(w, r, auth.ActionScoreFight, id) {
		return
	}
	if s.contestLocked(w, r, id) {
		return
	}
	_, err := s.Store.ExecContext(r.Context(), `
		INSERT INTO fight_state (fight_id, running) VALUES (?, ?)
		ON CONFLICT(fight_id) DO UPDATE SET
		  running = excluded.running,
		  ends_at = CASE WHEN excluded.running = 1
		    THEN strftime('%Y-%m-%dT%H:%M:%fZ','now', '+' || fight_state.seconds_remaining || ' seconds')
		    ELSE '' END,
		  seconds_remaining = CASE WHEN excluded.running = 0 AND fight_state.ends_at <> ''
		    THEN MAX(0, CAST((julianday(fight_state.ends_at) - julianday('now')) * 86400 AS INTEGER))
		    ELSE fight_state.seconds_remaining END`, id, value)
	if err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, action, "fight", id, fmt.Sprintf(`{"running":%d}`, value))
	s.broadcastFight(r, id, action)
	s.getFightState(w, r)
}

var allowedPenaltyCards = map[string]bool{
	"": true, "yellow": true, "red": true, "shido": true,
	"hansoku": true, "warning": true,
}

type scoreRequest struct {
	Corner      string `json:"corner"`
	Points      int    `json:"points"`
	Technique   string `json:"technique"`
	Card        string `json:"card"`
	Kind        string `json:"kind"`
	TechniqueID string `json:"techniqueId"`
	PointLabel  string `json:"pointLabel"`
}

func (s *Server) addFightEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.requireAssigned(w, r, auth.ActionScoreFight, id) {
		return
	}
	if s.contestLocked(w, r, id) {
		return
	}
	var body scoreRequest
	if err := decodeJSON(r, &body); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	if body.Corner != "red" && body.Corner != "blue" {
		writeBadRequest(w, "corner must be red or blue")
		return
	}
	// Resolve catalogue selections against the event's configured rule set
	// BEFORE validating the kind: a catalogue submission or penalty must be
	// allowed to set its own kind. Legacy callers sending raw points keep working.
	if err := s.resolveScoringInput(r.Context(), id, &body); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	kind := body.Kind
	if kind == "" {
		kind = "score"
	}
	if kind != "score" && kind != "penalty" && kind != "submission" {
		writeBadRequest(w, "unknown event kind")
		return
	}
	body.Kind = kind
	if body.Points < -10 || body.Points > 100 {
		writeBadRequest(w, "points must be between -10 and 100")
		return
	}
	if body.Card != "" && !allowedPenaltyCards[body.Card] {
		writeBadRequest(w, "unknown penalty card")
		return
	}
	identity, _ := auth.FromContext(r.Context())
	actor := identity.UserID
	if actor == "" {
		actor = "system"
	}
	payload, _ := json.Marshal(body)
	// A single INSERT ... SELECT derives the next sequence atomically, so two
	// scorers submitting simultaneously cannot collide on the UNIQUE(fight_id,seq).
	_, err := s.Store.ExecContext(r.Context(), `
		INSERT INTO score_events
		 (fight_id, seq, kind, corner, points, technique, card, actor_user_id, payload_json)
		SELECT ?, COALESCE(MAX(seq),0)+1, ?, ?, ?, ?, ?, ?, ?
		FROM score_events WHERE fight_id = ?`,
		id, body.Kind, body.Corner, body.Points, body.Technique, body.Card, actor, string(payload), id)
	if err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "fight."+body.Kind, "fight", id, string(payload))
	s.broadcastFight(r, id, "fight.event")
	s.getFightState(w, r)
}

func (s *Server) startHold(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.requireAssigned(w, r, auth.ActionScoreFight, id) {
		return
	}
	if s.contestLocked(w, r, id) {
		return
	}
	var body struct {
		Corner  string `json:"corner"`
		Seconds int    `json:"seconds"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	if body.Corner != "red" && body.Corner != "blue" {
		writeBadRequest(w, "corner must be red or blue")
		return
	}
	if body.Seconds < 1 || body.Seconds > 120 {
		body.Seconds = 20
	}
	if _, err := s.Store.ExecContext(r.Context(), `
		INSERT INTO fight_state (fight_id, hold_seconds, hold_corner) VALUES (?, ?, ?)
		ON CONFLICT(fight_id) DO UPDATE SET hold_seconds = excluded.hold_seconds,
		  hold_corner = excluded.hold_corner`, id, body.Seconds, body.Corner); err != nil {
		writeError(w, err)
		return
	}
	payload, _ := json.Marshal(body)
	// INSERT ... SELECT derives the sequence atomically, so a hold racing a
	// score can never collide on UNIQUE(fight_id, seq).
	_, _ = s.Store.ExecContext(r.Context(), `
		INSERT INTO score_events (fight_id, seq, kind, corner, payload_json)
		SELECT ?, COALESCE(MAX(seq),0)+1, 'hold', ?, ? FROM score_events WHERE fight_id = ?`,
		id, body.Corner, string(payload), id)
	s.audit(r, "fight.hold", "fight", id, string(payload))
	s.broadcastFight(r, id, "fight.hold")
	s.getFightState(w, r)
}

func (s *Server) undoFightEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.requireAssigned(w, r, auth.ActionScoreFight, id) {
		return
	}
	if s.contestLocked(w, r, id) {
		return
	}
	var nullableSeq sql.NullInt64
	if err := s.Store.QueryRowContext(r.Context(),
		`SELECT MAX(seq) FROM score_events WHERE fight_id = ?`, id).Scan(&nullableSeq); err != nil {
		writeError(w, err)
		return
	}
	if !nullableSeq.Valid {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "nothing to undo"})
		return
	}
	seq := int(nullableSeq.Int64)
	var kind string
	if err := s.Store.QueryRowContext(r.Context(),
		`SELECT kind FROM score_events WHERE fight_id = ? AND seq = ?`, id, seq).Scan(&kind); err != nil {
		writeError(w, err)
		return
	}
	// Delete the current maximum in one statement and check the row count, so
	// two simultaneous undos cannot both claim to have removed the same event.
	res, err := s.Store.ExecContext(r.Context(),
		`DELETE FROM score_events WHERE fight_id = ? AND seq = (SELECT MAX(seq) FROM score_events WHERE fight_id = ?)`, id, id)
	if err != nil {
		writeError(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "state changed; retry"})
		return
	}
	// Undo the state the event caused, not just the ledger row.
	switch kind {
	case "hold":
		_, _ = s.Store.ExecContext(r.Context(),
			`UPDATE fight_state SET hold_seconds = 0, hold_corner = '' WHERE fight_id = ?`, id)
	case "technical", "forfeit":
		_, _ = s.Store.ExecContext(r.Context(), `
			UPDATE fights SET state = 'live', outcome = '', completed_at = NULL, version = version + 1
			WHERE id = ? AND state IN ('complete', 'forfeit')`, id)
	}
	s.audit(r, "fight.undo", "fight", id, fmt.Sprintf(`{"seq":%d,"kind":%q}`, seq, kind))
	s.recomputeAwardsForFight(r, id)
	s.broadcastState("medals")
	s.broadcastState("standings")
	s.broadcastFight(r, id, "fight.undo")
	s.getFightState(w, r)
}

type submitRequest struct {
	Outcome string `json:"outcome"`
}

func (s *Server) submitFight(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.requireAssigned(w, r, auth.ActionScoreFight, id) {
		return
	}
	if s.contestLocked(w, r, id) {
		return
	}
	var body submitRequest
	if err := decodeJSON(r, &body); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	valid := map[string]bool{"win_red": true, "win_blue": true, "draw": true}
	if !valid[body.Outcome] {
		writeBadRequest(w, "outcome must be win_red, win_blue or draw")
		return
	}
	_, err := s.Store.ExecContext(r.Context(), `
		UPDATE fights SET state='complete', outcome=?, completed_at=strftime('%Y-%m-%dT%H:%M:%fZ','now')
		WHERE id=?`, body.Outcome, id)
	if err != nil {
		writeError(w, err)
		return
	}
	_, _ = s.Store.ExecContext(r.Context(), `UPDATE fight_state SET running=0 WHERE fight_id=?`, id)
	s.audit(r, "fight.submit", "fight", id, fmt.Sprintf(`{"outcome":%q}`, body.Outcome))
	s.broadcastFight(r, id, "fight.complete")
	s.broadcastState("fights")
	s.broadcastState("brackets")
	s.broadcastState("medals")
	s.broadcastState("standings")
	s.recomputeAwardsForFight(r, id)
	s.getFightState(w, r)
}

func (s *Server) audit(r *http.Request, action, targetType, targetID, after string) {
	userID, role := "system", "system"
	if identity, ok := auth.FromContext(r.Context()); ok {
		userID, role = identity.UserID, string(identity.Role)
	}
	_, _ = s.Store.ExecContext(r.Context(), `
		INSERT INTO audit_log
		 (tenant_id, actor_user_id, actor_role, action, target_type, target_id, after_json)
		 VALUES ('demo-tenant', ?, ?, ?, ?, ?, ?)`,
		userID, role, action, targetType, targetID, after)
}

// StartClock decrements running fights once per second and broadcasts ticks.
func (s *Server) StartClock(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.tickClock(ctx)
			}
		}
	}()
}

func (s *Server) tickClock(ctx context.Context) {
	rows, err := s.Store.QueryContext(ctx,
		`SELECT fight_id FROM fight_state WHERE running = 1 OR hold_seconds > 0`)
	if err != nil {
		return
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		_, _ = s.Store.ExecContext(ctx, `
			UPDATE fight_state
			SET seconds_remaining = CASE WHEN running = 1 AND ends_at <> ''
			  THEN MAX(0, CAST((julianday(ends_at) - julianday('now')) * 86400 AS INTEGER))
			  ELSE seconds_remaining END,
			  running = CASE WHEN running = 1 AND ends_at <> ''
			    AND julianday(ends_at) <= julianday('now') THEN 0 ELSE running END,
			  hold_seconds = MAX(0, hold_seconds - 1),
			  hold_corner = CASE WHEN hold_seconds <= 1 THEN '' ELSE hold_corner END
			WHERE fight_id = ?`, id)
		state, err := s.fightState(ctx, id)
		if err == nil {
			s.Hub.broadcast(liveEvent{Type: "clock", FightID: id, Payload: state})
		}
	}
}
