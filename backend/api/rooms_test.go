package api

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
)

func TestRoomCRUD(t *testing.T) {
	s := newSuite(t)
	admin := s.token(s.user("manager", "admin"))
	employee := s.token(s.user("reader", "employee"))
	type roomView struct {
		RoomReq
		ID                uint   `json:"id"`
		Status            string `json:"status"`
		MaxActiveBookings int    `json:"max_active_bookings"`
	}
	list := func() []roomView {
		return decode[[]roomView](t, s.want(0, "GET", "/api/rooms", employee, nil))
	}

	req := RoomReq{Name: "East", Capacity: 8, Location: "2F", Equipment: "Screen", NeedApproval: true, MinAdvanceTime: 4}
	room := decode[roomView](t, s.want(0, "POST", "/api/rooms", admin, req))
	want := req
	want.MinAdvanceTime = 5
	if room.ID == 0 || room.Status != "available" || room.MaxActiveBookings != 3 || room.RoomReq != want {
		t.Fatalf("created room = %+v", room)
	}
	s.want(500, "POST", "/api/rooms", admin, req)

	path := fmt.Sprintf("/api/rooms/%d", room.ID)
	update := RoomReq{Name: "West", Capacity: 12, MinAdvanceTime: 45}
	updated := decode[roomView](t, s.want(0, "PUT", path, admin, update))
	if updated.ID != room.ID || updated.RoomReq != update {
		t.Fatalf("updated room = %+v", updated)
	}
	if got := list(); len(got) != 1 || got[0].ID != room.ID || got[0].RoomReq != update {
		t.Fatalf("rooms after update = %+v", got)
	}

	update.MinAdvanceTime = -1
	s.want(0, "PUT", path, admin, update)
	if got := list(); len(got) != 1 || got[0].MinAdvanceTime != 5 {
		t.Fatalf("rooms after clamping advance time = %+v", got)
	}
	s.want(0, "DELETE", path, admin, nil)
	if got := list(); len(got) != 0 {
		t.Fatalf("rooms after delete = %+v", got)
	}
	s.want(404, "PUT", path, admin, req)
}

func TestRoomBookings(t *testing.T) {
	s := newSuite(t)
	owner := s.user("owner", "employee")
	viewer := s.token(s.user("viewer", "employee"))
	room, other := s.room("East", true), s.room("West", false)
	now := time.Now().Truncate(time.Second)
	book := func(r models.Room, status string, start, end int) models.Booking {
		t.Helper()
		b := models.Booking{
			RoomID: r.ID, UserID: owner.ID, Title: "Private", Status: status, CheckedIn: status == "checked_in",
			StartTime: now.Add(time.Duration(start) * time.Minute), EndTime: now.Add(time.Duration(end) * time.Minute),
		}
		if err := s.db.Create(&b).Error; err != nil {
			t.Fatal(err)
		}
		return b
	}
	pending := book(room, "pending", 60, 90)
	active := book(room, "checked_in", -60, 10)
	recent := book(room, "approved", -10, 20)
	book(other, "pending", 30, 45)
	book(other, "checked_in", -20, 15)
	book(room, "checked_in", -90, -5)
	book(room, "approved", -45, 15)
	book(room, "pending", -45, 15)
	for _, status := range []string{"cancelled", "rejected", "expired", "completed"} {
		book(room, status, 120, 150)
	}

	path := fmt.Sprintf("/api/rooms/%d/bookings", room.ID)
	result := s.want(0, "GET", path, viewer, nil)
	got := decode[[]models.Booking](t, result)
	fields := decode[[]map[string]any](t, result)
	want := []models.Booking{active, recent, pending}
	if len(got) != len(want) {
		t.Fatalf("unexpected slots: %s", result.Data)
	}
	for i, b := range want {
		slot := got[i]
		if len(fields[i]) != 4 || slot.ID != b.ID || slot.Status != b.Status ||
			!slot.StartTime.Equal(b.StartTime) || !slot.EndTime.Equal(b.EndTime) {
			t.Errorf("slot %d = %v, want only id=%d status=%s start=%v end=%v", i, fields[i], b.ID, b.Status, b.StartTime, b.EndTime)
		}
	}
}

func TestRoomDeleteWithBooking(t *testing.T) {
	s := newSuite(t)
	admin := s.user("manager", "admin")
	room := s.room("East", false)
	now := time.Now()
	b := models.Booking{RoomID: room.ID, UserID: admin.ID, Title: "History", Status: "completed",
		StartTime: now.Add(-2 * time.Hour), EndTime: now.Add(-time.Hour)}
	if err := s.db.Create(&b).Error; err != nil {
		t.Fatal(err)
	}
	s.want(500, "DELETE", fmt.Sprintf("/api/rooms/%d", room.ID), s.token(admin), nil)
	if err := s.db.First(&models.Room{}, room.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Where("room_id = ?", room.ID).First(&models.Booking{}, b.ID).Error; err != nil {
		t.Fatal(err)
	}
}

func TestRoomInvalidInput(t *testing.T) {
	s := newSuite(t)
	admin := s.token(s.user("manager", "admin"))
	room := s.room("East", false)
	path := fmt.Sprintf("/api/rooms/%d", room.ID)
	for _, body := range []any{
		"{", RoomReq{Capacity: 1}, RoomReq{Name: strings.Repeat("x", 101), Capacity: 1},
		RoomReq{Name: "West"}, RoomReq{Name: "West", Capacity: -1},
	} {
		s.want(400, "POST", "/api/rooms", admin, body)
		s.want(400, "PUT", path, admin, body)
	}
	const bad = "/api/rooms/abc"
	s.want(400, "GET", bad+"/bookings", admin, nil)
	s.want(400, "PUT", bad, admin, RoomReq{Name: "West", Capacity: 2})
	s.want(400, "DELETE", bad, admin, nil)

	other := s.room("West", false)
	s.want(500, "PUT", path, admin, RoomReq{Name: other.Name, Capacity: 2})
	var saved models.Room
	if err := s.db.First(&saved, room.ID).Error; err != nil || saved.Name != room.Name || saved.Capacity != room.Capacity {
		t.Fatalf("room after failed updates = %+v, err = %v", saved, err)
	}
}

func TestRoomPermissions(t *testing.T) {
	s := newSuite(t)
	employee := s.token(s.user("reader", "employee"))
	room := s.room("East", false)
	path := fmt.Sprintf("/api/rooms/%d", room.ID)
	req := RoomReq{Name: "West", Capacity: 2}
	s.want(401, "GET", "/api/rooms", "", nil)
	s.want(401, "GET", path+"/bookings", "", nil)
	for _, op := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/rooms", req},
		{"PUT", path, req},
		{"DELETE", path, nil},
	} {
		s.want(401, op.method, op.path, "", op.body)
		s.want(403, op.method, op.path, employee, op.body)
	}
	rooms := decode[[]models.Room](t, s.want(0, "GET", "/api/rooms", employee, nil))
	if len(rooms) != 1 || rooms[0].ID != room.ID || rooms[0].Name != room.Name {
		t.Fatalf("rooms after denied writes = %+v", rooms)
	}
}
