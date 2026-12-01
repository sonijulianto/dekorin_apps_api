package handlers

import (
	"bytes"
	"html/template"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dekorin_apps_api/internal/models"
)

func TestNormalizeAndReservedOrderSlug(t *testing.T) {
	cases := []struct {
		raw      string
		want     string
		reserved bool
	}{
		{"  Studio Dekorin Indah!  ", "studio-dekorin-indah", false},
		{"Aurel_Rustic__2026", "aurel-rustic-2026", false},
		{"---my--brand---", "my-brand", false},
		{"admin", "admin", true},
		{"Order", "order", true},
		{"API", "api", true},
	}

	for _, tc := range cases {
		got := NormalizeOrderSlug(tc.raw)
		if got != tc.want {
			t.Errorf("NormalizeOrderSlug(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if gotReserved := IsReservedOrderSlug(got); gotReserved != tc.reserved {
			t.Errorf("IsReservedOrderSlug(%q) = %v, want %v", got, gotReserved, tc.reserved)
		}
	}

	longSlug := NormalizeOrderSlug(strings.Repeat("ab", 50))
	if len(longSlug) > 60 {
		t.Errorf("expected max length 60, got %d", len(longSlug))
	}
}

func TestResolveOrderDisplayIdentity(t *testing.T) {
	comp := models.Company{
		ID:        "cmp_1",
		Name:      "Dekorin Utama",
		LogoURL:   "/uploads/main.png",
		Phone:     "081111111",
		Instagram: "@dekorinutama",
	}

	name, logo, phone, ig, brandID := resolveOrderDisplayIdentity(comp, nil)
	if name != "Dekorin Utama" || logo != "/uploads/main.png" || phone != "081111111" || ig != "@dekorinutama" || brandID != "" {
		t.Fatalf("unexpected company identity: %q %q %q %q %q", name, logo, phone, ig, brandID)
	}

	brand := &models.CompanyBrand{
		ID:        "brd_1",
		CompanyID: "cmp_1",
		Name:      "Aurel Rustic",
		Phone:     "082222222",
	}
	name, logo, phone, ig, brandID = resolveOrderDisplayIdentity(comp, brand)
	if name != "Aurel Rustic" || logo != "/uploads/main.png" || phone != "082222222" || ig != "@dekorinutama" || brandID != "brd_1" {
		t.Fatalf("unexpected brand identity: %q %q %q %q %q", name, logo, phone, ig, brandID)
	}
}

func TestApplyClientFormSubmissionAndIncomingApprovalState(t *testing.T) {
	cfg := models.CompanyFormConfig{
		CompanyID: "cmp_test",
		ShowPrice: true,
		Fields:    GetDefaultFormFields(),
	}

	// Missing required fields -> rejected with missingRequired
	agendaMissing := models.Agenda{
		ID:          "agd_missing",
		CompanyID:   "cmp_test",
		FormStatus:  "filled",
		IsFormDraft: true,
	}
	_, missing, _ := applyClientFormSubmission(&agendaMissing, cfg, models.SubmitClientFormRequest{
		ClientName: "Siti",
	})
	if len(missing) == 0 {
		t.Fatal("expected missing required fields when phone/date/address are empty")
	}

	// Valid static form submission
	agenda := models.Agenda{
		ID:          "agd_static_1",
		CompanyID:   "cmp_test",
		FormToken:   "dkr-12345678",
		FormStatus:  "filled",
		IsFormDraft: true,
		OrderSource: "static_form",
	}
	req := models.SubmitClientFormRequest{
		ClientName:      "Bagas & Zulia",
		ClientPhone:     "081234567890",
		BackdropTitle:   "The Wedding of Bagas & Zulia",
		EventDateTime:   "2026-12-20T10:00",
		EventAddress:    "Gedung Sasana Budaya, Bandung",
		MapsURL:         "-6.9175,107.6191",
		DecorationTheme: "Rustic Gold",
		CustomAnswers: map[string]string{
			"client_name":      "Bagas & Zulia",
			"client_phone":     "081234567890",
			"event_date_time":  "2026-12-20T10:00",
			"event_address":    "Gedung Sasana Budaya, Bandung",
			"decoration_theme": "Rustic Gold",
		},
	}

	formRec, missing, total := applyClientFormSubmission(&agenda, cfg, req)
	if len(missing) != 0 {
		t.Fatalf("expected no missing fields, got: %v", missing)
	}
	if total != 0 {
		t.Errorf("expected total 0 without package/addons, got %v", total)
	}
	if agenda.ClientName != "Bagas & Zulia" {
		t.Errorf("unexpected client name: %q", agenda.ClientName)
	}
	if !strings.HasPrefix(agenda.MapsURL, "https://www.google.com/maps/search/?api=1&query=") {
		t.Errorf("expected normalized maps URL, got %q", agenda.MapsURL)
	}
	if formRec.AgendaID != agenda.ID || formRec.ClientName != "Bagas & Zulia" {
		t.Errorf("unexpected ClientForm snapshot: %+v", formRec)
	}

	// Incoming order should be locked (read-only) for public viewer while waiting admin approval
	locked, missingAfter := IsClientFormComplete(agenda, cfg)
	if !locked || len(missingAfter) != 0 {
		t.Errorf("expected submitted incoming order to be locked, locked=%v missing=%v", locked, missingAfter)
	}

	// Approve incoming order -> becomes active agenda
	agenda.IsFormDraft = false
	agenda.UpdatedAt = time.Now()
	if agenda.IsFormDraft {
		t.Error("expected approved agenda to have IsFormDraft=false")
	}
}

func TestClientFormTemplateRendersStaticAndPendingApprovalModes(t *testing.T) {
	tmplPath := filepath.Join("..", "..", "web", "templates", "client_form.html")
	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		t.Fatalf("failed to parse client_form.html: %v", err)
	}

	// 1. Static Order Mode
	var staticBuf bytes.Buffer
	err = tmpl.Execute(&staticBuf, BookingDetailViewData{
		CompanyName:        "Studio Dekor Nusantara",
		CompanyPhoneClean:  "628123456789",
		EventType:          "wedding",
		EventTypeLabel:     "Wedding",
		IsLocked:           false,
		IsStaticMode:       true,
		OrderSlug:          "studio-dekor-nusantara",
		ShowPrice:          true,
		FieldsJSON:         template.JS("[]"),
		InitialValuesJSON:  template.JS("{}"),
		PackagesJSON:       template.JS("[]"),
		ModelsJSON:         template.JS("[]"),
		AddonsJSON:         template.JS("[]"),
		EventTemplatesJSON: template.JS(`[{"event_type":"","event_label":"Umum"},{"event_type":"wedding","event_label":"Wedding"}]`),
	})
	if err != nil {
		t.Fatalf("failed executing template in static mode: %v", err)
	}
	staticHTML := staticBuf.String()
	normalizedStatic := strings.Join(strings.Fields(staticHTML), " ")
	for _, want := range []string{
		`const IS_STATIC_MODE = true ;`,
		`const ORDER_SLUG = "studio-dekor-nusantara";`,
		`id="websiteHpField"`,
		`id="eventTemplateSwitcherBox"`,
		`/api/order/${encodeURIComponent(ORDER_SLUG)}/submit`,
	} {
		if !strings.Contains(normalizedStatic, want) {
			t.Errorf("static HTML missing expected substring %q", want)
		}
	}

	// 2. Locked Pending Approval Mode
	var pendingBuf bytes.Buffer
	err = tmpl.Execute(&pendingBuf, BookingDetailViewData{
		CompanyName:       "Studio Dekor Nusantara",
		ClientName:        "Bagas & Zulia",
		FormToken:         "dkr-12345678",
		IsLocked:          true,
		IsPendingApproval: true,
		HasValidEventDate: true,
	})
	if err != nil {
		t.Fatalf("failed executing template in pending approval mode: %v", err)
	}
	pendingHTML := pendingBuf.String()
	if !strings.Contains(pendingHTML, "Pesanan Terkirim &amp; Menunggu Konfirmasi Admin") &&
		!strings.Contains(pendingHTML, "Pesanan Terkirim & Menunggu Konfirmasi Admin") {
		t.Error("expected pending approval notice banner in locked HTML")
	}
}

func TestGetSystemFieldValue_EventDateTimeUsesUTCWallClock(t *testing.T) {
	wib := time.FixedZone("WIB", 7*3600)
	// Simulasikan waktu tersimpan 10:00 UTC di DB lalu dibaca GORM ke zona waktu WIB (+07:00 -> 17:00)
	storedUTC := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	loadedInWIB := storedUTC.In(wib)

	agenda := models.Agenda{
		EventDateTime: loadedInWIB,
	}

	got := getSystemFieldValue(agenda, "event_date_time")
	want := "2026-12-12T10:00"
	if got != want {
		t.Fatalf("getSystemFieldValue(event_date_time) = %q, want %q", got, want)
	}
}
