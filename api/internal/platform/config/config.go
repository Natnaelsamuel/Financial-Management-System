package config

import (
	"crypto/rand"
	"errors"
	"net/mail"
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr                string
	DatabaseURL             string
	SelfSignupEnabled       bool
	CompanyApprovalRequired bool
	AuthJWTKey              []byte
	SMTPAddr                string
	SMTPFrom                string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:                os.Getenv("HTTP_ADDR"),
		DatabaseURL:             os.Getenv("DATABASE_URL"),
		SelfSignupEnabled:       true,
		CompanyApprovalRequired: true,
		AuthJWTKey:              []byte(os.Getenv("AUTH_JWT_SECRET")),
		SMTPAddr:                os.Getenv("SMTP_ADDR"),
		SMTPFrom:                os.Getenv("SMTP_FROM"),
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if value := os.Getenv("SELF_SIGNUP_ENABLED"); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, errors.New("SELF_SIGNUP_ENABLED must be a boolean")
		}
		cfg.SelfSignupEnabled = enabled
	}
	if value := os.Getenv("COMPANY_APPROVAL_REQUIRED"); value != "" {
		required, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, errors.New("COMPANY_APPROVAL_REQUIRED must be a boolean")
		}
		cfg.CompanyApprovalRequired = required
	}
	if len(cfg.AuthJWTKey) == 0 {
		cfg.AuthJWTKey = make([]byte, 32)
		_, _ = rand.Read(cfg.AuthJWTKey)
	} else if len(cfg.AuthJWTKey) < 32 {
		return Config{}, errors.New("AUTH_JWT_SECRET must be at least 32 bytes")
	}
	if cfg.SMTPAddr == "" {
		cfg.SMTPAddr = "127.0.0.1:1025"
	}
	if cfg.SMTPFrom == "" {
		cfg.SMTPFrom = "no-reply@example.test"
	}
	address, err := mail.ParseAddress(cfg.SMTPFrom)
	if err != nil || address.Address != cfg.SMTPFrom {
		return Config{}, errors.New("SMTP_FROM must be a plain email address")
	}
	return cfg, nil
}
