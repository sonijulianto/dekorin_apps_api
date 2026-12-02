package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const defaultFonnteAPIURL = "https://api.fonnte.com/send"

var ErrWhatsAppNotConfigured = errors.New("layanan OTP WhatsApp belum dikonfigurasi pada server")

// SendWhatsAppMessage mengirimkan pesan WhatsApp ke nomor tujuan.
// Disimpan sebagai var agar dapat di-mock saat unit testing.
var SendWhatsAppMessage = sendViaFonnte

// FormatWhatsAppTarget mengubah nomor lokal Indonesia ("08...") menjadi format "628...".
func FormatWhatsAppTarget(phone string) string {
	clean := NormalizePhone(phone)
	if strings.HasPrefix(clean, "0") {
		return "62" + strings.TrimPrefix(clean, "0")
	}
	return clean
}

type fonnteResponse struct {
	Status bool   `json:"status"`
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

func sendViaFonnte(phone string, message string) error {
	token := strings.TrimSpace(os.Getenv("FONNTE_TOKEN"))
	if token == "" {
		return ErrWhatsAppNotConfigured
	}

	apiURL := strings.TrimSpace(os.Getenv("FONNTE_API_URL"))
	if apiURL == "" {
		apiURL = defaultFonnteAPIURL
	}

	target := FormatWhatsAppTarget(phone)
	if target == "" {
		return errors.New("nomor WhatsApp tujuan tidak valid")
	}

	form := url.Values{}
	form.Set("target", target)
	form.Set("message", message)
	form.Set("countryCode", "62")

	req, err := http.NewRequest(http.MethodPost, apiURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("gagal membuat request Fonnte: %w", err)
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("gagal menghubungi gateway WhatsApp: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("gagal membaca respons gateway WhatsApp: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("gateway WhatsApp mengembalikan status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed fonnteResponse
	if err := json.Unmarshal(body, &parsed); err == nil {
		if !parsed.Status {
			reason := strings.TrimSpace(parsed.Reason)
			if reason == "" {
				reason = strings.TrimSpace(parsed.Detail)
			}
			if reason == "" {
				reason = "status=false"
			}
			return fmt.Errorf("pengiriman WhatsApp ditolak Fonnte: %s", reason)
		}
	}

	return nil
}
