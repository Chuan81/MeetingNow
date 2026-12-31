package api

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
)

func TestSchedule(t *testing.T) {
	s := newSuite(t)
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, httptest.NewRequest("GET", "/api/health", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	u := s.user("reader", "employee")
	token := s.token(u)
	s.want(401, "GET", "/api/schedule", "", nil)
	from := time.Now().UTC().Truncate(time.Minute)
	path := func(a, b time.Time) string {
		return "/api/schedule?start=" + url.QueryEscape(a.Format(time.RFC3339)) + "&end=" + url.QueryEscape(b.Format(time.RFC3339))
	}
	for _, p := range []string{"/api/schedule", path(from, from), path(from, from.Add(193*time.Hour))} {
		s.want(400, "GET", p, token, nil)
	}
	room := s.room("west", true)
	s.room("east", false)
	for _, tc := range []struct {
		state      string
		start, end int
	}{
		{"checked_in", -90, -65}, {"checked_in", -15, 10}, {"pending", 20, 30}, {"approved", 40, 60},
		{"completed", -130, -120}, {"cancelled", 10, 15}, {"approved", 60, 90}, {"pending", -70, 30},
	} {
		item := models.Booking{RoomID: room.ID, UserID: u.ID, Title: "confidential", StartTime: from.Add(time.Duration(tc.start) * time.Minute), EndTime: from.Add(time.Duration(tc.end) * time.Minute), Status: tc.state}
		if err := s.db.Create(&item).Error; err != nil {
			t.Fatal(err)
		}
	}
	result := s.want(0, "GET", path(from.Add(-2*time.Hour), from.Add(time.Hour)), token, nil)
	for _, key := range []string{"confidential", "user_id", "title", "username"} {
		if strings.Contains(string(result.Data), key) {
			t.Fatalf("leaked %s", key)
		}
	}
	rooms := decode[[]scheduleRoom](t, result)
	if len(rooms) != 2 || len(rooms[0].Slots) != 4 || rooms[1].Slots == nil || len(rooms[1].Slots) != 0 {
		t.Fatal(string(result.Data))
	}
	for i, state := range []string{"completed", "checked_in", "pending", "approved"} {
		if rooms[0].Slots[i].Status != state {
			t.Fatal(rooms[0].Slots)
		}
	}
	pool, _ := s.db.DB()
	pool.Close()
	w = httptest.NewRecorder()
	s.router.ServeHTTP(w, httptest.NewRequest("GET", "/api/health", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	s.want(500, "GET", path(from, from.Add(time.Hour)), token, nil)
}
