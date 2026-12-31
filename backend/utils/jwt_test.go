package utils

import (
	"github.com/Chuan81/MeetingNow/backend/config"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestTokenValidation(t *testing.T) {
	old := config.AppConfig.JWT
	t.Cleanup(func() { config.AppConfig.JWT = old })
	key := strings.Repeat("k", 32)
	config.AppConfig.JWT = config.JWTConfig{Secret: key, ExpireHours: 1}
	raw, err := GenerateToken(1, "alice", "employee")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken(raw)
	if err != nil || claims.UserID != 1 {
		t.Fatalf("round trip failed: %v", err)
	}
	reject := func(method jwt.SigningMethod, secret string) {
		t.Helper()
		token, err := jwt.NewWithClaims(method, claims).SignedString([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseToken(token); err == nil {
			t.Fatal("accepted invalid JWT")
		}
	}
	reject(jwt.SigningMethodHS512, key)
	reject(jwt.SigningMethodHS256, key+"x")
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	reject(jwt.SigningMethodHS256, key)
	claims.ExpiresAt = nil
	reject(jwt.SigningMethodHS256, key)
	config.AppConfig.JWT.Secret = ""
	if _, err := GenerateToken(1, "alice", "employee"); err == nil {
		t.Fatal("signed without secret")
	}
}
