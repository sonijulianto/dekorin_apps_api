package handlers

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"dekorin_apps_api/internal/models"
)

func TestFormConfigDefaultsAndLockingRule(t *testing.T) {
	defaults := GetDefaultFormFields()
	if len(defaults) == 0 {
		t.Fatal("GetDefaultFormFields() should not be empty")
	}

	cfg := models.CompanyFormConfig{
		CompanyID: "cmp_test",
		BrandID:   "",
		ShowPrice: true,
		Fields:    defaults,
	}

	// 1. Draft agenda pending -> NOT locked
	draft := models.Agenda{
		ID:          "agd_draft",
		ClientName:  "Menunggu Isian Client",
		FormStatus:  "pending",
		IsFormDraft: true,
	}
	locked, missing := IsClientFormComplete(draft, cfg)
	if locked {
		t.Error("Expected draft agenda with pending status to be unlocked")
	}
	if len(missing) == 0 {
		t.Error("Expected missing required fields on empty draft agenda")
	}

	// 2. Filled status, but still missing required event_address -> NOT locked
	partialFilled := models.Agenda{
		ID:            "agd_partial",
		ClientName:    "Rian & Nisa",
		ClientPhone:   "08123456789",
		EventDateTime: time.Now().Add(48 * time.Hour),
		EventAddress:  "",
		FormStatus:    "filled",
		IsFormDraft:   false,
	}
	locked, missing = IsClientFormComplete(partialFilled, cfg)
	if locked {
		t.Error("Expected partially filled agenda (missing required address) to remain unlocked")
	}
	if len(missing) != 1 || !strings.Contains(missing[0], "Alamat") {
		t.Errorf("Expected missing event_address, got: %v", missing)
	}

	// 3. All required fields filled & status filled -> LOCKED (Ringkasan Konfirmasi)
	completeAgenda := models.Agenda{
		ID:            "agd_complete",
		ClientName:    "Rian & Nisa",
		ClientPhone:   "08123456789",
		EventDateTime: time.Now().Add(48 * time.Hour),
		EventAddress:  "Gedung Harmoni Jakarta",
		FormStatus:    "filled",
		IsFormDraft:   false,
	}
	locked, missing = IsClientFormComplete(completeAgenda, cfg)
	if !locked {
		t.Errorf("Expected complete agenda to be locked, missing: %v", missing)
	}

	// 4. Custom required field added by vendor -> UNLOCKED until custom field is answered
	cfgWithCustom := models.CompanyFormConfig{
		CompanyID: "cmp_test",
		ShowPrice: true,
		Fields: append(defaults, models.FormFieldDefinition{
			Key:        "custom_jam_loading",
			Label:      "Jam Akses Loading",
			Type:       "text",
			IsSystem:   false,
			IsActive:   true,
			IsRequired: true,
			SortOrder:  len(defaults) + 1,
		}),
	}
	locked, missing = IsClientFormComplete(completeAgenda, cfgWithCustom)
	if locked {
		t.Error("Expected agenda missing newly required custom field to be unlocked")
	}
	if len(missing) != 1 || missing[0] != "Jam Akses Loading" {
		t.Errorf("Expected missing custom field 'Jam Akses Loading', got %v", missing)
	}

	// Once custom answer is present -> LOCKED again
	completeAgenda.ClientForm = &models.ClientForm{
		CustomAnswers: []models.CustomFormAnswer{
			{Key: "custom_jam_loading", Label: "Jam Akses Loading", Type: "text", Value: "22:00 WIB"},
		},
	}
	locked, missing = IsClientFormComplete(completeAgenda, cfgWithCustom)
	if !locked {
		t.Errorf("Expected agenda with custom answer to be locked, missing: %v", missing)
	}
}

func TestClientFormAndSuperadminTemplatesContainDynamicFormFeatures(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}

	clientFormPath := filepath.Join(wd, "..", "..", "web", "templates", "client_form.html")
	cfBytes, err := os.ReadFile(clientFormPath)
	if err != nil {
		t.Fatalf("client_form.html missing: %v", err)
	}
	cfHTML := string(cfBytes)
	for _, sub := range []string{
		"dynamicClientForm",
		"handleSubmitClientForm",
		"uploadClientImage",
		"Ajukan Perubahan / Tambahan ke Admin (WA)",
		"Data Terkonfirmasi & Terkunci",
	} {
		if !strings.Contains(cfHTML, sub) {
			t.Errorf("client_form.html missing expected substring %q", sub)
		}
	}

	superadminPath := filepath.Join(wd, "..", "..", "web", "templates", "superadmin.html")
	saBytes, err := os.ReadFile(superadminPath)
	if err != nil {
		t.Fatalf("superadmin.html missing: %v", err)
	}
	saHTML := string(saBytes)
	for _, sub := range []string{
		"nav-form-config",
		"viewFormConfig",
		"modalFormField",
		"modalPendingLinks",
		"generateQuickClientLink()",
		"loadFormConfigView()",
		"saveFormConfig()",
		"unlockCurrentAgendaForm()",
	} {
		if !strings.Contains(saHTML, sub) {
			t.Errorf("superadmin.html missing expected substring %q", sub)
		}
	}
}

