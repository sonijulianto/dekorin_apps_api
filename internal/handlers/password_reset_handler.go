package handlers

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"dekorin_apps_api/internal/config"
	"dekorin_apps_api/internal/models"
	"dekorin_apps_api/internal/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	forgotPasswordOTPLength        = 6
	forgotPasswordOTPTTL           = 5 * time.Minute
	forgotPasswordOTPResendDelay   = 60 * time.Second
	forgotPasswordOTPMaxAttempts   = 5
)

func generateNumericOTP(length int) (string, error) {
	if length <= 0 {
		return "", errors.New("panjang OTP tidak valid")
	}
	var b strings.Builder
	b.Grow(length)
	ten := big.NewInt(10)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", err
		}
		b.WriteByte(byte('0' + n.Int64()))
	}
	return b.String(), nil
}

func isValidOTPFormat(otp string) bool {
	if len(otp) != forgotPasswordOTPLength {
		return false
	}
	for i := 0; i < len(otp); i++ {
		if otp[i] < '0' || otp[i] > '9' {
			return false
		}
	}
	return true
}

func buildForgotPasswordOTPMessage(fullName, otp string) string {
	greeting := "Halo"
	if trimmed := strings.TrimSpace(fullName); trimmed != "" {
		greeting = "Halo " + trimmed
	}
	return fmt.Sprintf(
		"%s,\n\n*Kode OTP Reset Password Dekorin:*\n*%s*\n\nKode ini berlaku selama 5 menit. Demi keamanan akun Anda, jangan bagikan kode ini kepada siapa pun.",
		greeting,
		otp,
	)
}

func verifyActivePasswordResetOTP(db *gorm.DB, cleanPhone, otp string, now time.Time) (*models.PasswordResetOTP, int, string) {
	var record models.PasswordResetOTP
	err := db.Where("phone = ? AND used = ?", cleanPhone, false).
		Order("created_at DESC").
		First(&record).Error
	if err != nil {
		return nil, fiber.StatusBadRequest, "Kode OTP tidak ditemukan atau sudah tidak berlaku. Silakan minta kode baru."
	}

	if now.After(record.ExpiresAt) {
		db.Model(&record).Update("used", true)
		return nil, fiber.StatusBadRequest, "Kode OTP sudah kedaluwarsa. Silakan minta kode OTP baru."
	}

	if record.Attempts >= forgotPasswordOTPMaxAttempts {
		db.Model(&record).Update("used", true)
		return nil, fiber.StatusTooManyRequests, "Terlalu banyak percobaan kode OTP salah. Silakan minta kode OTP baru."
	}

	if err := bcrypt.CompareHashAndPassword([]byte(record.CodeHash), []byte(otp)); err != nil {
		nextAttempts := record.Attempts + 1
		updates := map[string]interface{}{"attempts": nextAttempts}
		if nextAttempts >= forgotPasswordOTPMaxAttempts {
			updates["used"] = true
			db.Model(&record).Updates(updates)
			return nil, fiber.StatusTooManyRequests, "Kode OTP salah dan batas percobaan tercapai. Silakan minta kode OTP baru."
		}
		db.Model(&record).Updates(updates)
		remaining := forgotPasswordOTPMaxAttempts - nextAttempts
		return nil, fiber.StatusBadRequest, fmt.Sprintf("Kode OTP salah. Sisa percobaan: %d kali.", remaining)
	}

	return &record, fiber.StatusOK, ""
}

