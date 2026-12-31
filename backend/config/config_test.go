package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func configDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"MEETINGNOW_DATABASE_DSN", "MEETINGNOW_JWT_SECRET", "MEETINGNOW_SERVER_PORT"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoadConfig(t *testing.T) {
	dir := configDir(t)
	if _, err := loadConfig(dir); err == nil {
		t.Fatal("accepted missing credentials")
	}
	local := "database:\n  dsn: /local\njwt:\n  secret: " + strings.Repeat("a", 32) + "\n  expire_hours: 2\n"
	if err := os.WriteFile(filepath.Join(dir, "config.local.yaml"), []byte(local), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(dir)
	if err != nil || cfg.Server.Port != 8080 || cfg.JWT.ExpireHours != 2 {
		t.Fatalf("local config failed: %v", err)
	}
	secret := strings.Repeat("b", 32)
	t.Setenv("MEETINGNOW_DATABASE_DSN", "/env")
	t.Setenv("MEETINGNOW_JWT_SECRET", secret)
	t.Setenv("MEETINGNOW_SERVER_PORT", "9000")
	cfg, err = loadConfig(dir)
	if err != nil || cfg.Database.DSN != "/env" || cfg.JWT.Secret != secret || cfg.Server.Port != 9000 {
		t.Fatalf("env overrides failed: %v", err)
	}
	for key, value := range map[string]string{"MEETINGNOW_DATABASE_DSN": "bad", "MEETINGNOW_JWT_SECRET": strings.Repeat("x", 31), "MEETINGNOW_SERVER_PORT": "65536"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, value)
			if _, err := loadConfig(dir); err == nil {
				t.Fatal("accepted invalid setting")
			}
		})
	}
}

func TestConfigFilePrecedence(t *testing.T) {
	first, fallback := configDir(t), t.TempDir()
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	secret := strings.Repeat("s", 32)
	write(first, "config.yaml", "database:\n  dsn: '  /base  '\njwt:\n  secret: "+secret+"\nserver:\n  port: 1\n")
	write(fallback, "config.yaml", "database:\n  dsn: /ignored\n")
	write(fallback, "config.local.yaml", "server:\n  port: 65535\n")
	cfg, err := loadConfig(first, fallback)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.DSN != "/base" || cfg.Server.Port != 65535 || cfg.JWT.Secret != secret || cfg.JWT.ExpireHours != 24 {
		t.Fatalf("unexpected merged config: %+v", cfg)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	dir := configDir(t)
	t.Setenv("MEETINGNOW_DATABASE_DSN", "/test")
	t.Setenv("MEETINGNOW_JWT_SECRET", strings.Repeat("s", 32))
	for _, tc := range []struct{ name, yaml, want string }{
		{"malformed", "jwt: [", "config.local.yaml"},
		{"fractional expiry", "jwt: {expire_hours: 1.5}", "jwt.expire_hours"},
		{"zero expiry", "jwt: {expire_hours: 0}", "jwt.expire_hours"},
		{"zero port", "server: {port: 0}", "MEETINGNOW_SERVER_PORT"},
		{"non-numeric port", "server: {port: abc}", "MEETINGNOW_SERVER_PORT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "config.local.yaml"), []byte(tc.yaml), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadConfig(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestJWTConfigBounds(t *testing.T) {
	const maxHours = int((1<<63 - 1) / time.Hour)
	secret := strings.Repeat("s", 32)
	for _, tc := range []struct {
		secret string
		hours  int
		valid  bool
	}{
		{secret, maxHours, true},
		{secret, maxHours + 1, false},
		{secret, -1, false},
		{" " + secret[1:] + " ", 1, false},
	} {
		cfg := JWTConfig{Secret: tc.secret, ExpireHours: tc.hours}
		if err := cfg.Validate(); (err == nil) != tc.valid {
			t.Errorf("hours=%d, trimmed bytes=%d: valid=%t, got %v", tc.hours, len(strings.TrimSpace(tc.secret)), tc.valid, err)
		}
	}
}
