package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestGenerateNumericOTP(t *testing.T) {
	for i := 0; i < 20; i++ {
		code, err := generateNumericOTP(forgotPasswordOTPLength)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !isValidOTPFormat(code) {
			t.Fatalf("generated invalid OTP %q", code)
		}
	}
}

func TestIsValidOTPFormat(t *testing.T) {
	cases := []struct {
		otp  string
		want bool
	}{
		{"000000", true},
		{"123456", true},
		{"12345", false},
		{"1234567", false},
		{"12a456", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := isValidOTPFormat(tc.otp); got != tc.want {
			t.Errorf("isValidOTPFormat(%q) = %v, want %v", tc.otp, got, tc.want)
		}
	}
}

func TestBuildForgotPasswordOTPMessage(t *testing.T) {
	msg := buildForgotPasswordOTPMessage("Budi", "654321")
	if !strings.Contains(msg, "Halo Budi") || !strings.Contains(msg, "654321") {
		t.Fatalf("unexpected OTP message: %q", msg)
	}
}

func TestForgotPasswordValidationResponses(t *testing.T) {
	app := fiber.New()
	app.Post("/request-otp", RequestForgotPasswordOTP)
	app.Post("/verify-otp", VerifyForgotPasswordOTP)
	app.Post("/reset", ResetPasswordWithOTP)

	tests := []struct {
		name string
		path string
		body string
	}{
		{"request-otp invalid phone", "/request-otp", `{"phone":"123"}`},
		{"verify-otp invalid phone", "/verify-otp", `{"phone":"123","otp":"123456"}`},
		{"verify-otp invalid otp", "/verify-otp", `{"phone":"081234567890","otp":"12ab"}`},
		{"reset short password", "/reset", `{"phone":"081234567890","otp":"123456","new_password":"123"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected status 400, got %d", resp.StatusCode)
			}
		})
	}
}
