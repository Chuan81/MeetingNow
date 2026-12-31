package api

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Chuan81/MeetingNow/backend/utils"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/websocket"
)

// Each connection needs at most one pending invalidation.
var subscribers sync.Map // chan struct{} -> struct{}

// PublishChanges runs after the handler so reads and HTTP errors stay quiet.
func PublishChanges() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return
		}
		if c.GetInt("businessCode") != 0 {
			return
		}
		path := c.FullPath() + "/"
		if status := c.Writer.Status(); status < 200 || status >= 300 ||
			!(strings.HasPrefix(path, "/api/bookings/") || strings.HasPrefix(path, "/api/rooms/")) {
			return
		}
		subscribers.Range(func(key, _ any) bool {
			select {
			case key.(chan struct{}) <- struct{}{}:
			default:
			}
			return true
		})
	}
}

// Events authenticates the first text message, keeping credentials out of URLs.
func Events(c *gin.Context) {
	r := c.Request
	// TLS may terminate at the public reverse proxy. Always match host and port.
	scheme := "http://"
	if r.TLS != nil || strings.HasPrefix(r.Header.Get("Origin"), "https://") {
		scheme = "https://"
	}
	if len(r.Header.Values("Origin")) != 1 || !strings.EqualFold(r.Header.Get("Origin"), scheme+r.Host) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	websocket.Handler(func(ws *websocket.Conn) {
		serveEvents(ws, 5*time.Second, 20*time.Second)
	}).ServeHTTP(c.Writer, r)
}

func serveEvents(ws *websocket.Conn, authTimeout, heartbeat time.Duration) {
	ws.MaxPayloadBytes = 4096
	ws.SetDeadline(time.Now().Add(authTimeout))
	var token string
	if websocket.Message.Receive(ws, &token) != nil {
		return
	}
	claims, err := utils.ParseToken(token)
	if err != nil {
		return
	}
	expires := claims.ExpiresAt.Time
	changes := make(chan struct{}, 1)
	subscribers.Store(changes, struct{}{})
	defer subscribers.Delete(changes)

	// Returning from the handler closes the socket and unblocks the reader.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			deadline := time.Now().Add(2 * heartbeat)
			if expires.Before(deadline) {
				deadline = expires
			}
			ws.SetReadDeadline(deadline)
			var reply string
			if websocket.Message.Receive(ws, &reply) != nil || reply != "pong" {
				return
			}
		}
	}()

	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	message := "ready"
	for time.Now().Before(expires) {
		ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if websocket.Message.Send(ws, message) != nil {
			return
		}
		select {
		case <-done:
			return
		case <-ticker.C:
			message = "ping"
		case <-changes:
			message = "refresh"
		}
	}
}
