package utils

import (
	"github.com/Chuan81/MeetingNow/backend/config"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func setupJWT(t testing.TB) string {
	t.Helper()
	old := config.AppConfig.JWT
	t.Cleanup(func() { config.AppConfig.JWT = old })
	key := strings.Repeat("k", 32)
	config.AppConfig.JWT = config.JWTConfig{Secret: key, ExpireHours: 1}
	return key
}

func TestTokenValidation(t *testing.T) {
	key := setupJWT(t)
	earliest := time.Now().Add(time.Hour).Unix()
	raw, err := GenerateToken(1, "alice", "employee")
	if err != nil {
		t.Fatal(err)
	}
	latest := time.Now().Add(time.Hour).Unix()
	claims, err := ParseToken(raw)
	if err != nil || claims == nil || claims.UserID != 1 || claims.Username != "alice" || claims.Role != "employee" {
		t.Fatalf("round trip failed: %v", err)
	}
	if claims.ExpiresAt == nil || claims.ExpiresAt.Unix() < earliest || claims.ExpiresAt.Unix() > latest {
		t.Fatalf("unexpected expiry: %v", claims.ExpiresAt)
	}
	if _, err := ParseToken("malformed"); err == nil {
		t.Fatal("accepted malformed token")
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
	config.AppConfig.JWT.ExpireHours = 0
	if _, err := ParseToken(raw); err == nil {
		t.Fatal("parsed token with invalid expiry configuration")
	}
	config.AppConfig.JWT.ExpireHours = 1
	config.AppConfig.JWT.Secret = ""
	if _, err := GenerateToken(1, "alice", "employee"); err == nil {
		t.Fatal("signed without secret")
	}
}

func TestRequiredIdentityClaims(t *testing.T) {
	key := setupJWT(t)
	for name, claims := range map[string]Claims{
		"missing id":     {Username: "alice", Role: "employee"},
		"blank username": {UserID: 1, Username: " \t", Role: "employee"},
		"blank role":     {UserID: 1, Username: "alice", Role: " \n"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := GenerateToken(claims.UserID, claims.Username, claims.Role); err == nil {
				t.Fatal("signed incomplete identity")
			}
			claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
			raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseToken(raw); err == nil {
				t.Fatal("accepted signed token with incomplete identity")
			}
		})
	}
}

func BenchmarkGenerateToken(b *testing.B) {
	setupJWT(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := GenerateToken(1, "alice", "employee"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseToken(b *testing.B) {
	setupJWT(b)
	raw, err := GenerateToken(1, "alice", "employee")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseToken(raw); err != nil {
			b.Fatal(err)
		}
	}
}
