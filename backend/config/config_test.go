package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"MEETINGNOW_DATABASE_DSN", "MEETINGNOW_JWT_SECRET", "MEETINGNOW_SERVER_PORT"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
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
