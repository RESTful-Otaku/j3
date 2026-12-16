package api

import (
	"testing"

	"github.com/restful-otaku/j3/internal/auth"
)

// The authority chain is admin → runner: a runner must never be able to
// suspend, delete or password-reset an admin.
func TestRunnerCannotManageAdmin(t *testing.T) {
	if canManageUser(auth.RoleTournamentRunner, "", auth.RoleAdmin, "") {
		t.Fatal("runner must not manage an admin")
	}
	if !canManageUser(auth.RoleAdmin, "", auth.RoleTournamentRunner, "") {
		t.Fatal("admin must manage a runner")
	}
	if !canManageUser(auth.RoleTournamentRunner, "", auth.RoleFighter, "") {
		t.Fatal("runner should still manage participants")
	}
	if canManageUser(auth.RoleClubLeader, "club-a", auth.RoleFighter, "club-b") {
		t.Fatal("club leader must not manage another club's fighter")
	}
}
