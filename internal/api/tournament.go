package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/restful-otaku/j3/internal/auth"
)

type createDiscipline struct {
	Name         string   `json:"name"`
	Title        string   `json:"title"`
	Style        string   `json:"style"`
	Scoring      string   `json:"scoring"`
	MatchSeconds int      `json:"matchSeconds"`
	Rounds       int      `json:"rounds"`
	Requirements []string `json:"requirements"`
	Points       []struct {
		Label string  `json:"label"`
		Value float64 `json:"value"`
	} `json:"points"`
}

type createCategory struct {
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Gender     string  `json:"gender"`
	Min        float64 `json:"min"`
	Max        float64 `json:"max"`
	BeltRankID string  `json:"beltRankId"`
	Ranges     []struct {
		Kind string  `json:"kind"`
		Min  float64 `json:"min"`
		Max  float64 `json:"max"`
	} `json:"ranges"`
}

type createConstraints struct {
	Cap           int    `json:"cap"`
	MaxPools      int    `json:"maxPools"`
	AutoPlace     bool   `json:"autoPlace"`
	SeparateClubs bool   `json:"separateClubs"`
	GenderPolicy  string `json:"genderPolicy"`
}

type createInvite struct {
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
	ClubName string `json:"clubName"`
}

type createTournamentRequest struct {
	Name          string              `json:"name"`
	Title         string              `json:"title"`
	Venue         string              `json:"venue"`
	StartDate     string              `json:"startDate"`
	EndDate       string              `json:"endDate"`
	Theme         string              `json:"theme"`
	LogoPath      string              `json:"logoPath"`
	BannerPath    string              `json:"bannerPath"`
	TemplateName  string              `json:"templateName"`
	SaveTemplate  bool                `json:"saveTemplate"`
	Disciplines   []createDiscipline  `json:"disciplines"`
	Categories    []createCategory    `json:"categories"`
	Constraints   createConstraints   `json:"constraints"`
	Invites       []createInvite      `json:"invites"`
	Protection    []string            `json:"protection"`
	CornerColours map[string]string   `json:"cornerColours"`
	CornerLabels  map[string]string   `json:"cornerLabels"`
	Schedule      []map[string]string `json:"schedule"`
	Clubs         []struct {
		Name   string `json:"name"`
		Colour string `json:"colour"`
	} `json:"clubs"`
	Fighters []struct {
		Name       string  `json:"name"`
		Club       string  `json:"club"`
		BeltRankID string  `json:"beltRankId"`
		WeightKg   float64 `json:"weightKg"`
		DOB        string  `json:"dob"`
		Gender     string  `json:"gender"`
	} `json:"fighters"`
}

func themeTokens(preset string) string {
	switch strings.ToLower(preset) {
	case "street":
		return `{"primary":"#ef4444","accent":"#fbbf24","ink":"#f8fafc","style":"street"}`
	case "ocean":
		return `{"primary":"#0ea5e9","accent":"#22d3ee","ink":"#f8fafc","style":"ocean"}`
	default:
		return `{"primary":"#2563eb","accent":"#f59e0b","ink":"#0f172a","style":"classic"}`
	}
}

func writeBadRequest(w http.ResponseWriter, message string) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
}

func (s *Server) createTournament(w http.ResponseWriter, r *http.Request) {
	if !s.requireOrgRole(w, r) {
		return
	}
	var req createTournamentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeBadRequest(w, err.Error())
		return
	}
	s.createFromRequest(w, r, req)
}