// RequestForgotPasswordOTP handles POST /api/auth/forgot-password/request-otp
func RequestForgotPasswordOTP(c *fiber.Ctx) error {
	req := new(models.ForgotPasswordRequestOTPRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Format request tidak valid",
		})
	}

	cleanPhone := utils.NormalizePhone(req.Phone)
	if cleanPhone == "" || len(cleanPhone) < 9 || len(cleanPhone) > 15 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Nomor WhatsApp tidak valid (minimal 9 digit)",
		})
	}

	var user models.User
	if err := config.DB.Where("phone = ?", cleanPhone).First(&user).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Nomor WhatsApp tidak terdaftar di Dekorin",
		})
	}

	now := time.Now()
	var latestOTP models.PasswordResetOTP
	if err := config.DB.Where("phone = ? AND used = ?", cleanPhone, false).
		Order("created_at DESC").
		First(&latestOTP).Error; err == nil {
		elapsed := now.Sub(latestOTP.CreatedAt)
		if elapsed < forgotPasswordOTPResendDelay {
			waitSecs := int((forgotPasswordOTPResendDelay - elapsed).Seconds()) + 1
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error":       fmt.Sprintf("Mohon tunggu %d detik sebelum meminta kode OTP baru.", waitSecs),
				"retry_after": waitSecs,
			})
		}
	}

	otpCode, err := generateNumericOTP(forgotPasswordOTPLength)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal membuat kode OTP",
		})
	}

	codeHash, err := bcrypt.GenerateFromPassword([]byte(otpCode), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal mengenkripsi kode OTP",
		})
	}

	newOTP := models.PasswordResetOTP{
		ID:        "otp_" + uuid.New().String()[:12],
		UserID:    user.ID,
		Phone:     cleanPhone,
		CodeHash:  string(codeHash),
		Attempts:  0,
		Used:      false,
		ExpiresAt: now.Add(forgotPasswordOTPTTL),
		CreatedAt: now,
	}

	err = config.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.PasswordResetOTP{}).
			Where("phone = ? AND used = ?", cleanPhone, false).
			Update("used", true).Error; err != nil {
			return err
		}
		return tx.Create(&newOTP).Error
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal menyimpan permintaan OTP",
		})
	}

	waMessage := buildForgotPasswordOTPMessage(user.FullName, otpCode)
	if err := utils.SendWhatsAppMessage(cleanPhone, waMessage); err != nil {
		// Batalkan OTP baru jika pengiriman WA gagal agar user tidak terkena cooldown
		config.DB.Model(&newOTP).Update("used", true)
		log.Printf("⚠️ Gagal kirim OTP WhatsApp ke %s: %v\n", cleanPhone, err)

		if errors.Is(err, utils.ErrWhatsAppNotConfigured) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"error": err.Error(),
			})
		}
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{
			"error": "Gagal mengirim kode OTP ke WhatsApp. Pastikan nomor aktif dan coba lagi.",
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message":    "Kode OTP telah dikirim ke WhatsApp Anda",
		"expires_in": int(forgotPasswordOTPTTL.Seconds()),
		"cooldown":   int(forgotPasswordOTPResendDelay.Seconds()),
	})
}

// VerifyForgotPasswordOTP handles POST /api/auth/forgot-password/verify-otp
func VerifyForgotPasswordOTP(c *fiber.Ctx) error {
	req := new(models.ForgotPasswordVerifyOTPRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Format request tidak valid",
		})
	}

	cleanPhone := utils.NormalizePhone(req.Phone)
	otp := strings.TrimSpace(req.OTP)
	if cleanPhone == "" || len(cleanPhone) < 9 || len(cleanPhone) > 15 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Nomor WhatsApp tidak valid",
		})
	}
	if !isValidOTPFormat(otp) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Kode OTP harus terdiri dari 6 digit angka",
		})
	}

	_, statusCode, errMsg := verifyActivePasswordResetOTP(config.DB, cleanPhone, otp, time.Now())
	if errMsg != "" {
		return c.Status(statusCode).JSON(fiber.Map{
			"error": errMsg,
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Kode OTP valid",
	})
}

// ResetPasswordWithOTP handles POST /api/auth/forgot-password/reset
func ResetPasswordWithOTP(c *fiber.Ctx) error {
	req := new(models.ForgotPasswordResetRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Format request tidak valid",
		})
	}

	cleanPhone := utils.NormalizePhone(req.Phone)
	otp := strings.TrimSpace(req.OTP)
	newPassword := strings.TrimSpace(req.NewPassword)

	if cleanPhone == "" || len(cleanPhone) < 9 || len(cleanPhone) > 15 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Nomor WhatsApp tidak valid",
		})
	}
	if !isValidOTPFormat(otp) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Kode OTP harus terdiri dari 6 digit angka",
		})
	}
	if len(newPassword) < 6 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Password baru minimal 6 karakter",
		})
	}

	now := time.Now()
	record, statusCode, errMsg := verifyActivePasswordResetOTP(config.DB, cleanPhone, otp, now)
	if errMsg != "" {
		return c.Status(statusCode).JSON(fiber.Map{
			"error": errMsg,
		})
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal mengenkripsi password baru",
		})
	}

	err = config.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.PasswordResetOTP{}).
			Where("id = ? AND used = ?", record.ID, false).
			Update("used", true).Error; err != nil {
			return err
		}
		res := tx.Model(&models.User{}).
			Where("id = ?", record.UserID).
			Updates(map[string]interface{}{
				"password":   string(hashed),
				"updated_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("akun pengguna tidak ditemukan")
		}
		return nil
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal mereset password: " + err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"message": "Password berhasil direset. Silakan masuk menggunakan password baru Anda.",
	})
}
