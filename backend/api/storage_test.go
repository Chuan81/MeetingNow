package api

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A missing migration must not produce a successful empty list, a false
// confirmation, or a response that exposes the underlying database error.
func TestMissingBookingTable(t *testing.T) {
	s := newSuite(t)
	room := s.room("migration", false)
	token := s.token(s.user("host", "employee"))
	if err := s.db.Migrator().RenameTable("bookings", "unavailable_bookings"); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(time.Hour)
	req := BookingReq{Title: "Planning", RoomID: room.ID, StartTime: start, EndTime: start.Add(time.Hour)}
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/bookings/my", nil},
		{"GET", fmt.Sprintf("/api/rooms/%d/bookings", room.ID), nil},
		{"POST", "/api/bookings", req},
		{"PUT", "/api/bookings/1/cancel", nil},
	} {
		result := s.want(500, tc.method, tc.path, token, tc.body)
		if string(result.Data) != "null" || strings.Contains(result.Msg, "bookings") {
			t.Errorf("%s: unexpected response %+v", tc.path, result)
		}
	}
}

func TestPreflight(t *testing.T) {
	router := SetupRouter()
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("OPTIONS", "/api/bookings", nil))
	if w.Code != 204 || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("preflight returned %d, %v", w.Code, w.Header())
	}
}

// Concurrent reads use the same HTTP, JWT and MySQL paths as the room picker.
func BenchmarkRoomAvailability(b *testing.B) {
	s := newSuite(b)
	room := s.room("planning", false)
	token := s.token(s.user("host", "employee"))
	start := time.Now().Add(time.Hour)
	s.want(0, "POST", "/api/bookings", token, BookingReq{Title: "Planning", RoomID: room.ID, StartTime: start, EndTime: start.Add(time.Hour)})
	path := fmt.Sprintf("/api/rooms/%d/bookings", room.ID)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			result := s.do("GET", path, token, nil)
			if result.Code != 0 || result.Status != 200 {
				b.Errorf("unexpected result: %d", result.Code)
				return
			}
		}
	})
}
