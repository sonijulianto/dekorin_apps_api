package models

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Package mewakili master data paket dekorasi
type Package struct {
	ID            string                   `gorm:"primaryKey;type:varchar(50)" json:"id"`
	CompanyID     string                   `gorm:"type:varchar(50);index;default:'cmp_default'" json:"company_id"`
	BrandID       string                   `gorm:"type:varchar(50);index;default:''" json:"brand_id"`
	BrandName     string                   `gorm:"type:varchar(150);default:''" json:"brand_name"`
	Name          string                   `gorm:"type:varchar(150);not null" json:"name"`
	ImageURL      string                   `gorm:"type:text" json:"image_url"`
	Description   string                   `gorm:"type:text" json:"description"`
	BasePrice      float64                  `gorm:"type:decimal(15,2);not null;default:0" json:"base_price"`
	SortOrder      int                      `gorm:"type:int;default:0" json:"sort_order"`
	EventTypesJSON string                   `gorm:"type:text;default:'[]'" json:"-"`
	EventTypes     []string                 `gorm:"-" json:"event_types"`
	PackageModels  []PackageDecorationModel `gorm:"foreignKey:PackageID" json:"package_models,omitempty"`
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`
}

// AfterFind otomatis mengurai EventTypesJSON menjadi slice EventTypes
func (p *Package) AfterFind(tx *gorm.DB) error {
	if p.EventTypesJSON != "" {
		_ = json.Unmarshal([]byte(p.EventTypesJSON), &p.EventTypes)
	}
	if p.EventTypes == nil {
		p.EventTypes = []string{}
	}
	return nil
}

// Agenda mewakili item booking/jadwal acara
type Agenda struct {
	ID                   string      `gorm:"primaryKey;type:varchar(50)" json:"id"`
	CompanyID            string      `gorm:"type:varchar(50);index;default:'cmp_default'" json:"company_id"`
	BrandID              string      `gorm:"type:varchar(50);index;default:''" json:"brand_id"`
	BrandName            string      `gorm:"type:varchar(150);default:''" json:"brand_name"`
	BrandLogo            string      `gorm:"type:text" json:"brand_logo"`
	BrandPhone           string      `gorm:"type:varchar(50);default:''" json:"brand_phone"`
	BrandInstagram       string      `gorm:"type:varchar(100);default:''" json:"brand_instagram"`
	BrandDescription     string      `gorm:"type:text" json:"brand_description"`
	EventType            string      `gorm:"type:varchar(50);index;default:''" json:"event_type"`
	EventLabel           string      `gorm:"type:varchar(100);default:''" json:"event_label"`
	ClientName              string      `gorm:"type:varchar(150);not null" json:"client_name"`
	ClientPhone             string      `gorm:"type:varchar(50)" json:"client_phone"`
	BackdropTitle           string      `gorm:"type:varchar(150)" json:"backdrop_title"`
	BackdropPatternURL      string      `gorm:"type:text;default:''" json:"backdrop_pattern_url"`
	BackdropPatternFilename string      `gorm:"type:varchar(255);default:''" json:"backdrop_pattern_filename"`
	BackdropPatternUpdatedBy string     `gorm:"type:varchar(150);default:''" json:"backdrop_pattern_updated_by"`
	EventDateTime           time.Time   `json:"event_date_time"`
	EventAddress         string      `gorm:"type:text;default:''" json:"event_address"`
	MapsURL              string      `gorm:"type:text" json:"maps_url"`
	PackageID            string      `gorm:"type:varchar(50)" json:"package_id"`
	PackageName          string      `gorm:"type:varchar(150)" json:"package_name"`
	PackagePrice         float64     `gorm:"type:decimal(15,2);default:0" json:"package_price"`
	ModelID              string      `gorm:"type:varchar(50)" json:"model_id"`
	ModelName            string      `gorm:"type:varchar(150)" json:"model_name"`
	ModelWidth           string      `gorm:"type:varchar(50)" json:"model_width"`
	ModelImageURL        string      `gorm:"type:text" json:"model_image_url"`
	ModelAdditionalPrice float64     `gorm:"type:decimal(15,2);default:0" json:"model_additional_price"`
	DiscountType         string      `gorm:"type:varchar(20);default:'amount'" json:"discount_type"` // amount, percent
	DiscountValue        float64     `gorm:"type:decimal(15,2);default:0" json:"discount_value"`
	TransportFee         float64     `gorm:"type:decimal(15,2);default:0" json:"transport_fee"`
	Status               string      `gorm:"type:varchar(50);default:'upcoming'" json:"status"` // upcoming, completed, cancelled
	PaymentStatus        string      `gorm:"type:varchar(50);default:'unpaid'" json:"payment_status"` // unpaid, dp, paid
	FormToken            string      `gorm:"type:varchar(50);uniqueIndex" json:"form_token"`
	FormStatus           string      `gorm:"type:varchar(50);default:'pending'" json:"form_status"` // pending, filled
	IsFormDraft          bool        `gorm:"default:false;index" json:"is_form_draft"`
	OrderSource          string      `gorm:"type:varchar(30);default:'manual';index" json:"order_source"`
	DpAmount             float64     `gorm:"type:decimal(15,2);default:0" json:"dp_amount"`
	WeddingPlanID        string      `gorm:"type:varchar(50);index;default:''" json:"wedding_plan_id"`
	Notes                string           `gorm:"type:text" json:"notes"`
	ClientForm           *ClientForm      `gorm:"foreignKey:AgendaID" json:"client_form,omitempty"`
	AgendaProperties     []AgendaProperty `gorm:"foreignKey:AgendaID" json:"agenda_properties,omitempty"`
	Payments             []AgendaPayment  `gorm:"foreignKey:AgendaID" json:"payments,omitempty"`
	AcceptedPartnerCost  float64          `gorm:"-" json:"accepted_partner_cost"`
	PendingPartnerCost   float64          `gorm:"-" json:"pending_partner_cost"`
	CreatedAt            time.Time        `json:"created_at"`
	UpdatedAt            time.Time        `json:"updated_at"`
}

// AgendaPayment mewakili riwayat pembayaran / termin DP pada sebuah agenda.
type AgendaPayment struct {
	ID            string    `gorm:"primaryKey;type:varchar(50)" json:"id"`
	CompanyID     string    `gorm:"type:varchar(50);index;default:'cmp_default'" json:"company_id"`
	AgendaID      string    `gorm:"type:varchar(50);index;not null" json:"agenda_id"`
	Amount        float64   `gorm:"type:decimal(15,2);not null;default:0" json:"amount"`
	PaidAt        time.Time `gorm:"index" json:"paid_at"`
	PaymentMethod string    `gorm:"type:varchar(100);default:''" json:"payment_method"`
	Note          string    `gorm:"type:text;default:''" json:"note"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// HasPackage bernilai true jika agenda memilih paket atau memiliki harga paket > 0
func (a *Agenda) HasPackage() bool {
	return strings.TrimSpace(a.PackageID) != "" || a.PackagePrice > 0
}

// IsStandaloneModel bernilai true jika agenda tidak memilih paket tetapi memilih model dekorasi
func (a *Agenda) IsStandaloneModel() bool {
	return !a.HasPackage() && (strings.TrimSpace(a.ModelID) != "" || strings.TrimSpace(a.ModelName) != "")
}

// NormalizeDiscountType memastikan tipe diskon hanya bernilai "percent" atau "amount".
func NormalizeDiscountType(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "percent") {
		return "percent"
	}
	return "amount"
}

