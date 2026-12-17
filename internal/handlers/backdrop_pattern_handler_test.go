package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestIsOwnerOrAdminRole(t *testing.T) {
	allowed := []string{"owner", "Owner", "admin", "ADMIN", "superadmin"}
	for _, role := range allowed {
		if !isOwnerOrAdminRole(role) {
			t.Errorf("expected role %q to be allowed", role)
		}
	}

	denied := []string{"crew", "staff", "couple", "", "guest"}
	for _, role := range denied {
		if isOwnerOrAdminRole(role) {
			t.Errorf("expected role %q to be denied", role)
		}
	}
}

func TestBackdropPatternEndpointsRejectCrewAndCouple(t *testing.T) {
	for _, deniedRole := range []string{"crew", "staff", "couple"} {
		app := fiber.New()
		app.Use(func(c *fiber.Ctx) error {
			c.Locals("user_role", deniedRole)
			c.Locals("company_id", "cmp_test")
			return c.Next()
		})
		app.Post("/api/agendas/:id/backdrop-pattern", UploadAgendaBackdropPattern)
		app.Delete("/api/agendas/:id/backdrop-pattern", DeleteAgendaBackdropPattern)

		postReq := httptest.NewRequest(http.MethodPost, "/api/agendas/ag_1/backdrop-pattern", nil)
		postRes, err := app.Test(postReq)
		if err != nil {
			t.Fatalf("POST request failed: %v", err)
		}
		if postRes.StatusCode != http.StatusForbidden {
			t.Errorf("POST role %q expected 403 Forbidden, got %d", deniedRole, postRes.StatusCode)
		}

		delReq := httptest.NewRequest(http.MethodDelete, "/api/agendas/ag_1/backdrop-pattern", nil)
		delRes, err := app.Test(delReq)
		if err != nil {
			t.Fatalf("DELETE request failed: %v", err)
		}
		if delRes.StatusCode != http.StatusForbidden {
			t.Errorf("DELETE role %q expected 403 Forbidden, got %d", deniedRole, delRes.StatusCode)
		}
	}
}
