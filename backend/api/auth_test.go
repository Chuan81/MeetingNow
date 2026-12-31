package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/utils"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

func checkAuthError(t *testing.T, r apiResult, msg string) {
	t.Helper()
	if r.Status != 200 || r.Msg == "" || (msg != "" && r.Msg != msg) || string(r.Data) != "null" {
		t.Errorf("unexpected error response: HTTP %d, code %d, msg %q, data %s", r.Status, r.Code, r.Msg, r.Data)
	}
}

func TestRegisterLoginAndMe(t *testing.T) {
	s := newSuite(t)
	const password = "meeting-pass"
	for _, tc := range []struct{ name, role string }{
		{"founder", "admin"},
		{"colleague", "employee"},
	} {
		email := tc.name + "@example.com"
		reg := s.want(0, "POST", "/api/users/register", "", map[string]string{
			"username": tc.name, "password": password, "email": email, "role": "admin",
		})
		var stored models.User
		if err := s.db.Where("username = ?", tc.name).First(&stored).Error; err != nil {
			t.Fatal(err)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(stored.Password), []byte(password)); err != nil {
			t.Fatalf("%s: invalid stored password hash: %v", tc.name, err)
		}

		login := s.want(0, "POST", "/api/users/login", "", LoginReq{Username: tc.name, Password: password})
		session := decode[struct {
			Token string      `json:"token"`
			User  models.User `json:"user"`
		}](t, login)
		me := s.want(0, "GET", "/api/users/me", session.Token, nil)
		for step, r := range map[string]apiResult{"register": reg, "login": login, "me": me} {
			if bytes.Contains(bytes.ToLower(r.Data), []byte(`"password"`)) || bytes.Contains(r.Data, []byte(stored.Password)) {
				t.Errorf("%s leaked a password field or hash", step)
			}
		}
		for step, u := range map[string]models.User{
			"stored": stored, "register": decode[models.User](t, reg),
			"login": session.User, "me": decode[models.User](t, me),
		} {
			if u.ID != stored.ID || u.Username != tc.name || u.Role != tc.role || (step != "login" && u.Email != email) {
				t.Errorf("%s for %s: got id=%d username=%q role=%q email=%q", step, tc.name, u.ID, u.Username, u.Role, u.Email)
			}
		}
		code := 0
		if tc.role == "employee" {
			code = 403
		}
		s.want(code, "GET", "/api/bookings", session.Token, nil)
	}
}

func TestRegistrationAndLoginErrors(t *testing.T) {
	s := newSuite(t)
	const register, login = "/api/users/register", "/api/users/login"
	req := RegisterReq{Username: "alice", Password: "secret", Email: "alice@example.com"}
	s.want(0, "POST", register, "", req)
	for _, dup := range []RegisterReq{
		{Username: req.Username, Password: "another", Email: "other@example.com"},
		{Username: "other", Password: "another", Email: req.Email},
	} {
		checkAuthError(t, s.want(400, "POST", register, "", dup), "用户名或邮箱已被注册")
	}
	for _, body := range []any{
		`{"username":`,
		RegisterReq{Username: "other", Password: "short", Email: "other@example.com"},
		RegisterReq{Username: "other", Password: "secret", Email: "invalid"},
	} {
		checkAuthError(t, s.want(400, "POST", register, "", body), "")
	}
	var count int64
	if err := s.db.Model(&models.User{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("expected only the original account, count=%d err=%v", count, err)
	}
	checkAuthError(t, s.want(400, "POST", login, "", LoginReq{Username: req.Username}), "")
	for _, credentials := range []LoginReq{
		{Username: req.Username, Password: "another"},
		{Username: "unknown", Password: req.Password},
	} {
		checkAuthError(t, s.want(401, "POST", login, "", credentials), "用户名或密码错误")
	}
	s.want(0, "POST", login, "", LoginReq{Username: req.Username, Password: req.Password})
}

func TestAuthMiddlewareAndMissingUser(t *testing.T) {
	s := newSuite(t)
	const me = "/api/users/me"
	checkAuthError(t, s.want(401, "GET", me, "", nil), "Authorization header is required")
	checkAuthError(t, s.want(401, "GET", me, "invalid", nil), "Invalid token")

	u := s.user("former", "employee")
	token := s.token(u)
	// Exercise raw headers without the suite's automatic Bearer prefix.
	for _, header := range []string{token, "Basic " + token} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", me, nil)
		c.Request.Header.Set("Authorization", header)
		AuthMiddleware()(c)
		var resp utils.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || !c.IsAborted() || w.Code != 200 || resp.Code != 401 {
			t.Errorf("malformed authorization header was not rejected: %s", w.Body)
		}
	}
	if err := s.db.Delete(&u).Error; err != nil {
		t.Fatal(err)
	}
	checkAuthError(t, s.want(404, "GET", me, token, nil), "User not found")
}

func TestAdminRouteIsolation(t *testing.T) {
	s := newSuite(t)
	admin := s.token(s.user("manager", "admin"))
	employee := s.token(s.user("staff", "employee"))
	room := s.room("Boardroom", false)
	path := fmt.Sprintf("/api/rooms/%d", room.ID)
	body := RoomReq{Name: "Studio", Capacity: 8}
	for _, route := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/rooms", body},
		{"PUT", path, body},
		{"DELETE", path, nil},
		{"GET", "/api/bookings", nil},
		{"PUT", "/api/bookings/invalid/approve", nil},
	} {
		checkAuthError(t, s.want(401, route.method, route.path, "", route.body), "Authorization header is required")
		checkAuthError(t, s.want(403, route.method, route.path, employee, route.body), "Admin permission required")
	}
	rooms := decode[[]models.Room](t, s.want(0, "GET", "/api/rooms", employee, nil))
	if len(rooms) != 1 || rooms[0].ID != room.ID || rooms[0].Name != room.Name {
		t.Fatalf("denied requests changed rooms: %+v", rooms)
	}
	s.want(0, "GET", "/api/bookings/my", employee, nil)
	s.want(0, "POST", "/api/rooms", admin, body)
}