// importTemplate recreates an event from a saved template configuration.
func (s *Server) importTemplate(w http.ResponseWriter, r *http.Request) {
	if !s.requireOrgRole(w, r) {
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
	s.createFromRequest(w, r, req)
}

// createFromRequest turns a validated wizard payload into a real event skeleton.
func (s *Server) createFromRequest(w http.ResponseWriter, r *http.Request, req createTournamentRequest) {
	if strings.TrimSpace(req.Name) == "" {
		writeBadRequest(w, "event name is required")
		return
	}
	if len(req.Disciplines) == 0 {
		writeBadRequest(w, "add at least one discipline")
		return
	}
	if len(req.Categories) == 0 {
		writeBadRequest(w, "add at least one category")
		return
	}
	for _, d := range req.Disciplines {
		if strings.TrimSpace(d.Name) == "" {
			writeBadRequest(w, "every discipline needs a name")
			return
		}
	}

	// Internal scoring slots stay "red"/"blue" for determinism, but the
	// organiser-facing labels and colours default to Red vs White and are
	// completely configurable per event.
	cornerColours := req.CornerColours
	if len(cornerColours) == 0 {
		cornerColours = map[string]string{"red": "#b91c1c", "blue": "#f8fafc"}
	}
	cornerLabels := req.CornerLabels
	if len(cornerLabels) == 0 {
		cornerLabels = map[string]string{"red": "RED", "blue": "WHITE"}
	}
	detailsJSON, _ := json.Marshal(map[string]any{
		"disciplines": req.Disciplines, "protection": req.Protection,
		"cornerColours": cornerColours, "cornerLabels": cornerLabels,
		"schedule": req.Schedule, "venue": req.Venue,
	})
	categoryJSON, _ := json.Marshal(req.Categories)
	constraintJSON, _ := json.Marshal(req.Constraints)
	inviteJSON, _ := json.Marshal(req.Invites)
	configJSON, _ := json.Marshal(req)

	eventID := newID("ev")
	themeID := newID("theme")
	ruleSetID := newID("rs")
	formatID := newID("fmt")
	templateID := newID("tpl")
	if !req.SaveTemplate {
		templateID = ""
	}

	tx, err := s.Store.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, err)
		return
	}
	defer tx.Rollback()

	exec := func(query string, args ...any) {
		if err != nil {
			return
		}
		_, err = tx.ExecContext(r.Context(), query, args...)
	}

	exec(`INSERT INTO themes (id, tenant_id, name, tokens_json, logo_path, banner_path)
		VALUES (?, 'demo-tenant', ?, ?, ?, ?)`,
		themeID, req.Name+" theme", themeTokens(req.Theme), req.LogoPath, req.BannerPath)
	exec(`INSERT INTO rule_sets (id, tenant_id, name, config_json) VALUES (?, 'demo-tenant', ?, ?)`,
		ruleSetID, req.Name+" rules", string(detailsJSON))
	exec(`INSERT INTO format_policies (id, tenant_id, name, config_json) VALUES (?, 'demo-tenant', ?, ?)`,
		formatID, req.Name+" format", string(constraintJSON))
	exec(`INSERT INTO events
		(id, tenant_id, theme_id, rule_set_id, format_policy_id, name, starts_at, ends_at, status)
		VALUES (?, 'demo-tenant', ?, ?, ?, ?, ?, ?, 'draft')`,
		eventID, themeID, ruleSetID, formatID, req.TitleOrName(), req.StartDate, req.EndDate)
	if err != nil {
		writeError(w, err)
		return
	}

	disciplineIDs := make([]string, 0, len(req.Disciplines))
	for i, discipline := range req.Disciplines {
		rulesJSON, _ := json.Marshal(discipline)
		disciplineID := newID("disc")
		disciplineIDs = append(disciplineIDs, disciplineID)
		exec(`INSERT INTO disciplines (id, event_id, name, rules_json, sort_order) VALUES (?, ?, ?, ?, ?)`,
			disciplineID, eventID, discipline.Name, string(rulesJSON), i)
		if err != nil {
			writeError(w, err)
			return
		}
	}

	// The event-details page reads event_info, kit_requirements,
	// discipline_rules and discipline_formats. Project the wizard's answers
	// into those tables so a freshly created tournament is never a blank
	// shell (venue and required equipment used to live only in the event
	// details JSON and never reached the page).
	organiser := "J3 Organiser"
	if identity, ok := auth.FromContext(r.Context()); ok {
		_ = tx.QueryRowContext(r.Context(),
			`SELECT display_name FROM users WHERE id = ?`, identity.UserID).Scan(&organiser)
	}
	exec(`INSERT OR REPLACE INTO event_info
		(event_id, organiser, venue, costs_json, refreshments, parking, hotel_json, evening_json, course_json, attendance_rule)
		VALUES (?, ?, ?, '[]', '', '', '[]', '{}', '{"required":true}', '')`,
		eventID, organiser, req.Venue)
	if err != nil {
		writeError(w, err)
		return
	}
	seenKit := map[string]bool{}
	addKit := func(item, note string) {
		item = strings.TrimSpace(item)
		if item == "" || seenKit[strings.ToLower(item)] {
			return
		}
		seenKit[strings.ToLower(item)] = true
		exec(`INSERT INTO kit_requirements (id, event_id, item, note) VALUES (?, ?, ?, ?)`,
			newID("kit"), eventID, item, note)
	}
	for _, item := range req.Protection {
		addKit(item, "Required for all competitors")
	}
	for _, discipline := range req.Disciplines {
		for _, item := range discipline.Requirements {
			addKit(item, "Required for "+discipline.Name)
		}
	}
	if err != nil {
		writeError(w, err)
		return
	}
	for i, discipline := range req.Disciplines {
		rulesJSON, _ := json.Marshal(discipline)
		kind := "fight"
		if strings.Contains(strings.ToLower(discipline.Name), "kata") {
			kind = "kata"
		}
		exec(`INSERT INTO discipline_rules (id, event_id, name, kind, notes, rules_json)
			VALUES (?, ?, ?, ?, ?, ?)`,
			newID("dr"), eventID, discipline.Name, kind,
			strings.Join(discipline.Requirements, ", "), string(rulesJSON))
		if err != nil {
			writeError(w, err)
			return
		}
		exec(`INSERT INTO discipline_formats
			(event_id, discipline_id, format, knockout, third_place, dual_bronze, retry_ties, order_policy)
			VALUES (?, ?, 'round_robin', 'single_elimination', 'if_not_met', 1, 0, 'weight_then_age')`,
			eventID, disciplineIDs[i])
		if err != nil {
			writeError(w, err)
			return
		}
	}
	for i, category := range req.Categories {
		kind := category.Kind
		if kind == "" {
			// The categories.kind column is CHECK-constrained; a caller that
			// omits it (e.g. a quick "invite my club member" flow) gets the
			// permissive open-division default rather than a 500.
			kind = "combined"
		}
		exec(`INSERT INTO categories
			(id, event_id, name, kind, min_value, max_value, belt_rank_id, gender, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			newID("cat"), eventID, category.Name, kind, category.Min, category.Max,
			nullIfEmpty(category.BeltRankID), category.Gender, i)
		if err != nil {
			writeError(w, err)
			return
		}
	}
	if err := insertPeopleTx(r.Context(), tx, req); err != nil {
		writeError(w, err)
		return
	}
	actorID, actorRole := "system", "system"
	if identity, ok := auth.FromContext(r.Context()); ok {
		actorID, actorRole = identity.UserID, string(identity.Role)
	}
	inviteLinks := []map[string]string{}
	for _, invite := range req.Invites {
		var clubID any
		if invite.ClubName != "" {
			var found string
			if tx.QueryRowContext(r.Context(),
				`SELECT id FROM clubs WHERE tenant_id = 'demo-tenant' AND name = ?`, invite.ClubName).
				Scan(&found) == nil {
				clubID = found
			}
		}
		target := auth.CanonicalRole(invite.Role)
		if target == "" {
			writeBadRequest(w, "unknown invitation role")
			return
		}
		// The wizard must obey the same authority chain as POST /invites: a
		// runner cannot mint an admin invite through tournament creation.
		actorClub := ""
		_ = tx.QueryRowContext(r.Context(),
			`SELECT COALESCE(club_id, '') FROM users WHERE id = ?`, actorID).Scan(&actorClub)
		targetClub := ""
		if clubID != nil {
			targetClub, _ = clubID.(string)
		}
		if !auth.CanInvite(auth.Role(actorRole), target, actorClub, targetClub) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "your role cannot invite this account type or club",
			})
			return
		}
		var existingID, existingStatus string
		err := tx.QueryRowContext(r.Context(),
			`SELECT id, status FROM users WHERE tenant_id = 'demo-tenant' AND lower(email) = lower(?)`, invite.Email).
			Scan(&existingID, &existingStatus)
		if err != nil && err != sql.ErrNoRows {
			writeError(w, err)
			return
		}
		if err == nil && existingStatus != "invited" {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "an active account already uses this email",
			})
			return
		}
		persisted, isAdmin := auth.PersistedRole(target)
		userID := existingID
		if userID == "" {
			userID = newID("user")
			source := "independent"
			if clubID != nil {
				source = "club_invite"
			}
			_, err = tx.ExecContext(r.Context(), `
				INSERT INTO users (id, tenant_id, club_id, role, is_admin, display_name, email,
				                   password_hash, source, status, invited_by, updated_at)
				VALUES (?, 'demo-tenant', ?, ?, ?, ?, ?, '', ?, 'invited', ?, strftime('%Y-%m-%dT%H:%M:%fZ','now'))`,
				userID, clubID, persisted, boolInt(isAdmin), invite.Email, invite.Email, source, actorID)
		} else {
			_, err = tx.ExecContext(r.Context(), `
				UPDATE users SET club_id = ?, role = ?, is_admin = ?, invited_by = ?,
				       updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id = ?`,
				clubID, persisted, boolInt(isAdmin), actorID, userID)
		}
		if err != nil {
			writeError(w, err)
			return
		}

		token, err := newInviteToken()
		if err != nil {
			writeError(w, err)
			return
		}
		expiresAt := time.Now().UTC().Add(inviteLifetime).Format(sessionTimeLayout)
		exec(`INSERT INTO invitations
			(id, tenant_id, event_id, club_id, role, email, token_hash, state,
			 expires_at, invited_by, actor_role, created_at)
			VALUES (?, 'demo-tenant', ?, ?, ?, ?, ?, 'pending', ?, ?, ?,
			        strftime('%Y-%m-%dT%H:%M:%fZ','now'))`,
			newID("inv"), eventID, clubID, string(target), invite.Email,
			hashInviteToken(token), expiresAt, actorID, actorRole)
		if err != nil {
			writeError(w, err)
			return
		}
		inviteLinks = append(inviteLinks, map[string]string{
			"email": invite.Email, "role": string(target),
			"token": token, "inviteUrl": "/invite/" + token,
		})
	}
	if templateID != "" {
		exec(`INSERT INTO tournament_templates (id, tenant_id, name, config_json)
			VALUES (?, 'demo-tenant', ?, ?)`,
			templateID, req.TemplateNameOrName(), string(configJSON))
		if err != nil {
			writeError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, err)
		return
	}

	s.audit(r, "tournament.create", "event", eventID,
		fmt.Sprintf(`{"disciplines":%d,"categories":%d,"invites":%d}`,
			len(req.Disciplines), len(req.Categories), len(req.Invites)))
	writeJSON(w, http.StatusCreated, map[string]any{
		"eventId": eventID, "templateId": templateID,
		"disciplineCount": len(req.Disciplines), "categoryCount": len(req.Categories),
		"inviteCount": len(req.Invites), "categoryJson": string(categoryJSON),
		"inviteJson": string(inviteJSON), "inviteLinks": inviteLinks,
	})
}

func (req createTournamentRequest) TitleOrName() string {
	if strings.TrimSpace(req.Title) != "" {
		return req.Title
	}
	return req.Name
}

func (req createTournamentRequest) TemplateNameOrName() string {
	if strings.TrimSpace(req.TemplateName) != "" {
		return req.TemplateName
	}
	return req.Name + " template"
}

func (s *Server) templates(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.QueryContext(r.Context(), `
		SELECT id, name, config_json, created_at FROM tournament_templates
		WHERE tenant_id = 'demo-tenant' ORDER BY created_at DESC`)
	if err != nil {
		writeError(w, err)
		return
	}
	defer rows.Close()
	type template struct {
		ID, Name, ConfigJSON, CreatedAt string
	}
	list := []template{}
	for rows.Next() {
		var item template
		if err := rows.Scan(&item.ID, &item.Name, &item.ConfigJSON, &item.CreatedAt); err != nil {
			writeError(w, err)
			return
		}
		list = append(list, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": list})
}
