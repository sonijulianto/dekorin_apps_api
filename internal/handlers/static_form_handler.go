package handlers

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"
	"time"

	"dekorin_apps_api/internal/config"
	"dekorin_apps_api/internal/middleware"
	"dekorin_apps_api/internal/models"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	nonOrderSlugRe     = regexp.MustCompile(`[^a-z0-9-]+`)
	multiDashRe        = regexp.MustCompile(`-+`)
	reservedOrderSlugs = map[string]bool{
		"api": true, "admin": true, "superadmin": true, "form": true, "order": true,
		"uploads": true, "assets": true, "images": true, "invitation": true,
		"login": true, "kelola": true, "manage": true, "download": true,
		"preview": true, "favicon": true, "health": true, "static": true,
		"kelola-undangan": true, "app": true, "web": true,
	}
)

// StaticFormLinkEntry merepresentasikan satu endpoint form static (Company utama atau Sub-Brand).
type StaticFormLinkEntry struct {
	BrandID           string `json:"brand_id"`
	Name              string `json:"name"`
	LogoURL           string `json:"logo_url"`
	FormSlug          string `json:"form_slug"`
	StaticFormEnabled bool   `json:"static_form_enabled"`
	URL               string `json:"url"`
}

// NormalizeOrderSlug menormalkan slug URL form order agar ramah URL dan konsisten.
func NormalizeOrderSlug(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = strings.ReplaceAll(cleaned, "_", "-")
	cleaned = strings.ReplaceAll(cleaned, " ", "-")
	cleaned = nonOrderSlugRe.ReplaceAllString(cleaned, "")
	cleaned = multiDashRe.ReplaceAllString(cleaned, "-")
	cleaned = strings.Trim(cleaned, "-")
	if len(cleaned) > 60 {
		cleaned = strings.TrimRight(cleaned[:60], "-")
	}
	return cleaned
}

// IsReservedOrderSlug memeriksa apakah slug termasuk path sistem yang dilarang.
func IsReservedOrderSlug(slug string) bool {
	return reservedOrderSlugs[strings.ToLower(strings.TrimSpace(slug))]
}

// IsOrderSlugTaken memeriksa apakah slug sudah dipakai oleh Company atau CompanyBrand lain.
func IsOrderSlugTaken(slug, excludeCompanyID, excludeBrandID string) bool {
	norm := NormalizeOrderSlug(slug)
	if norm == "" {
		return true
	}

	var compCount int64
	compQuery := config.DB.Model(&models.Company{}).Where("LOWER(form_slug) = ?", norm)
	if strings.TrimSpace(excludeCompanyID) != "" {
		compQuery = compQuery.Where("id != ?", excludeCompanyID)
	}
	compQuery.Count(&compCount)
	if compCount > 0 {
		return true
	}

	var brandCount int64
	brandQuery := config.DB.Model(&models.CompanyBrand{}).Where("LOWER(form_slug) = ?", norm)
	if strings.TrimSpace(excludeBrandID) != "" {
		brandQuery = brandQuery.Where("id != ?", excludeBrandID)
	}
	brandQuery.Count(&brandCount)
	return brandCount > 0
}

