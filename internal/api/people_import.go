package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

func insertPeopleTx(ctx context.Context, tx *sql.Tx, req createTournamentRequest) error {
	// Reuse clubs by name: a repeated import must not create a second club row
	// (there is no unique constraint on clubs.name, so INSERT OR IGNORE was a no-op).
	clubIDs := map[string]string{}
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM clubs WHERE tenant_id = 'demo-tenant'`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, clubName string
		if err := rows.Scan(&id, &clubName); err != nil {
			rows.Close()
			return err
		}
		clubIDs[strings.ToLower(strings.TrimSpace(clubName))] = id
	}
	rows.Close()

	ensureClub := func(clubName, colour string) (string, error) {
		key := strings.ToLower(strings.TrimSpace(clubName))
		if key == "" {
			return "", nil
		}
		if id, ok := clubIDs[key]; ok {
			return id, nil
		}
		if colour == "" {
			colour = "#2563eb"
		}
		id := newID("club")
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO clubs (id, tenant_id, name, primary_colour) VALUES (?, 'demo-tenant', ?, ?)`,
			id, strings.TrimSpace(clubName), colour); err != nil {
			return "", err
		}
		clubIDs[key] = id
		return id, nil
	}
	for _, club := range req.Clubs {
		if _, err := ensureClub(club.Name, club.Colour); err != nil {
			return err
		}
	}

	// Belt values may be ids or human labels; an unknown label becomes no belt
	// instead of an FK error.
	resolveBelt := func(value string) (any, error) {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, nil
		}
		var id string
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM belt_ranks WHERE id = ? OR lower(label) = lower(?) LIMIT 1`, value, value).Scan(&id)
		if err == sql.ErrNoRows {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return id, nil
	}

	for _, fighter := range req.Fighters {
		gender := fighter.Gender
		if gender == "" {
			gender = "open"
		}
		clubID, err := ensureClub(fighter.Club, "")
		if err != nil {
			return err
		}
		beltID, err := resolveBelt(fighter.BeltRankID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fighters
			 (id, tenant_id, club_id, belt_rank_id, display_name, date_of_birth, weight_kg, gender)
			 VALUES (?, 'demo-tenant', NULLIF(?, ''), ?, ?, ?, ?, ?)`,
			newID("f"), clubID, beltID, fighter.Name, fighter.DOB, fighter.WeightKg, gender); err != nil {
			return err
		}
	}
	return nil
}

// importPeople loads only the clubs and fighters from a saved template.
func (s *Server) importPeople(w http.ResponseWriter, r *http.Request) {
	if !s.requireAction(w, r, "participants", "create") {
		return
	}
	id := r.PathValue("id")
	var config string
	if err := s.Store.QueryRowContext(r.Context(),
		`SELECT config_json FROM tournament_templates WHERE id = ?`, id).Scan(&config); err != nil {
		writeError(w, err)
		return
	}
	var req createTournamentRequest
	if err := json.Unmarshal([]byte(config), &req); err != nil {
		writeError(w, err)
		return
	}
	tx, err := s.Store.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback()
	if err := insertPeopleTx(r.Context(), tx, req); err != nil {
		writeError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "template.import_people", "template", id,
		`{"clubs":`+strconv.Itoa(len(req.Clubs))+`,"fighters":`+strconv.Itoa(len(req.Fighters))+`}`)
	writeJSON(w, http.StatusOK, map[string]any{
		"clubs": len(req.Clubs), "fighters": len(req.Fighters),
	})
}
