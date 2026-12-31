package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
)

const flowPath = "/api/bookings"

func TestFlowApprovalAndCheckIn(t *testing.T) {
	s := newSuite(t)
	owner := s.token(s.user("owner", "employee"))
	other := s.token(s.user("other", "employee"))
	admin := s.token(s.user("admin", "admin"))
	room := s.room("review", true)
	start := time.Now().Add(15 * time.Minute)
	req := BookingReq{RoomID: room.ID, Title: "review", StartTime: start, EndTime: start.Add(time.Hour)}
	create := func() models.Booking {
		t.Helper()
		b := decode[models.Booking](t, s.want(0, "POST", flowPath, owner, req))
		if b.ID == 0 || b.Status != "pending" || b.CheckedIn {
			t.Fatalf("unexpected new booking: %+v", b)
		}
		return b
	}
	check := func(id uint, status string) {
		t.Helper()
		var b models.Booking
		if err := s.db.First(&b, id).Error; err != nil {
			t.Fatal(err)
		}
		if b.Status != status || b.CheckedIn != (status == "checked_in") {
			t.Fatalf("booking %d: got %s checked_in=%t, want %s", id, b.Status, b.CheckedIn, status)
		}
	}

	b := create()
	path := fmt.Sprintf("%s/%d", flowPath, b.ID)
	approve := ApproveReq{Status: "approved"}
	reject := ApproveReq{Status: "rejected"}
	s.want(403, "PUT", path+"/approve", owner, approve)
	for _, body := range []any{"{", ApproveReq{}, ApproveReq{Status: "cancelled"}} {
		s.want(400, "PUT", path+"/approve", admin, body)
	}
	s.want(400, "PUT", path+"/checkin", owner, nil)
	check(b.ID, "pending")
	s.want(0, "PUT", path+"/approve", admin, reject)
	s.want(400, "PUT", path+"/approve", admin, approve)
	s.want(400, "PUT", path+"/cancel", owner, nil)
	check(b.ID, "rejected")

	// 拒绝、撤销后同一时段应可重新预约。
	for _, approved := range []bool{false, true} {
		b := create()
		path := fmt.Sprintf("%s/%d", flowPath, b.ID)
		if approved {
			s.want(0, "PUT", path+"/approve", admin, approve)
			check(b.ID, "approved")
		}
		s.want(0, "PUT", path+"/cancel", owner, nil)
		s.want(400, "PUT", path+"/cancel", owner, nil)
		s.want(400, "PUT", path+"/approve", admin, approve)
		check(b.ID, "cancelled")
	}

	b = create()
	path = fmt.Sprintf("%s/%d", flowPath, b.ID)
	s.want(0, "PUT", path+"/approve", admin, approve)
	s.want(400, "PUT", path+"/approve", admin, reject)
	s.want(403, "PUT", path+"/cancel", other, nil)
	s.want(403, "PUT", path+"/checkin", other, nil)
	check(b.ID, "approved")
	got := decode[models.Booking](t, s.want(0, "PUT", path+"/checkin", owner, nil))
	if got.ID != b.ID || got.Status != "checked_in" || !got.CheckedIn {
		t.Fatalf("unexpected check-in response: %+v", got)
	}
	s.want(400, "PUT", path+"/checkin", owner, nil)
	s.want(400, "PUT", path+"/cancel", owner, nil)
	check(b.ID, "checked_in")
}

