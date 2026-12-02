package utils

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFormatWhatsAppTarget(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"081234567890", "6281234567890"},
		{"+62 812-3456-7890", "6281234567890"},
		{"6281234567890", "6281234567890"},
		{"0812 3456 789", "628123456789"},
	}

	for _, tc := range cases {
		if got := FormatWhatsAppTarget(tc.input); got != tc.want {
			t.Errorf("FormatWhatsAppTarget(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestSendViaFonnte(t *testing.T) {
	t.Run("returns ErrWhatsAppNotConfigured when token missing", func(t *testing.T) {
		t.Setenv("FONNTE_TOKEN", "")
		err := sendViaFonnte("081234567890", "Test OTP")
		if !errors.Is(err, ErrWhatsAppNotConfigured) {
			t.Fatalf("expected ErrWhatsAppNotConfigured, got %v", err)
		}
	})

	t.Run("sends form payload with authorization header and succeeds", func(t *testing.T) {
		var gotAuth, gotTarget, gotMessage, gotCountry string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			_ = r.ParseForm()
			gotTarget = r.FormValue("target")
			gotMessage = r.FormValue("message")
			gotCountry = r.FormValue("countryCode")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": true})
		}))
		defer srv.Close()

		t.Setenv("FONNTE_TOKEN", "secret-token-123")
		t.Setenv("FONNTE_API_URL", srv.URL)

		if err := sendViaFonnte("0812-3456-7890", "Kode OTP: 123456"); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if gotAuth != "secret-token-123" {
			t.Errorf("Authorization = %q, want %q", gotAuth, "secret-token-123")
		}
		if gotTarget != "6281234567890" {
			t.Errorf("target = %q, want %q", gotTarget, "6281234567890")
		}
		if gotMessage != "Kode OTP: 123456" {
			t.Errorf("message = %q, want %q", gotMessage, "Kode OTP: 123456")
		}
		if gotCountry != "62" {
			t.Errorf("countryCode = %q, want %q", gotCountry, "62")
		}
	})

	t.Run("returns error when Fonnte returns status=false", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status": false,
				"reason": "device disconnected",
			})
		}))
		defer srv.Close()

		t.Setenv("FONNTE_TOKEN", "secret-token-123")
		t.Setenv("FONNTE_API_URL", srv.URL)

		err := sendViaFonnte("081234567890", "Kode OTP: 123456")
		if err == nil {
			t.Fatal("expected error when status=false, got nil")
		}
	})
}
