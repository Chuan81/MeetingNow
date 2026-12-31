package api

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Chuan81/MeetingNow/backend/config"
	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/repository"
	"github.com/Chuan81/MeetingNow/backend/utils"
	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

type apiSuite struct {
	t      testing.TB
	db     *gorm.DB
	router http.Handler
}

// The app uses package globals. Suites run serially, but requests inside one
// suite may run concurrently against separate connections in the same pool.
func newSuite(t testing.TB) *apiSuite {
	t.Helper()
	raw := os.Getenv("MEETINGNOW_TEST_DSN")
	if raw == "" {
		t.Skip("set MEETINGNOW_TEST_DSN to run MySQL integration tests")
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil || cfg.DBName != "" || cfg.Net != "tcp" || !strings.HasPrefix(cfg.Addr, "127.0.0.1:") {
		t.Fatal("MEETINGNOW_TEST_DSN must target tcp(127.0.0.1:port)/ with no database name")
	}
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("meetingnow_test_%x", nonce)
	if _, err := admin.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE " + name); err != nil {
			t.Error(err)
		}
	})

	oldDB, oldConfig := repository.DB, config.AppConfig
	oldMode, oldWriter := gin.Mode(), gin.DefaultWriter
	t.Cleanup(func() {
		repository.DB, config.AppConfig = oldDB, oldConfig
		gin.SetMode(oldMode)
		gin.DefaultWriter = oldWriter
	})
	cfg.DBName = name
	cfg.ParseTime = true
	config.AppConfig.Database.DSN = cfg.FormatDSN()
	config.AppConfig.JWT = config.JWTConfig{Secret: strings.Repeat("t", 32), ExpireHours: 1}
	repository.InitDB()
	pool, err := repository.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	gin.SetMode(gin.TestMode)
	gin.DefaultWriter = io.Discard
	return &apiSuite{t, repository.DB, SetupRouter()}
}

func (s *apiSuite) user(name, role string) models.User {
	s.t.Helper()
	u := models.User{Username: name, Role: role, Email: name + "@example.test", Password: "disabled"}
	if err := s.db.Create(&u).Error; err != nil {
		s.t.Fatal(err)
	}
	return u
}

func (s *apiSuite) token(u models.User) string {
	s.t.Helper()
	token, err := utils.GenerateToken(u.ID, u.Username, u.Role)
	if err != nil {
		s.t.Fatal(err)
	}
	return token
}

func (s *apiSuite) room(name string, approval bool) models.Room {
	s.t.Helper()
	r := models.Room{Name: name, Capacity: 8, NeedApproval: approval, MinAdvanceTime: 5, MaxActiveBookings: 3}
	if err := s.db.Create(&r).Error; err != nil {
		s.t.Fatal(err)
	}
	return r
}

type apiResult struct {
	Code   int
	Msg    string
	Data   json.RawMessage
	Status int `json:"-"`
}

// Do not call Fatal here: concurrent tests invoke do from worker goroutines.
func (s *apiSuite) do(method, path, token string, body any) apiResult {
	var buf bytes.Buffer
	if str, ok := body.(string); ok {
		buf.WriteString(str)
	} else if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			s.t.Error(err)
			return apiResult{Code: -1}
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	result := apiResult{Code: -1, Status: w.Code}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code < 0 || result.Msg == "" || result.Data == nil {
		s.t.Errorf("%s %s: invalid API envelope (HTTP %d): %v", method, path, w.Code, err)
	}
	return result
}

func (s *apiSuite) want(code int, method, path, token string, body any) apiResult {
	s.t.Helper()
	result := s.do(method, path, token, body)
	if result.Status != http.StatusOK || result.Code != code {
		s.t.Fatalf("%s %s: HTTP %d, got %d (%s), want %d", method, path, result.Status, result.Code, result.Msg, code)
	}
	return result
}

func decode[T any](t testing.TB, result apiResult) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(result.Data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