// ParseAddonsTotalFromNotes mem-parsing total harga item tambahan dari field notes
// dengan format tag "[Item Tambahan / Addon]:" agar konsisten dengan aplikasi Flutter.
func ParseAddonsTotalFromNotes(rawNotes string) float64 {
	const addonTag = "[Item Tambahan / Addon]:"
	idx := strings.Index(rawNotes, addonTag)
	if idx < 0 {
		return 0
	}
	afterTag := strings.TrimSpace(rawNotes[idx+len(addonTag):])
	if afterTag == "" {
		return 0
	}

	var total float64
	for _, line := range strings.Split(afterTag, "\n") {
		openIdx := strings.Index(line, "(")
		closeIdx := strings.LastIndex(line, ")")
		if openIdx < 0 || closeIdx <= openIdx {
			continue
		}
		pStr := line[openIdx+1 : closeIdx]
		if eqIdx := strings.Index(pStr, "="); eqIdx >= 0 {
			pStr = pStr[eqIdx+1:]
		}
		var digits strings.Builder
		for _, r := range pStr {
			if r >= '0' && r <= '9' {
				digits.WriteRune(r)
			}
		}
		if digits.Len() == 0 {
			continue
		}
		if val, err := strconv.ParseFloat(digits.String(), 64); err == nil {
			total += val
		}
	}
	return total
}