func TestFlowInvalidChanges(t *testing.T) {
	s := newSuite(t)
	u := s.user("owner", "employee")
	token := s.token(u)
	admin := s.token(s.user("admin", "admin"))
	room := s.room("meeting", false)
	now := time.Now()
	for _, tc := range []struct {
		status, action string
		start, end     time.Duration
	}{
		{"approved", "checkin", time.Hour, 2 * time.Hour},
		{"approved", "checkin", -time.Hour, time.Hour},
		{"approved", "cancel", -20 * time.Minute, -10 * time.Minute},
		{"pending", "approve", -time.Hour, time.Hour},
	} {
		b := models.Booking{RoomID: room.ID, UserID: u.ID, Title: tc.action, Status: tc.status,
			StartTime: now.Add(tc.start), EndTime: now.Add(tc.end)}
		if err := s.db.Create(&b).Error; err != nil {
			t.Fatal(err)
		}
		path := fmt.Sprintf("%s/%d/%s", flowPath, b.ID, tc.action)
		if tc.action == "approve" {
			s.want(400, "PUT", path, admin, ApproveReq{Status: "approved"})
		} else {
			s.want(400, "PUT", path, token, nil)
		}
		var stored models.Booking
		if err := s.db.First(&stored, b.ID).Error; err != nil {
			t.Fatal(err)
		}
		if stored.Status != tc.status || stored.CheckedIn {
			t.Fatalf("%s changed booking to %s checked_in=%t", path, stored.Status, stored.CheckedIn)
		}
	}
	for _, id := range []string{"0", "-1", "bad", "18446744073709551616"} {
		s.want(400, "PUT", flowPath+"/"+id+"/cancel", token, nil)
	}
	var last models.Booking
	if err := s.db.Last(&last).Error; err != nil {
		t.Fatal(err)
	}
	s.want(404, "PUT", fmt.Sprintf("%s/%d/checkin", flowPath, last.ID+1), token, nil)
}

func TestFlowBookingLists(t *testing.T) {
	s := newSuite(t)
	owner := s.user("owner", "employee")
	other := s.user("other", "employee")
	admin := s.token(s.user("admin", "admin"))
	token := s.token(owner)
	room := s.room("meeting", true)
	now := time.Now()
	want := make(map[uint]models.Booking)
	add := func(u models.User, status, expected string, start, end int) {
		t.Helper()
		b := models.Booking{RoomID: room.ID, UserID: u.ID, Title: status, Status: status,
			CheckedIn: status == "checked_in", StartTime: now.Add(time.Duration(start) * time.Minute),
			EndTime: now.Add(time.Duration(end) * time.Minute)}
		if err := s.db.Create(&b).Error; err != nil {
			t.Fatal(err)
		}
		b.Status = expected
		b.User = u
		want[b.ID] = b
	}
	add(owner, "pending", "expired", -60, 60)
	add(owner, "approved", "expired", -20, -5)
	add(owner, "checked_in", "completed", -90, -10)
	add(owner, "checked_in", "checked_in", -60, 30)
	add(owner, "approved", "approved", -10, 30)
	add(owner, "pending", "pending", 60, 90)
	add(other, "cancelled", "cancelled", -90, -60)
	add(other, "rejected", "rejected", -90, -60)

	checkList := func(result apiResult, all bool) {
		t.Helper()
		remaining := make(map[uint]models.Booking)
		for id, b := range want {
			if all || b.UserID == owner.ID {
				remaining[id] = b
			}
		}
		for _, b := range decode[[]models.Booking](t, result) {
			w, ok := remaining[b.ID]
			if !ok {
				t.Fatalf("unexpected or duplicate booking %d", b.ID)
			}
			delete(remaining, b.ID)
			if b.UserID != w.UserID || b.Room.ID != room.ID || b.Room.Name != room.Name ||
				b.Status != w.Status || b.CheckedIn != w.CheckedIn {
				t.Errorf("booking %d: got %+v, want user %d room %d status %s checked_in=%t", b.ID, b, w.UserID, room.ID, w.Status, w.CheckedIn)
			}
			if all && (b.User.ID != w.UserID || b.User.Username != w.User.Username) {
				t.Errorf("booking %d: missing or incorrect user", b.ID)
			}
		}
		for id := range remaining {
			t.Errorf("missing booking %d", id)
		}
	}
	s.want(401, "GET", flowPath+"/my", "", nil)
	s.want(403, "GET", flowPath, token, nil)
	checkList(s.want(0, "GET", flowPath+"/my", token, nil), false)

	// 在个人列表维护后插入，确保全部列表也会独立触发维护。
	add(other, "approved", "expired", -60, 60)
	add(other, "checked_in", "completed", -30, -5)
	checkList(s.want(0, "GET", flowPath, admin, nil), true)
}