// GenerateUniqueOrderSlug menghasilkan slug unik dari nama usaha/brand.
func GenerateUniqueOrderSlug(baseName, fallbackPrefix, excludeCompanyID, excludeBrandID string) string {
	base := NormalizeOrderSlug(baseName)
	if len(base) < 3 || IsReservedOrderSlug(base) {
		suffix := strings.ReplaceAll(uuid.New().String()[:6], "-", "")
		if base == "" {
			base = fmt.Sprintf("%s-%s", fallbackPrefix, suffix)
		} else {
			base = fmt.Sprintf("%s-%s", base, suffix)
		}
		base = NormalizeOrderSlug(base)
	}

	candidate := base
	for i := 2; i <= 50; i++ {
		if !IsReservedOrderSlug(candidate) && !IsOrderSlugTaken(candidate, excludeCompanyID, excludeBrandID) {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
		if len(candidate) > 60 {
			candidate = fmt.Sprintf("%s-%d", strings.TrimRight(base[:50], "-"), i)
		}
	}

	return fmt.Sprintf("%s-%s", fallbackPrefix, strings.ReplaceAll(uuid.New().String()[:6], "-", ""))
}

// EnsureCompanyFormSlug memastikan Company memiliki form_slug yang valid dan tersimpan di DB.
func EnsureCompanyFormSlug(company *models.Company) string {
	if company == nil {
		return ""
	}
	current := NormalizeOrderSlug(company.FormSlug)
	if len(current) >= 3 && !IsReservedOrderSlug(current) {
		if current != company.FormSlug {
			company.FormSlug = current
			config.DB.Model(&models.Company{}).Where("id = ?", company.ID).Update("form_slug", current)
		}
		return current
	}

	generated := GenerateUniqueOrderSlug(company.Name, "vendor", company.ID, "")
	company.FormSlug = generated
	config.DB.Model(&models.Company{}).Where("id = ?", company.ID).Update("form_slug", generated)
	return generated
}

// EnsureBrandFormSlug memastikan CompanyBrand memiliki form_slug yang valid dan tersimpan di DB.
func EnsureBrandFormSlug(brand *models.CompanyBrand) string {
	if brand == nil {
		return ""
	}
	current := NormalizeOrderSlug(brand.FormSlug)
	if len(current) >= 3 && !IsReservedOrderSlug(current) {
		if current != brand.FormSlug {
			brand.FormSlug = current
			config.DB.Model(&models.CompanyBrand{}).Where("id = ?", brand.ID).Update("form_slug", current)
		}
		return current
	}

	generated := GenerateUniqueOrderSlug(brand.Name, "brand", "", brand.ID)
	brand.FormSlug = generated
	config.DB.Model(&models.CompanyBrand{}).Where("id = ?", brand.ID).Update("form_slug", generated)
	return generated
}

// ResolveOrderTargetBySlug mencari Company atau Sub-Brand berdasarkan form_slug.
// Mengembalikan (company, brandOrNil, isStaticFormEnabled, found).
func ResolveOrderTargetBySlug(slug string) (models.Company, *models.CompanyBrand, bool, bool) {
	norm := NormalizeOrderSlug(slug)
	if norm == "" || IsReservedOrderSlug(norm) {
		return models.Company{}, nil, false, false
	}

	var company models.Company
	if err := config.DB.Where("LOWER(form_slug) = ?", norm).First(&company).Error; err == nil {
		return company, nil, company.StaticFormEnabled, true
	}

	var brand models.CompanyBrand
	if err := config.DB.Where("LOWER(form_slug) = ?", norm).First(&brand).Error; err == nil {
		if err := config.DB.Where("id = ?", brand.CompanyID).First(&company).Error; err != nil {
			return models.Company{}, nil, false, false
		}
		return company, &brand, brand.StaticFormEnabled, true
	}

	return models.Company{}, nil, false, false
}

func resolveStaticFormBaseURL(c *fiber.Ctx) string {
	host := strings.TrimSpace(c.Hostname())
	if host != "" && !strings.Contains(host, "localhost") && !strings.Contains(host, "127.0.0.1") {
		proto := strings.TrimSpace(c.Get("X-Forwarded-Proto"))
		if proto == "" {
			proto = c.Protocol()
		}
		return fmt.Sprintf("%s://%s", proto, host)
	}
	return "https://dekorin.my.id"
}

func resolveVendorCompanyID(c *fiber.Ctx) string {
	companyID := middleware.GetCompanyID(c)
	userRole, _ := c.Locals("user_role").(string)
	if strings.EqualFold(userRole, "superadmin") {
		if qComp := strings.TrimSpace(c.Query("company_id")); qComp != "" && qComp != "all" {
			companyID = qComp
		}
		if companyID == "" {
			var firstCompany models.Company
			if err := config.DB.First(&firstCompany).Error; err == nil {
				companyID = firstCompany.ID
			}
		}
	}
	return companyID
}

// GetStaticFormLinks menangani GET /api/company/static-form-links
func GetStaticFormLinks(c *fiber.Ctx) error {
	companyID := resolveVendorCompanyID(c)
	if companyID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Company ID tidak ditemukan"})
	}

	var company models.Company
	if err := config.DB.Where("id = ?", companyID).First(&company).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Profil usaha tidak ditemukan"})
	}

	companySlug := EnsureCompanyFormSlug(&company)
	baseURL := resolveStaticFormBaseURL(c)

	var brands []models.CompanyBrand
	config.DB.Where("company_id = ?", companyID).Order("created_at ASC").Find(&brands)

	brandEntries := make([]StaticFormLinkEntry, 0, len(brands))
	for i := range brands {
		bSlug := EnsureBrandFormSlug(&brands[i])
		brandEntries = append(brandEntries, StaticFormLinkEntry{
			BrandID:           brands[i].ID,
			Name:              brands[i].Name,
			LogoURL:           brands[i].LogoURL,
			FormSlug:          bSlug,
			StaticFormEnabled: brands[i].StaticFormEnabled,
			URL:               fmt.Sprintf("%s/order/%s", baseURL, bSlug),
		})
	}

	var incomingCount int64
	config.DB.Model(&models.Agenda{}).
		Where("company_id = ? AND is_form_draft = ? AND LOWER(form_status) = ?", companyID, true, "filled").
		Count(&incomingCount)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Berhasil mengambil daftar link form static",
		"data": fiber.Map{
			"base_url": baseURL,
			"company": StaticFormLinkEntry{
				BrandID:           "",
				Name:              company.Name,
				LogoURL:           company.LogoURL,
				FormSlug:          companySlug,
				StaticFormEnabled: company.StaticFormEnabled,
				URL:               fmt.Sprintf("%s/order/%s", baseURL, companySlug),
			},
			"brands":         brandEntries,
			"incoming_count": incomingCount,
		},
	})
}

