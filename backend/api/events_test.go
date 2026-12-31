package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/config"
	"github.com/Chuan81/MeetingNow/backend/utils"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/websocket"
)

func eventToken(t *testing.T) string {
	t.Helper()
	old := config.AppConfig.JWT
	t.Cleanup(func() { config.AppConfig.JWT = old })
	config.AppConfig.JWT = config.JWTConfig{Secret: strings.Repeat("e", 32), ExpireHours: 1}
	token, err := utils.GenerateToken(1, "employee", "employee")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func dialEvents(t *testing.T, server *httptest.Server) *websocket.Conn {
	t.Helper()
	ws, err := websocket.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/events", "", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	ws.SetDeadline(time.Now().Add(3 * time.Second))
	return ws
}

func expectEvent(t *testing.T, ws *websocket.Conn, want string) {
	t.Helper()
	var got string
	if err := websocket.Message.Receive(ws, &got); err != nil || got != want {
		t.Fatalf("want %q, got %q (%v)", want, got, err)
	}
}

func TestEvents(t *testing.T) {
	token := eventToken(t)
	router := gin.New()
	router.Use(PublishChanges())
	router.GET("/api/events", Events)
	router.PUT("/api/bookings/:id/approve", func(c *gin.Context) { c.String(200, "private") })
	server := httptest.NewServer(router)
	defer server.Close()

	for _, origin := range []string{"", "null", "https://other.example", strings.Replace(server.URL, "http:", "https:", 1), server.URL} {
		req := httptest.NewRequest("GET", server.URL+"/api/events", nil)
		req.Header.Set("Origin", origin)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		want := http.StatusForbidden
		if origin == server.URL || origin == strings.Replace(server.URL, "http:", "https:", 1) {
			want = http.StatusBadRequest
		}
		if res.Code != want {
			t.Errorf("origin %q: status %d", origin, res.Code)
		}
	}

	invalid := dialEvents(t, server)
	if err := websocket.Message.Send(invalid, "bad.jwt"); err != nil {
		t.Fatal(err)
	}
	expectEventClosed(t, invalid)

	clients := []*websocket.Conn{dialEvents(t, server), dialEvents(t, server)}
	for _, ws := range clients {
		if err := websocket.Message.Send(ws, token); err != nil {
			t.Fatal(err)
		}
		expectEvent(t, ws, "ready")
	}
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("PUT", "/api/bookings/7/approve", nil))
	for _, ws := range clients {
		expectEvent(t, ws, "refresh")
		ws.Close()
	}
	deadline := time.Now().Add(time.Second)
	for {
		empty := true
		subscribers.Range(func(_, _ any) bool { empty = false; return false })
		if empty {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("disconnected subscriber retained")
		}
		time.Sleep(time.Millisecond)
	}
}

func expectEventClosed(t *testing.T, ws *websocket.Conn) {
	t.Helper()
	var msg string
	err := websocket.Message.Receive(ws, &msg)
	if err == nil {
		t.Fatalf("unexpected message %q", msg)
	}
	if timeout, ok := err.(interface{ Timeout() bool }); ok && timeout.Timeout() {
		t.Fatal("client timed out waiting for server close")
	}
}

func TestEventsTimeoutAndHeartbeat(t *testing.T) {
	token := eventToken(t)
	server := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		serveEvents(ws, 200*time.Millisecond, 100*time.Millisecond)
	}))
	defer server.Close()
	expectEventClosed(t, dialEvents(t, server))
	ws := dialEvents(t, server)
	if err := websocket.Message.Send(ws, token); err != nil {
		t.Fatal(err)
	}
	expectEvent(t, ws, "ready")
	expectEvent(t, ws, "ping")
	if err := websocket.Message.Send(ws, "pong"); err != nil {
		t.Fatal(err)
	}
	expectEvent(t, ws, "ping")
	if err := websocket.Message.Send(ws, "unexpected"); err != nil {
		t.Fatal(err)
	}
	expectEventClosed(t, ws)
}

func TestPublishChanges(t *testing.T) {
	changes := make(chan struct{}, 1)
	subscribers.Store(changes, struct{}{})
	defer subscribers.Delete(changes)
	router := gin.New()
	router.Use(PublishChanges())
	for _, tc := range []struct {
		method, path string
		status       int
		notify       bool
	}{
		{"POST", "/api/rooms", 201, true},
		{"DELETE", "/api/rooms/2", 204, true},
		{"PATCH", "/api/bookings/2", 200, true},
		{"POST", "/api/bookings", 409, false},
		{"GET", "/api/rooms", 200, false},
		{"PUT", "/api/rooms-extra", 200, false},
		{"POST", "/api/users/login", 200, false},
	} {
		router.Handle(tc.method, tc.path, func(c *gin.Context) { c.Status(tc.status) })
		for i := 0; i < 2; i++ {
			router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, tc.path, nil))
		}
		select {
		case <-changes:
			if !tc.notify {
				t.Errorf("unexpected refresh for %s %s", tc.method, tc.path)
			}
		default:
			if tc.notify {
				t.Errorf("missing refresh for %s %s", tc.method, tc.path)
			}
		}
	}
}