func TestWebTemplatesJavaScriptSyntax(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed, skipping JS syntax check")
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}

	scriptRe := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	tmplExprRe := regexp.MustCompile(`\{\{\.[^}]+\}\}`)

	for _, name := range []string{"superadmin.html", "client_form.html"} {
		p := filepath.Join(wd, "..", "..", "web", "templates", name)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("Failed to read %s: %v", name, err)
		}
		matches := scriptRe.FindAllStringSubmatch(string(data), -1)
		if len(matches) == 0 {
			t.Errorf("%s expected to have inline <script> block", name)
		}
		for idx, m := range matches {
			cleaned := tmplExprRe.ReplaceAllString(m[1], "null")
			tmpFile, err := os.CreateTemp("", "check_*.js")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			tmpPath := tmpFile.Name()
			_, _ = tmpFile.WriteString(cleaned)
			_ = tmpFile.Close()

			out, err := exec.Command("node", "--check", tmpPath).CombinedOutput()
			_ = os.Remove(tmpPath)
			if err != nil {
				t.Errorf("%s inline script #%d has JS syntax error: %v\n%s", name, idx, err, string(out))
			}
		}
	}
}

func TestEventTypeNormalizationAndPresets(t *testing.T) {
	if got := NormalizeEventType("Ulang Tahun"); got != "birthday" {
		t.Errorf("Expected 'Ulang Tahun' -> 'birthday', got %q", got)
	}
	if got := NormalizeEventType("Engagement"); got != "lamaran" {
		t.Errorf("Expected 'Engagement' -> 'lamaran', got %q", got)
	}
	if got := NormalizeEventType("Umum"); got != "" {
		t.Errorf("Expected 'Umum' -> '', got %q", got)
	}
	if got := SlugifyCustomEventType("Khitanan Anak"); got != "custom_khitanan_anak" {
		t.Errorf("Expected 'custom_khitanan_anak', got %q", got)
	}
	if got := GetEventTypeLabel("custom_khitanan_anak", ""); got != "Khitanan Anak" {
		t.Errorf("Expected 'Khitanan Anak', got %q", got)
	}

	for _, et := range []string{"", "wedding", "lamaran", "birthday", "aqiqah"} {
		fields := GetPresetFormFields(et)
		if len(fields) == 0 {
			t.Errorf("GetPresetFormFields(%q) returned empty", et)
		}
		hasBirthdayAge := false
		hasLamaranSeat := false
		for _, f := range fields {
			if f.Key == "bday_age" {
				hasBirthdayAge = true
			}
			if f.Key == "lamaran_seating" {
				hasLamaranSeat = true
			}
		}
		if et == "birthday" && !hasBirthdayAge {
			t.Errorf("Expected birthday preset to include bday_age")
		}
		if et == "lamaran" && !hasLamaranSeat {
			t.Errorf("Expected lamaran preset to include lamaran_seating")
		}
	}
}