// UpdateStaticFormSettings menangani PUT /api/company/static-form-settings
func UpdateStaticFormSettings(c *fiber.Ctx) error {
	companyID := resolveVendorCompanyID(c)
	if companyID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Company ID tidak ditemukan"})
	}

	var req struct {
		BrandID           string `json:"brand_id"`
		FormSlug          string `json:"form_slug"`
		StaticFormEnabled *bool  `json:"static_form_enabled"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Format request tidak valid"})
	}

	brandID := strings.TrimSpace(req.BrandID)
	baseURL := resolveStaticFormBaseURL(c)
	normSlug := NormalizeOrderSlug(req.FormSlug)

	if strings.TrimSpace(req.FormSlug) != "" {
		if len(normSlug) < 3 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Slug link minimal 3 karakter (huruf kecil, angka, atau tanda hubung '-').",
			})
		}
		if IsReservedOrderSlug(normSlug) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Slug tersebut dicadangkan oleh sistem. Gunakan nama slug lain.",
			})
		}
	}

	if brandID == "" {
		var company models.Company
		if err := config.DB.Where("id = ?", companyID).First(&company).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Profil usaha tidak ditemukan"})
		}

		if normSlug != "" {
			if IsOrderSlugTaken(normSlug, company.ID, "") {
				return c.Status(fiber.StatusConflict).JSON(fiber.Map{
					"error": "Slug link sudah digunakan oleh vendor atau sub-brand lain. Silakan pilih slug lain.",
				})
			}
			company.FormSlug = normSlug
		} else {
			EnsureCompanyFormSlug(&company)
		}
		if req.StaticFormEnabled != nil {
			company.StaticFormEnabled = *req.StaticFormEnabled
		}
		company.UpdatedAt = time.Now()
		if err := config.DB.Save(&company).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal menyimpan pengaturan link static"})
		}

		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"message": "Pengaturan link form static berhasil disimpan",
			"data": StaticFormLinkEntry{
				BrandID:           "",
				Name:              company.Name,
				LogoURL:           company.LogoURL,
				FormSlug:          company.FormSlug,
				StaticFormEnabled: company.StaticFormEnabled,
				URL:               fmt.Sprintf("%s/order/%s", baseURL, company.FormSlug),
			},
		})
	}

	var brand models.CompanyBrand
	if err := config.DB.Where("id = ? AND company_id = ?", brandID, companyID).First(&brand).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Sub-brand tidak ditemukan"})
	}

	if normSlug != "" {
		if IsOrderSlugTaken(normSlug, "", brand.ID) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "Slug link sudah digunakan oleh vendor atau sub-brand lain. Silakan pilih slug lain.",
			})
		}
		brand.FormSlug = normSlug
	} else {
		EnsureBrandFormSlug(&brand)
	}
	if req.StaticFormEnabled != nil {
		brand.StaticFormEnabled = *req.StaticFormEnabled
	}
	brand.UpdatedAt = time.Now()
	if err := config.DB.Save(&brand).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal menyimpan pengaturan link static sub-brand"})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Pengaturan link form static sub-brand berhasil disimpan",
		"data": StaticFormLinkEntry{
			BrandID:           brand.ID,
			Name:              brand.Name,
			LogoURL:           brand.LogoURL,
			FormSlug:          brand.FormSlug,
			StaticFormEnabled: brand.StaticFormEnabled,
			URL:               fmt.Sprintf("%s/order/%s", baseURL, brand.FormSlug),
		},
	})
}

// GetIncomingOrders menangani GET /api/agendas/incoming-orders
// Mengambil daftar pesanan yang dikirim client lewat link static dan menunggu konfirmasi admin.
func GetIncomingOrders(c *fiber.Ctx) error {
	companyID := middleware.GetCompanyID(c)
	userRole, _ := c.Locals("user_role").(string)

	query := config.DB.Preload("ClientForm").Model(&models.Agenda{}).
		Where("is_form_draft = ? AND LOWER(form_status) = ?", true, "filled")

	if strings.EqualFold(userRole, "superadmin") {
		if qComp := strings.TrimSpace(c.Query("company_id")); qComp != "" && qComp != "all" {
			query = query.Where("company_id = ?", qComp)
		}
	} else if companyID != "" {
		query = query.Where("company_id = ?", companyID)
	}

	if brandID := strings.TrimSpace(c.Query("brand_id")); brandID != "" {
		query = query.Where("brand_id = ?", brandID)
	}

	var orders []models.Agenda
	if err := query.Order("created_at DESC").Find(&orders).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal memuat daftar pesanan masuk: " + err.Error(),
		})
	}

	for i := range orders {
		if orders[i].BrandID != "" && orders[i].BrandName == "" {
			var brand models.CompanyBrand
			if err := config.DB.Where("id = ?", orders[i].BrandID).First(&brand).Error; err == nil {
				orders[i].BrandName = brand.Name
				orders[i].BrandLogo = brand.LogoURL
				orders[i].BrandPhone = brand.Phone
				orders[i].BrandInstagram = brand.Instagram
			}
		}
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Berhasil mengambil daftar pesanan masuk",
		"data":    orders,
		"count":   len(orders),
	})
}

// ApproveIncomingOrder menangani POST /api/agendas/:id/approve-incoming
// Menerima pesanan masuk dari client ke dalam daftar Agenda aktif.
func ApproveIncomingOrder(c *fiber.Ctx) error {
	id := strings.TrimSpace(c.Params("id"))
	companyID := middleware.GetCompanyID(c)
	userRole, _ := c.Locals("user_role").(string)

	var agenda models.Agenda
	query := config.DB.Preload("ClientForm").Where("id = ?", id)
	if !strings.EqualFold(userRole, "superadmin") && companyID != "" {
		query = query.Where("company_id = ?", companyID)
	}

	if err := query.First(&agenda).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Pesanan masuk tidak ditemukan"})
	}

	agenda.IsFormDraft = false
	if strings.TrimSpace(agenda.Status) == "" || strings.EqualFold(agenda.Status, "cancelled") {
		agenda.Status = "upcoming"
	}
	if !hasValidAgendaDate(agenda.EventDateTime) {
		agenda.EventDateTime = time.Now().Add(24 * time.Hour)
	}
	agenda.UpdatedAt = time.Now()

	if err := config.DB.Save(&agenda).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal menerima pesanan ke agenda"})
	}

	populateAgendaPickListIfEmpty(agenda)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Pesanan berhasil diterima ke Agenda aktif",
		"data":    agenda,
	})
}

func resolveOrderDisplayIdentity(company models.Company, brand *models.CompanyBrand) (name, logo, phone, instagram, brandID string) {
	name = company.Name
	if strings.TrimSpace(name) == "" {
		name = "Dekorin Organizer"
	}
	logo = company.LogoURL
	phone = company.Phone
	instagram = company.Instagram
	if brand != nil {
		brandID = brand.ID
		if strings.TrimSpace(brand.Name) != "" {
			name = brand.Name
		}
		if strings.TrimSpace(brand.LogoURL) != "" {
			logo = brand.LogoURL
		}
		if strings.TrimSpace(brand.Phone) != "" {
			phone = brand.Phone
		}
		if strings.TrimSpace(brand.Instagram) != "" {
			instagram = brand.Instagram
		}
	}
	return
}

func renderStaticFormClosedHTML(c *fiber.Ctx, companyName, phoneClean string) error {
	safeName := html.EscapeString(companyName)
	waSection := ""
	if phoneClean != "" {
		waSection = fmt.Sprintf(
			`<a href="https://wa.me/%s" target="_blank" style="display:inline-flex;align-items:center;gap:8px;margin-top:20px;padding:12px 20px;border-radius:14px;background:linear-gradient(135deg,#C59563,#D4A574);color:#fff;font-weight:700;font-size:13px;text-decoration:none;"><i class="fi fi-brands-whatsapp"></i>Hubungi Admin via WhatsApp</a>`,
			html.EscapeString(phoneClean),
		)
	}
	page := fmt.Sprintf(`<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Formulir Pemesanan Tutup — %s</title>
  <link rel="stylesheet" href="https://cdn-uicons.flaticon.com/2.6.0/uicons-regular-rounded/css/uicons-regular-rounded.css" />
  <link rel="stylesheet" href="https://cdn-uicons.flaticon.com/2.6.0/uicons-brands/css/uicons-brands.css" />
</head>
<body style="margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#F8F6F3;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;padding:20px;color:#2C2C2C;">
  <div style="max-width:420px;width:100%%;background:#fff;border-radius:24px;padding:32px 24px;text-align:center;box-shadow:0 10px 30px rgba(0,0,0,0.06);border:1px solid #EFEAE3;">
    <div style="width:56px;height:56px;border-radius:18px;background:#F9F3EC;color:#C59563;display:inline-flex;align-items:center;justify-content:center;font-size:24px;margin-bottom:16px;">
      <i class="fi fi-rr-lock"></i>
    </div>
    <h1 style="margin:0 0 8px;font-size:18px;font-weight:700;">Formulir Sedang Ditutup</h1>
    <p style="margin:0;font-size:13px;line-height:1.6;color:#64748B;">
      Maaf, tautan formulir pemesanan milik <strong>%s</strong> saat ini sedang dinonaktifkan sementara oleh admin.
    </p>
    %s
  </div>
</body>
</html>`, safeName, safeName, waSection)

	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	return c.Status(fiber.StatusOK).SendString(page)
}

// ShowStaticOrderForm menangani GET /order/:slug dan GET /order/:slug/:event_type
func ShowStaticOrderForm(c *fiber.Ctx) error {
	slug := strings.TrimSpace(c.Params("slug"))
	company, brand, enabled, found := ResolveOrderTargetBySlug(slug)
	if !found {
		return c.Status(fiber.StatusNotFound).SendString("Tautan formulir vendor tidak ditemukan.")
	}

	displayName, displayLogo, displayPhone, displayIG, brandID := resolveOrderDisplayIdentity(company, brand)
	phoneClean := cleanPhoneForWhatsApp(displayPhone)
	if !enabled {
		return renderStaticFormClosedHTML(c, displayName, phoneClean)
	}

	templates := GetEffectiveFormTemplates(company.ID, brandID)

	rawEventType := strings.TrimSpace(c.Params("event_type"))
	if rawEventType == "" {
		rawEventType = strings.TrimSpace(c.Query("event"))
	}
	normEventType, eventTypeLabel := ResolveAgendaEventTypeAndLabel(company.ID, brandID, rawEventType, "")
	if normEventType == "" && len(templates) > 0 {
		normEventType = templates[0].EventType
		eventTypeLabel = templates[0].EventLabel
	}

	formCfg, _ := GetEffectiveFormConfig(company.ID, brandID, normEventType)
	packagesList, modelsList, addonsList := loadFormCatalog(company.ID, brandID, normEventType)

	initialValues := map[string]string{}
	var activeFields []models.FormFieldDefinition
	for _, f := range formCfg.Fields {
		if f.IsActive {
			activeFields = append(activeFields, f)
			initialValues[f.Key] = ""
		}
	}

	fieldsBytes, _ := json.Marshal(activeFields)
	valuesBytes, _ := json.Marshal(initialValues)
	pkgsBytes, _ := json.Marshal(packagesList)
	modsBytes, _ := json.Marshal(modelsList)
	addonsBytes, _ := json.Marshal(addonsList)
	templatesBytes, _ := json.Marshal(templates)

	effectiveSlug := company.FormSlug
	if brand != nil {
		effectiveSlug = brand.FormSlug
	}

	data := BookingDetailViewData{
		CompanyName:        displayName,
		CompanyPhone:       displayPhone,
		CompanyPhoneClean:  phoneClean,
		CompanyAddress:     company.Address,
		CompanyLogo:        displayLogo,
		CompanyInstagram:   displayIG,
		CompanyBankInfo:    company.BankInfo,
		EventType:          normEventType,
		EventTypeLabel:     eventTypeLabel,
		IsLocked:           false,
		IsPendingApproval:  false,
		IsStaticMode:       true,
		OrderSlug:          effectiveSlug,
		ShowPrice:          formCfg.ShowPrice,
		FieldsJSON:         template.JS(fieldsBytes),
		InitialValuesJSON:  template.JS(valuesBytes),
		PackagesJSON:       template.JS(pkgsBytes),
		ModelsJSON:         template.JS(modsBytes),
		AddonsJSON:         template.JS(addonsBytes),
		EventTemplatesJSON: template.JS(templatesBytes),
	}

	tmpl, err := template.ParseFiles("web/templates/client_form.html")
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("Gagal memuat template: " + err.Error())
	}

	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Set("Pragma", "no-cache")
	c.Set("Expires", "0")
	return tmpl.Execute(c.Response().BodyWriter(), data)
}

// UploadStaticOrderMedia menangani POST /api/order/:slug/upload
func UploadStaticOrderMedia(c *fiber.Ctx) error {
	slug := strings.TrimSpace(c.Params("slug"))
	_, _, enabled, found := ResolveOrderTargetBySlug(slug)
	if !found {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Tautan formulir tidak ditemukan"})
	}
	if !enabled {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Formulir pemesanan sedang dinonaktifkan sementara"})
	}

	return handleClientFormImageUpload(c)
}

// SubmitStaticOrderForm menangani POST /api/order/:slug/submit
func SubmitStaticOrderForm(c *fiber.Ctx) error {
	slug := strings.TrimSpace(c.Params("slug"))
	company, brand, enabled, found := ResolveOrderTargetBySlug(slug)
	if !found {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Tautan formulir tidak ditemukan"})
	}
	if !enabled {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "Formulir pemesanan sedang dinonaktifkan sementara oleh admin.",
		})
	}

	var req models.SubmitClientFormRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Format data tidak valid"})
	}

	// Honeypot anti-spam check
	if strings.TrimSpace(req.WebsiteHP) != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Permintaan tidak valid"})
	}

	brandID := ""
	brandName := ""
	brandLogo := ""
	brandPhone := ""
	brandIG := ""
	brandDesc := ""
	if brand != nil {
		brandID = brand.ID
		brandName = brand.Name
		brandLogo = brand.LogoURL
		brandPhone = brand.Phone
		brandIG = brand.Instagram
		brandDesc = brand.Description
	}

	eventType, eventLabel := ResolveAgendaEventTypeAndLabel(company.ID, brandID, req.EventType, "")
	formCfg, _ := GetEffectiveFormConfig(company.ID, brandID, eventType)

	token := fmt.Sprintf("dkr-%s", strings.ReplaceAll(uuid.New().String()[:8], "-", ""))
	agenda := models.Agenda{
		ID:               fmt.Sprintf("agd_%s", uuid.New().String()[:8]),
		CompanyID:        company.ID,
		BrandID:          brandID,
		BrandName:        brandName,
		BrandLogo:        brandLogo,
		BrandPhone:       brandPhone,
		BrandInstagram:   brandIG,
		BrandDescription: brandDesc,
		EventType:        eventType,
		EventLabel:       eventLabel,
		Status:           "upcoming",
		PaymentStatus:    "unpaid",
		FormToken:        token,
		FormStatus:       "filled",
		IsFormDraft:      true,
		OrderSource:      "static_form",
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}

	formRecord, missingRequired, finalTotal := applyClientFormSubmission(&agenda, formCfg, req)
	if len(missingRequired) > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":          fmt.Sprintf("Mohon lengkapi kolom wajib: %s", strings.Join(missingRequired, ", ")),
			"missing_fields": missingRequired,
		})
	}

	if !hasValidAgendaDate(agenda.EventDateTime) {
		agenda.EventDateTime = time.Now().Add(24 * time.Hour)
	}

	err := config.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&agenda).Error; err != nil {
			return err
		}
		if err := tx.Create(&formRecord).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal menyimpan pesanan: " + err.Error(),
		})
	}

	go notifyCompanyAdminsAndPush(
		company.ID,
		"incoming_order",
		"Pesanan Masuk Baru",
		fmt.Sprintf("%s baru saja mengirim form pemesanan.", agenda.ClientName),
		agenda.ID,
		map[string]string{
			"type":      "incoming_order",
			"agenda_id": agenda.ID,
		},
	)

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message":      "Pesanan berhasil dikirim dan menunggu konfirmasi admin!",
		"form_token":   agenda.FormToken,
		"redirect_url": "/form/" + agenda.FormToken,
		"total_price":  finalTotal,
		"locked":       true,
	})
}
