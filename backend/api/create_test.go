package api

import (
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
)

const createBookingPath = "/api/bookings"

func TestCreateBookingValidation(t *testing.T) {
	s := newSuite(t)
	token := s.token(s.user("alice", "employee"))
	room := s.room("standard", false)
	now := time.Now().Truncate(time.Second)
	start := now.Add(time.Hour)
	end := start.Add(time.Hour)
	for _, tc := range []struct {
		name string
		body any
	}{
		{"malformed", `{"room_id":`},
		{"missing room", BookingReq{Title: "sync", StartTime: start, EndTime: end}},
		{"blank title", BookingReq{RoomID: room.ID, Title: " \t ", StartTime: start, EndTime: end}},
		{"missing end", BookingReq{RoomID: room.ID, Title: "sync", StartTime: start}},
		{"reversed", BookingReq{RoomID: room.ID, Title: "sync", StartTime: end, EndTime: start}},
		{"same millisecond", BookingReq{RoomID: room.ID, Title: "sync", StartTime: start, EndTime: start.Add(time.Microsecond)}},
		{"past", BookingReq{RoomID: room.ID, Title: "sync", StartTime: now.Add(-time.Hour), EndTime: end}},
		{"too soon", BookingReq{RoomID: room.ID, Title: "sync", StartTime: now.Add(4 * time.Minute), EndTime: end}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := s.do("POST", createBookingPath, token, tc.body); got.Code != 400 {
				t.Fatalf("want 400, got %d (%s)", got.Code, got.Msg)
			}
		})
	}

	req := BookingReq{RoomID: room.ID + 1, Title: "sync", StartTime: start, EndTime: end}
	s.want(404, "POST", createBookingPath, token, req)
	if err := s.db.Model(&room).Update("min_advance_time", 90).Error; err != nil {
		t.Fatal(err)
	}
	req.RoomID = room.ID
	s.want(400, "POST", createBookingPath, token, req)
	if err := s.db.Model(&room).Update("status", "maintenance").Error; err != nil {
		t.Fatal(err)
	}
	req.StartTime, req.EndTime = end, end.Add(time.Hour)
	s.want(409, "POST", createBookingPath, token, req)
	var count int64
	if err := s.db.Model(&models.Booking{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rejected requests created %d bookings", count)
	}
}

func TestCreateBookingRoomPolicy(t *testing.T) {
	s := newSuite(t)
	user := s.user("alice", "employee")
	token := s.token(user)
	other := s.user("bob", "employee")
	start := time.Now().Truncate(time.Second).Add(6 * time.Minute)
	end := start.Add(time.Hour)
	for _, status := range []string{"approved", "pending"} {
		room := s.room(status, status == "pending")
		body := map[string]any{
			"room_id": room.ID, "title": "  例会  ",
			"start_time": start.Add(900 * time.Microsecond), "end_time": end.Add(900 * time.Microsecond),
			"user_id": other.ID, "status": "checked_in",
		}
		got := decode[models.Booking](t, s.want(0, "POST", createBookingPath, token, body))
		if got.ID == 0 || got.UserID != user.ID || got.RoomID != room.ID || got.Status != status ||
			got.Title != "例会" || !got.StartTime.Equal(start) || !got.EndTime.Equal(end) {
			t.Fatalf("unexpected booking for %s room: %+v", status, got)
		}
		s.want(409, "POST", createBookingPath, s.token(other), body)
	}
}

func TestCreateBookingIntervalBoundaries(t *testing.T) {
	s := newSuite(t)
	room := s.room("standard", false)
	owner := s.token(s.user("alice", "employee"))
	other := s.token(s.user("bob", "employee"))
	start := time.Now().Truncate(time.Second).Add(3 * time.Hour)
	end := start.Add(time.Hour)
	post := func(code int, token string, from, to time.Time) {
		t.Helper()
		s.want(code, "POST", createBookingPath, token, BookingReq{
			RoomID: room.ID, Title: "sync", StartTime: from, EndTime: to,
		})
	}
	post(0, owner, start, end)
	post(409, other, start.Add(-time.Hour), start.Add(time.Millisecond))
	post(409, other, end.Add(-time.Millisecond), end.Add(time.Hour))
	post(409, other, start.Add(time.Minute), end.Add(-time.Minute))
	post(409, other, start.Add(-time.Minute), end.Add(time.Minute))
	post(0, other, start.Add(-time.Hour), start)
	post(0, other, end, end.Add(time.Hour))
}

func TestCreateBookingPersonalQuota(t *testing.T) {
	s := newSuite(t)
	token := s.token(s.user("alice", "employee"))
	other := s.token(s.user("bob", "employee"))
	start := time.Now().Truncate(time.Second).Add(time.Hour)
	for _, room := range []models.Room{s.room("standard", false), s.room("review", true)} {
		req := BookingReq{RoomID: room.ID, Title: "sync", StartTime: start, EndTime: start.Add(time.Hour)}
		for i := 0; i < 3; i++ {
			s.want(0, "POST", createBookingPath, token, req)
			req.StartTime = req.EndTime
			req.EndTime = req.EndTime.Add(time.Hour)
		}
		s.want(403, "POST", createBookingPath, token, req)
		s.want(0, "POST", createBookingPath, other, req)
	}
}

func TestCreateBookingWithoutListCleanup(t *testing.T) {
	s := newSuite(t)
	user := s.user("alice", "employee")
	token := s.token(user)
	now := time.Now().Truncate(time.Second)
	// 每间房只有一个名额，同时检查时段占用和个人额度。
	for _, tc := range []struct {
		name, status   string
		start, end     time.Duration
		overlap, later int
	}{
		{"pending timeout", "pending", -40 * time.Minute, time.Hour, 0, 403},
		{"approved timeout", "approved", -40 * time.Minute, time.Hour, 0, 403},
		{"ended", "approved", -20 * time.Minute, -time.Minute, 0, 403},
		{"within window", "approved", -20 * time.Minute, time.Hour, 409, 403},
		{"checked in", "checked_in", -40 * time.Minute, time.Hour, 409, 0},
		{"cancelled", "cancelled", time.Minute, time.Hour, 0, 403},
		{"rejected", "rejected", time.Minute, time.Hour, 0, 403},
	} {
		t.Log(tc.name)
		room := s.room(tc.name, tc.status == "pending")
		if err := s.db.Model(&room).Update("max_active_bookings", 1).Error; err != nil {
			t.Fatal(err)
		}
		old := models.Booking{
			UserID: user.ID, RoomID: room.ID, Title: "old", Status: tc.status,
			StartTime: now.Add(tc.start), EndTime: now.Add(tc.end), CheckedIn: tc.status == "checked_in",
		}
		if err := s.db.Create(&old).Error; err != nil {
			t.Fatal(err)
		}
		req := BookingReq{RoomID: room.ID, Title: "new", StartTime: now.Add(10 * time.Minute), EndTime: now.Add(30 * time.Minute)}
		s.want(tc.overlap, "POST", createBookingPath, token, req)
		req.StartTime, req.EndTime = now.Add(2*time.Hour), now.Add(3*time.Hour)
		s.want(tc.later, "POST", createBookingPath, token, req)
	}
}
