package wr

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL string
	AppURL      string // public base URL, no trailing slash; every redirect is built from it
	Port        string

	SentraURL          string
	SentraAPIKey       string // admin token, only for `sentra-setup`
	SentraClientID     string
	SentraClientSecret string

	MigrationsDir string
	StaticDir     string

	SessionHours int
	ReadLimit    int // per token per minute, 0 = off
	WriteLimit   int
	DevLogin     bool // local development only; ignored unless AppURL is localhost

	SMTPHost, SMTPPort, SMTPUser, SMTPPass string
	MailFrom, NotifyEmail                  string
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if n, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return n
	}
	return d
}

func LoadConfig() Config {
	return Config{
		DatabaseURL:        env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/app?sslmode=disable"),
		AppURL:             strings.TrimRight(env("APP_URL", "http://localhost:8080"), "/"),
		Port:               env("PORT", "8080"),
		SentraURL:          strings.TrimRight(os.Getenv("SENTRA_URL"), "/"),
		SentraAPIKey:       os.Getenv("SENTRA_API_KEY"),
		SentraClientID:     env("SENTRA_CLIENT_ID", "wreview"),
		SentraClientSecret: os.Getenv("SENTRA_CLIENT_SECRET"),
		MigrationsDir:      env("MIGRATIONS_DIR", "../db/migrations"),
		StaticDir:          env("STATIC_DIR", "./static"),
		SessionHours:       envInt("SESSION_HOURS", 12),
		ReadLimit:          envInt("RATE_LIMIT_READ_PER_MIN", 600),
		WriteLimit:         envInt("RATE_LIMIT_WRITE_PER_MIN", 120),
		DevLogin:           os.Getenv("DEV_LOGIN") == "1",
		SMTPHost:           os.Getenv("SMTP_HOST"),
		SMTPPort:           env("SMTP_PORT", "587"),
		SMTPUser:           os.Getenv("SMTP_USER"),
		SMTPPass:           os.Getenv("SMTP_PASS"),
		MailFrom:           os.Getenv("MAIL_FROM"),
		NotifyEmail:        os.Getenv("NOTIFY_EMAIL"),
	}
}