// EffectivePackagePrice mengembalikan harga paket efektif (prioritas PackagePrice, fallback ClientForm.PackagePrice).
func (a *Agenda) EffectivePackagePrice() float64 {
	if a.PackagePrice > 0 {
		return a.PackagePrice
	}
	if a.ClientForm != nil && a.ClientForm.PackagePrice > 0 {
		return a.ClientForm.PackagePrice
	}
	return 0
}

// EffectiveAddonsPrice mengembalikan total harga add-on efektif (prioritas ClientForm.AddonsPrice, fallback parsing Notes).
func (a *Agenda) EffectiveAddonsPrice() float64 {
	if a.ClientForm != nil && a.ClientForm.AddonsPrice > 0 {
		return a.ClientForm.AddonsPrice
	}
	return ParseAddonsTotalFromNotes(a.Notes)
}

// CalculateDecorSubtotal menghitung subtotal item dekorasi sebelum diskon dan tanpa ongkos transport.
func (a *Agenda) CalculateDecorSubtotal() float64 {
	pkgPrice := a.EffectivePackagePrice()
	addonsPrice := a.EffectiveAddonsPrice()

	// Fallback untuk data ClientForm lama yang hanya mengisi TotalPrice tanpa PackagePrice/AddonsPrice
	if pkgPrice == 0 && addonsPrice == 0 && a.ClientForm != nil && a.ClientForm.TotalPrice > 0 {
		subtotal := a.ModelAdditionalPrice + a.ClientForm.TotalPrice
		if subtotal < 0 {
			return 0
		}
		return subtotal
	}

	subtotal := pkgPrice + a.ModelAdditionalPrice + addonsPrice
	if subtotal < 0 {
		return 0
	}
	return subtotal
}

// CalculateDiscountAmountForSubtotal menghitung nominal potongan diskon terhadap subtotal dekorasi saja.
// Transport sengaja dipisahkan agar tidak ikut terpotong diskon persen maupun nominal.
func CalculateDiscountAmountForSubtotal(subtotal float64, discountType string, discountValue float64) float64 {
	if subtotal <= 0 || discountValue <= 0 {
		return 0
	}
	if NormalizeDiscountType(discountType) == "percent" {
		pct := discountValue
		if pct > 100 {
			pct = 100
		}
		return math.Round(subtotal * pct / 100.0)
	}
	if discountValue > subtotal {
		return subtotal
	}
	return discountValue
}

// CalculateDiscountAmount menghitung nominal potongan diskon agenda terhadap subtotal dekorasi.
func (a *Agenda) CalculateDiscountAmount() float64 {
	return CalculateDiscountAmountForSubtotal(a.CalculateDecorSubtotal(), a.DiscountType, a.DiscountValue)
}

// CalculateTotalBiaya menghitung total biaya keseluruhan agenda: (paket + model + addon - diskon) + transport
func (a *Agenda) CalculateTotalBiaya() float64 {
	subtotal := a.CalculateDecorSubtotal()
	discount := CalculateDiscountAmountForSubtotal(subtotal, a.DiscountType, a.DiscountValue)
	netDecor := subtotal - discount
	if netDecor < 0 {
		netDecor = 0
	}
	return netDecor + a.TransportFee
}

// CreateAgendaRequest adalah payload untuk membuat agenda baru
type CreateAgendaRequest struct {
	BrandID              string  `json:"brand_id"`
	EventType            string  `json:"event_type"`
	EventLabel           string  `json:"event_label"`
	ClientName           string  `json:"client_name"`
	ClientPhone          string  `json:"client_phone"`
	BackdropTitle        string  `json:"backdrop_title"`
	EventDateTime        string  `json:"event_date_time"` // Format ISO8601 atau "2006-01-02 15:04"
	EventAddress         string  `json:"event_address"`
	MapsURL              string  `json:"maps_url"`
	PackageID            string  `json:"package_id"`
	PackagePrice         float64 `json:"package_price"`
	ModelID              string  `json:"model_id"`
	ModelName            string  `json:"model_name"`
	ModelWidth           string  `json:"model_width"`
	ModelImageURL        string  `json:"model_image_url"`
	ModelAdditionalPrice float64               `json:"model_additional_price"`
	DiscountType         string                `json:"discount_type"`
	DiscountValue        float64               `json:"discount_value"`
	TransportFee         float64               `json:"transport_fee"`
	DpAmount             float64               `json:"dp_amount"`
	PaymentStatus        string                `json:"payment_status"`
	Notes                string                `json:"notes"`
	AgendaProperties     []AgendaPropertyInput `json:"agenda_properties,omitempty"`
}

