package api

import (
	"fmt"
	"net/http"

	"github.com/restful-otaku/j3/internal/rules"
)

type bracketRequest struct {
	EventID        string `json:"eventId"`
	CategoryID     string `json:"categoryId"`
	Format         string `json:"format"`
	TargetPoolSize int    `json:"targetPoolSize"`
	MaxPools       int    `json:"maxPools"`
	Seed           int64  `json:"seed"`
	ThirdPlace     bool   `json:"thirdPlace"`
	Direct         bool   `json:"direct"`
}

type bracketSlotView struct {
	ID          string `json:"id"`
	Position    int    `json:"position"`
	FighterID   string `json:"fighterId"`
	FighterName string `json:"fighterName"`
	Club        string `json:"club"`
	ClubColour  string `json:"clubColour"`
	ClubLogo    string `json:"clubLogo"`
	Belt        string `json:"belt"`
	State       string `json:"state"`
	ResultIcon  string `json:"resultIcon"`
	Source      string `json:"source"`
}

type bracketStageView struct {
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Kind  string            `json:"kind"`
	Slots []bracketSlotView `json:"slots"`
}

type bracketEntrant struct {
	ID, ClubID, Name string
	Seed             int
}

func (s *Server) buildBracket(w http.ResponseWriter, r *http.Request) {
	if !s.requireAction(w, r, "fights", "edit") {
		return
	}
	var req bracketRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	if req.EventID == "" {
		req.EventID = "ev-demo"
	}
	if req.TargetPoolSize < 2 {
		req.TargetPoolSize = 4
	}
	if req.MaxPools < 1 {
		req.MaxPools = 12
	}

	query := `SELECT e.fighter_id, COALESCE(e.club_id,''), COALESCE(f.display_name,e.fighter_id),
		COALESCE(e.seed,0) FROM entrants e JOIN fighters f ON f.id = e.fighter_id
		WHERE e.event_id = ? AND (e.status='active' OR e.status IS NULL)`
	args := []any{req.EventID}
	if req.CategoryID != "" {
		query += ` AND e.category_id = ?`
		args = append(args, req.CategoryID)
	}
	rows, err := s.Store.QueryContext(r.Context(), query, args...)
	if err != nil {
		writeError(w, err)
		return
	}
	entrants := []bracketEntrant{}
	for rows.Next() {
		var e bracketEntrant
		if err := rows.Scan(&e.ID, &e.ClubID, &e.Name, &e.Seed); err != nil {
			rows.Close()
			writeError(w, err)
			return
		}
		entrants = append(entrants, e)
	}
	rows.Close()

	input := make([]rules.Entrant, len(entrants))
	for i, e := range entrants {
		input[i] = rules.Entrant{ID: e.ID, ClubID: e.ClubID, Seed: e.Seed}
	}
	input = rules.SeedEntrants(input, true)
	pools := rules.GeneratePools(input, rules.PoolConstraints{
		TargetPoolSize: req.TargetPoolSize, MaxPools: req.MaxPools,
		SameClubSeparation: true, Seed: req.Seed,
	})
	format := rules.SuggestFormat(req.Format, len(entrants), len(pools))

	type stageSpec struct {
		name, kind string
		slots      []string
	}
	specs := []stageSpec{}
	direct := req.Direct || (req.TargetPoolSize >= len(entrants) && len(entrants) > 0)
	if !direct {
		for _, pool := range pools {
			specs = append(specs, stageSpec{pool.Name, "pool", pool.Members})
		}
	}
	if format != "round_robin" || direct {
		advance := []string{}
		if direct {
			for _, entrant := range input {
				advance = append(advance, entrant.ID)
			}
		} else {
			for _, pool := range pools {
				if len(pool.Members) > 0 {
					advance = append(advance, pool.Members[0])
				}
				if len(pool.Members) > 1 {
					advance = append(advance, pool.Members[1])
				}
			}
		}
		if len(advance) > 8 {
			advance = advance[:8]
		}
		stageNames := []string{"Quarter-final", "Semi-final", "Final"}
		for len(advance) > 1 && len(stageNames) > 0 {
			field := rules.WithByes(advance)
			specs = append(specs, stageSpec{stageNames[0], "knockout", field})
			stageNames = stageNames[1:]
			next := []string{}
			for i := 0; i+1 < len(field); i += 2 {
				if field[i] == "BYE" {
					next = append(next, field[i+1])
				} else {
					next = append(next, field[i])
				}
			}
			advance = next
		}
		if req.ThirdPlace && len(specs) >= 3 {
			specs = append(specs, stageSpec{"Bronze decider", "bronze", []string{}})
		}
	}

	tx, err := s.Store.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(),
		`DELETE FROM bracket_slots WHERE stage_id IN (
		    SELECT id FROM bracket_stages WHERE event_id = ? AND (? = '' OR category_id = ?))`,
		req.EventID, req.CategoryID, req.CategoryID); err != nil {
		writeError(w, err)
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`DELETE FROM bracket_stages WHERE event_id = ? AND (? = '' OR category_id = ?)`,
		req.EventID, req.CategoryID, req.CategoryID); err != nil {
		writeError(w, err)
		return
	}
	for i, spec := range specs {
		stageID := newID("stage")
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO bracket_stages (id, event_id, category_id, name, kind, sort_order)
			VALUES (?, ?, NULLIF(?, ''), ?, ?, ?)`,
			stageID, req.EventID, req.CategoryID, spec.name, spec.kind, i); err != nil {
			writeError(w, err)
			return
		}
		for position, fighterID := range spec.slots {
			if fighterID == "BYE" {
				fighterID = ""
			}
			if _, err := tx.ExecContext(r.Context(), `
				INSERT INTO bracket_slots (id, stage_id, position, fighter_id) VALUES (?, ?, ?, ?)`,
				newID("slot"), stageID, position, nullIfEmpty(fighterID)); err != nil {
				writeError(w, err)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "bracket.build", "event", req.EventID,
		fmt.Sprintf(`{"format":%q,"stages":%d}`, format, len(specs)))
	s.broadcastState("brackets")
	_, _ = s.recomputeAwards(r.Context(), req.EventID)
	stages, err := s.listBrackets(r, req.EventID, req.CategoryID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"format": format, "stages": stages})
}

func (s *Server) listBracketsHandler(w http.ResponseWriter, r *http.Request) {
	eventID := r.URL.Query().Get("eventId")
	if eventID == "" {
		eventID = "ev-demo"
	}
	stages, err := s.listBrackets(r, eventID, r.URL.Query().Get("categoryId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stages": stages})
}

func (s *Server) listBrackets(r *http.Request, eventID, categoryID string) ([]bracketStageView, error) {
	query := `SELECT id, name, kind FROM bracket_stages WHERE event_id = ?`
	args := []any{eventID}
	if categoryID != "" {
		query += ` AND category_id = ?`
		args = append(args, categoryID)
	}
	query += ` ORDER BY sort_order`
	rows, err := s.Store.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	type summary struct{ id, name, kind string }
	summaries := []summary{}
	for rows.Next() {
		var item summary
		if err := rows.Scan(&item.id, &item.name, &item.kind); err != nil {
			rows.Close()
			return nil, err
		}
		summaries = append(summaries, item)
	}
	rows.Close()

	stages := []bracketStageView{}
	for _, summary := range summaries {
		stage := bracketStageView{ID: summary.id, Name: summary.name, Kind: summary.kind, Slots: []bracketSlotView{}}
		slotRows, err := s.Store.QueryContext(r.Context(), `
			SELECT bs.id, bs.position, COALESCE(bs.fighter_id,''), COALESCE(f.display_name,''),
			       COALESCE(c.name,''), COALESCE(c.primary_colour,'#64748b'),
			       COALESCE(c.logo_path,''), COALESCE(b.label,''), bs.state, bs.result_icon, bs.source_slot
			FROM bracket_slots bs
			LEFT JOIN fighters f ON f.id = bs.fighter_id
			LEFT JOIN clubs c ON c.id = f.club_id
			LEFT JOIN belt_ranks b ON b.id = f.belt_rank_id
			WHERE bs.stage_id = ? ORDER BY bs.position`, summary.id)
		if err != nil {
			return nil, err
		}
		for slotRows.Next() {
			var slot bracketSlotView
			if err := slotRows.Scan(&slot.ID, &slot.Position, &slot.FighterID, &slot.FighterName,
				&slot.Club, &slot.ClubColour, &slot.ClubLogo, &slot.Belt, &slot.State, &slot.ResultIcon, &slot.Source); err != nil {
				slotRows.Close()
				return nil, err
			}
			stage.Slots = append(stage.Slots, slot)
		}
		err = slotRows.Err()
		slotRows.Close()
		if err != nil {
			return nil, err
		}
		stages = append(stages, stage)
	}
	return stages, nil
}

type promoteRequest struct {
	ResultIcon string `json:"resultIcon"`
	Winner     bool   `json:"winner"`
}

// promoteSlot records a result in the current round (keeping the card there for
// history) and copies the winner into the next stage's first free slot.
func (s *Server) promoteSlot(w http.ResponseWriter, r *http.Request) {
	if !s.requireAction(w, r, "fights", "edit") {
		return
	}
	slotID := r.PathValue("id")
	var body promoteRequest
	if err := decodeJSON(r, &body); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	var stageID, fighterID, source, eventID, currentState string
	var position int
	if err := s.Store.QueryRowContext(r.Context(),
		`SELECT bs.stage_id, bs.position, COALESCE(bs.fighter_id,''), bs.source_slot, st.event_id, COALESCE(bs.state,'')
		 FROM bracket_slots bs JOIN bracket_stages st ON st.id = bs.stage_id
		 WHERE bs.id = ?`, slotID).
		Scan(&stageID, &position, &fighterID, &source, &eventID, &currentState); err != nil {
		writeError(w, err)
		return
	}
	// A promoted slot is final: re-promoting used to copy the same winner into
	// the next free slot again, duplicating fighters in the bracket.
	if currentState == "advanced" || currentState == "eliminated" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "this slot already has a result"})
		return
	}
	state, icon := "eliminated", "LP"
	if body.Winner {
		state, icon = "advanced", "WP"
	}
	if body.ResultIcon != "" {
		allowedIcons := map[string]bool{"WP": true, "LP": true, "DP": true, "WS": true, "LS": true, "WT": true, "LT": true}
		if !allowedIcons[body.ResultIcon] {
			writeBadRequest(w, "invalid result icon")
			return
		}
		icon = body.ResultIcon
	}
	tx, err := s.Store.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE bracket_slots SET state = ?, result_icon = ? WHERE id = ?`, state, icon, slotID); err != nil {
		writeError(w, err)
		return
	}
	if body.Winner && fighterID != "" {
		var nextSlot string
		err := tx.QueryRowContext(r.Context(), `
			SELECT bs.id FROM bracket_slots bs
			JOIN bracket_stages st ON st.id = bs.stage_id
			JOIN bracket_stages cur ON cur.id = ?
			WHERE st.event_id = cur.event_id
			  AND st.sort_order = cur.sort_order + 1
			  AND st.kind = 'knockout'
			  AND bs.fighter_id IS NULL
			  AND COALESCE(bs.source_slot, '') = ''
			ORDER BY bs.position LIMIT 1`, stageID).Scan(&nextSlot)
		if err == nil {
			if _, err := tx.ExecContext(r.Context(), `
				UPDATE bracket_slots SET fighter_id = ?, source_slot = ? WHERE id = ?`,
				fighterID, slotID, nextSlot); err != nil {
				writeError(w, err)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, err)
		return
	}
	s.audit(r, "bracket.promote", "slot", slotID, fmt.Sprintf(`{"result":%q}`, icon))
	s.broadcastState("brackets")
	s.broadcastState("standings")
	_, _ = s.recomputeAwards(r.Context(), eventID)
	stages, err := s.listBrackets(r, eventID, "")
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stages": stages})
}
