package models

import "time"

// PasswordResetOTP menyimpan kode OTP reset password sementara (hash bcrypt).
type PasswordResetOTP struct {
	ID        string    `gorm:"primaryKey;type:varchar(50)" json:"id"`
	UserID    string    `gorm:"type:varchar(50);index;not null" json:"user_id"`
	Phone     string    `gorm:"type:varchar(25);index;not null" json:"phone"`
	CodeHash  string    `gorm:"type:varchar(255);not null" json:"-"`
	Attempts  int       `gorm:"default:0;not null" json:"attempts"`
	Used      bool      `gorm:"default:false;not null" json:"used"`
	ExpiresAt time.Time `gorm:"index;not null" json:"expires_at"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}