// UpdateDpRequest adalah payload untuk input/update pembayaran DP
type UpdateDpRequest struct {
	DpAmount float64 `json:"dp_amount"`
}

// CreateAgendaPaymentRequest adalah payload untuk menambah riwayat pembayaran / termin DP baru
type CreateAgendaPaymentRequest struct {
	Amount        float64 `json:"amount"`
	PaidAt        string  `json:"paid_at"`
	PaymentMethod string  `json:"payment_method"`
	Note          string  `json:"note"`
}

// UpdateTransportRequest adalah payload untuk input/update uang transport
type UpdateTransportRequest struct {
	TransportFee float64 `json:"transport_fee"`
}

// UpdatePaymentStatusRequest adalah payload untuk mengubah status pembayaran
type UpdatePaymentStatusRequest struct {
	PaymentStatus string `json:"payment_status"` // unpaid, dp, paid
}

// UpdateEventStatusRequest adalah payload untuk mengubah status acara
type UpdateEventStatusRequest struct {
	Status string `json:"status"` // upcoming, completed, cancelled
}

// ReorderPackagesRequest adalah payload untuk update urutan paket
type ReorderPackagesRequest struct {
	PackageIDs []string `json:"package_ids"`
}

// UpdatePackageRequest adalah payload untuk mengubah paket dekorasi dan harga paket
type UpdatePackageRequest struct {
	PackageID            string  `json:"package_id"`
	PackageName          string  `json:"package_name"`
	PackagePrice         float64 `json:"package_price"`
	ModelID              string  `json:"model_id"`
	ModelName            string  `json:"model_name"`
	ModelWidth           string  `json:"model_width"`
	ModelImageURL        string  `json:"model_image_url"`
	ModelAdditionalPrice float64 `json:"model_additional_price"`
}

// UpdateModelRequest adalah payload untuk mengubah model dekorasi agenda
type UpdateModelRequest struct {
	ModelID              string  `json:"model_id"`
	ModelName            string  `json:"model_name"`
	ModelWidth           string  `json:"model_width"`
	ModelImageURL        string  `json:"model_image_url"`
	ModelAdditionalPrice float64 `json:"model_additional_price"`
}

// UpdateNotesRequest adalah payload untuk mengubah catatan / request tambahan agenda
type UpdateNotesRequest struct {
	Notes string `json:"notes"`
}

// UpdateAgendaBrandRequest adalah payload untuk mengubah brand yang terhubung dengan agenda
type UpdateAgendaBrandRequest struct {
	BrandID string `json:"brand_id"`
}

// UpdateAgendaScheduleRequest adalah payload untuk mengubah jadwal agenda (tanggal & waktu)
type UpdateAgendaScheduleRequest struct {
	EventDateTime string `json:"event_date_time"`
}

// UpdateAgendaLocationRequest adalah payload untuk mengubah alamat dan tautan Google Maps agenda
type UpdateAgendaLocationRequest struct {
	EventAddress string `json:"event_address"`
	MapsURL      string `json:"maps_url"`
}

// UpdateAgendaRequest adalah payload untuk memperbarui data agenda secara lengkap
type UpdateAgendaRequest struct {
	BrandID              *string  `json:"brand_id"`
	EventType            *string  `json:"event_type"`
	EventLabel           *string  `json:"event_label"`
	ClientName           string   `json:"client_name"`
	ClientPhone          string   `json:"client_phone"`
	BackdropTitle        string   `json:"backdrop_title"`
	EventDateTime        string   `json:"event_date_time"`
	EventAddress         string   `json:"event_address"`
	MapsURL              string   `json:"maps_url"`
	PackageID            *string  `json:"package_id"`
	PackageName          *string  `json:"package_name"`
	PackagePrice         *float64 `json:"package_price"`
	ModelID              *string  `json:"model_id"`
	ModelName            *string  `json:"model_name"`
	ModelWidth           *string  `json:"model_width"`
	ModelImageURL        *string  `json:"model_image_url"`
	ModelAdditionalPrice *float64 `json:"model_additional_price"`
	DiscountType         *string  `json:"discount_type"`
	DiscountValue        *float64 `json:"discount_value"`
	TransportFee         *float64 `json:"transport_fee"`
	DpAmount             *float64 `json:"dp_amount"`
	PaymentStatus        string   `json:"payment_status"`
	Status               string   `json:"status"`
	Notes                *string  `json:"notes"`
}