func TestCategorySpecificDefaultFormFields(t *testing.T) {
	// 1. Foto & Video (photo_video), MUA (mua), dan MC (mc) hanya mengaktifkan 6 field default dengan 4 field mandatori yang sama dengan dekorasi
	expectedActiveSimple := map[string]bool{
		"client_name":     true,
		"client_phone":    true,
		"event_date_time": true,
		"event_address":   true,
		"package_id":      true,
		"notes":           true,
	}
	expectedRequired := map[string]bool{
		"client_name":     true,
		"client_phone":    true,
		"event_date_time": true,
		"event_address":   true,
	}

	for _, cat := range []string{"photo_video", "mua", "mc"} {
		fields := GetDefaultFormFieldsForCategory(cat)
		activeCount := 0
		for _, f := range fields {
			if f.IsActive {
				activeCount++
			}
			if f.IsActive != expectedActiveSimple[f.Key] {
				t.Errorf("%s field %q IsActive = %v; want %v", cat, f.Key, f.IsActive, expectedActiveSimple[f.Key])
			}
			if f.IsRequired != expectedRequired[f.Key] {
				t.Errorf("%s field %q IsRequired = %v; want %v", cat, f.Key, f.IsRequired, expectedRequired[f.Key])
			}
		}
		if activeCount != len(expectedActiveSimple) {
			t.Errorf("%s active field count = %d; want %d", cat, activeCount, len(expectedActiveSimple))
		}
	}

	// Preset wedding untuk photo_video tetap tidak mengaktifkan field dekorasi
	fgWedding := GetPresetFormFieldsForCategory("wedding", "photo_video")
	for _, f := range fgWedding {
		if f.Key == "backdrop_title" || f.Key == "model_id" || f.Key == "decoration_theme" || f.Key == "color_preference" {
			if f.IsActive {
				t.Errorf("photo_video wedding preset should keep %q inactive", f.Key)
			}
		}
	}

	// 2. Dekorasi tetap menggunakan default standar (termasuk backdrop_title & model_id aktif)
	decorFields := GetDefaultFormFieldsForCategory("decoration")
	decorActive := map[string]bool{}
	for _, f := range decorFields {
		decorActive[f.Key] = f.IsActive
	}
	if !decorActive["backdrop_title"] || !decorActive["model_id"] {
		t.Errorf("decoration defaults should keep backdrop_title and model_id active")
	}

	// 3. Kategori non-dekorasi lain (mis. WO) menonaktifkan field khusus dekorasi tapi menjaga field umum & mandatori
	woFields := GetDefaultFormFieldsForCategory("wo")
	for _, f := range woFields {
		if (f.Key == "backdrop_title" || f.Key == "model_id" || f.Key == "decoration_theme" || f.Key == "color_preference") && f.IsActive {
			t.Errorf("wo default should keep decoration field %q inactive", f.Key)
		}
		if f.IsRequired != expectedRequired[f.Key] {
			t.Errorf("wo field %q IsRequired = %v; want %v", f.Key, f.IsRequired, expectedRequired[f.Key])
		}
	}
}

func TestFilterPackagesByEventTypeAndBuiltInOrder(t *testing.T) {
	// 1. Pastikan template "Umum" ("") sudah tidak ada di builtInEventTypeOrder
	for _, et := range builtInEventTypeOrder {
		if et == "" {
			t.Fatalf("builtInEventTypeOrder should not include empty ('Umum') event_type")
		}
	}

	// 2. Normalisasi & deduplikasi event_types pada paket
	normList, normJSON := normalizePackageEventTypes([]string{"Lamaran", "engagement", "wedding", "", "umum", "custom_siraman"})
	if len(normList) != 3 || normList[0] != "lamaran" || normList[1] != "wedding" || normList[2] != "custom_siraman" {
		t.Fatalf("Unexpected normalized event types: %v (json=%s)", normList, normJSON)
	}

	// 3. Filter paket sesuai jenis acara (paket tanpa tag = tampil di semua acara)
	allPkgs := []models.Package{
		{ID: "pkg_all", Name: "Paket Umum", EventTypes: []string{}},
		{ID: "pkg_lamaran", Name: "Paket Silver Lamaran", EventTypes: []string{"lamaran", "aqiqah"}},
		{ID: "pkg_wedding", Name: "Full Package Akad", EventTypes: []string{"wedding"}},
	}

	lamaranPkgs := FilterPackagesByEventType(allPkgs, "lamaran")
	if len(lamaranPkgs) != 2 || lamaranPkgs[0].ID != "pkg_all" || lamaranPkgs[1].ID != "pkg_lamaran" {
		t.Fatalf("Expected pkg_all + pkg_lamaran for lamaran, got %+v", lamaranPkgs)
	}

	weddingPkgs := FilterPackagesByEventType(allPkgs, "wedding")
	if len(weddingPkgs) != 2 || weddingPkgs[0].ID != "pkg_all" || weddingPkgs[1].ID != "pkg_wedding" {
		t.Fatalf("Expected pkg_all + pkg_wedding for wedding, got %+v", weddingPkgs)
	}

	bdayPkgs := FilterPackagesByEventType(allPkgs, "birthday")
	if len(bdayPkgs) != 1 || bdayPkgs[0].ID != "pkg_all" {
		t.Fatalf("Expected only pkg_all for birthday, got %+v", bdayPkgs)
	}

	// Jika semua paket bertag dan tidak ada yg cocok -> kosong (0 paket)
	strictPkgs := []models.Package{
		{ID: "pkg_lamaran", Name: "Paket Silver Lamaran", EventTypes: []string{"lamaran"}},
		{ID: "pkg_wedding", Name: "Full Package Akad", EventTypes: []string{"wedding"}},
	}
	aqiqahPkgs := FilterPackagesByEventType(strictPkgs, "aqiqah")
	if len(aqiqahPkgs) != 0 {
		t.Fatalf("Expected 0 packages for aqiqah, got %+v", aqiqahPkgs)
	}
}
