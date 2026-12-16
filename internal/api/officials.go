package api

import "net/http"

type officialAssignment struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

// assignOfficial assigns a referee, judge or scorekeeper to a contest.
func (s *Server) assignOfficial(w http.ResponseWriter, r *http.Request) {
	// Assignment is an organiser control: an official must not be able to
	// assign themselves to a contest and thereby unlock scoring it.
	if !s.requireOrgRole(w, r) {
		return
	}
	fightID := r.PathValue("id")
	var body officialAssignment
	if err := decodeJSON(r, &body); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	allowed := map[string]bool{"referee": true, "judge": true, "scorekeeper": true}
	if !allowed[body.Role] || body.UserID == "" {
		writeBadRequest(w, "userId and a valid role are required")
		return
	}
	var fightExists string
	if err := s.Store.QueryRowContext(r.Context(),
		`SELECT id FROM fights WHERE id = ?`, fightID).Scan(&fightExists); err != nil {
		writeError(w, err)
		return
	}
	var targetRole string
	if err := s.Store.QueryRowContext(r.Context(),
		`SELECT role FROM users WHERE id = ? AND status = 'active'`, body.UserID).Scan(&targetRole); err != nil {
		writeError(w, err)
		return
	}
	staffRoles := map[string]bool{"official": true, "tournament_runner": true, "admin": true}
	if !staffRoles[targetRole] {
		writeBadRequest(w, "only officials and runners can be assigned to a contest")
		return
	}
	if _, err := s.Store.ExecContext(r.Context(), `
		INSERT OR REPLACE INTO fight_officials (fight_id, user_id, role) VALUES (?, ?, ?)`,
		fightID, body.UserID, body.Role); err != nil {
		writeError(w, err)
		return
	}
	s.broadcastState("officials")
	s.audit(r, "official.assign", "fight", fightID,
		`{"userId":"`+body.UserID+`","role":"`+body.Role+`"}`)
	writeJSON(w, http.StatusOK, map[string]any{"fightId": fightID, "userId": body.UserID, "role": body.Role, "status": "assigned"})
}

func (s *Server) isAssigned(r *http.Request, fightID, userID string) bool {
	var found string
	err := s.Store.QueryRowContext(r.Context(), `
		SELECT role FROM fight_officials WHERE fight_id = ? AND user_id = ? LIMIT 1`,
		fightID, userID).Scan(&found)
	return err == nil
}
