package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/gin-gonic/gin"
)

func TestRepeatWeeksValidation(t *testing.T) {
	start := time.Unix(1800000000, 0)
	for _, tc := range []struct{ weeks, want int }{
		{-1, -1}, {0, 1}, {1, 1}, {2, 2}, {3, 3}, {4, -1},
	} {
		req := BookingReq{RoomID: 1, Title: "例会", StartTime: start, EndTime: start.Add(time.Hour), RepeatWeeks: tc.weeks}
		err := req.validate()
		if tc.want < 0 {
			if problem, ok := err.(bookingError); !ok || problem.code != 400 {
				t.Errorf("repeat_weeks=%d: expected 400, got %v", tc.weeks, err)
			}
		} else if err != nil || req.RepeatWeeks != tc.want {
			t.Errorf("repeat_weeks=%d: got %d, %v", tc.weeks, req.RepeatWeeks, err)
		}
	}
}

func TestRepeatWeeksJSON(t *testing.T) {
	// 无用户上下文，合法请求应通过参数校验并在访问数据库前返回 401。
	for _, tc := range []struct {
		field string
		code  int
	}{
		{"", 401}, {`,"repeat_weeks":0`, 401}, {`,"repeat_weeks":3`, 401},
		{`,"repeat_weeks":4`, 400}, {`,"repeat_weeks":1.5`, 400},
	} {
		body := `{"room_id":1,"title":"例会","start_time":"2031-01-01T09:00:00Z","end_time":"2031-01-01T10:00:00Z"` + tc.field + "}"
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", createBookingPath, strings.NewReader(body))
		CreateBooking(c)
		var result apiResult
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != tc.code {
			t.Errorf("field %q: want %d, got %s", tc.field, tc.code, w.Body.String())
		}
	}
}

func TestWeeklyBookings(t *testing.T) {
	s := newSuite(t)
	user := s.user("alice", "employee")
	token := s.token(user)
	room := s.room("review", true)
	start := time.Now().In(time.FixedZone("UTC+8", 8*3600)).Add(time.Hour).Truncate(time.Millisecond)
	req := BookingReq{RoomID: room.ID, Title: "  例会  ", StartTime: start, EndTime: start.Add(time.Hour), RepeatWeeks: 3}
	first := decode[models.Booking](t, s.want(0, "POST", createBookingPath, token, req))
	var rows []models.Booking
	if err := s.db.Order("start_time").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || first.ID == 0 || first.ID != rows[0].ID || !first.StartTime.Equal(start) {
		t.Fatalf("first=%+v, rows=%+v", first, rows)
	}
	for i, row := range rows {
		want := start.UTC().AddDate(0, 0, 7*i)
		if row.RoomID != room.ID || row.UserID != user.ID || row.Title != "例会" || row.Status != "pending" ||
			!row.StartTime.Equal(want) || !row.EndTime.Equal(want.Add(time.Hour)) {
			t.Errorf("week %d: %+v", i+1, row)
		}
	}
}

func TestWeeklySecondConflictRollback(t *testing.T) {
	s := newSuite(t)
	room := s.room("standard", false)
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	second := start.AddDate(0, 0, 7)
	existing := decode[models.Booking](t, s.want(0, "POST", createBookingPath, s.token(s.user("bob", "employee")), BookingReq{
		RoomID: room.ID, Title: "existing", StartTime: second, EndTime: second.Add(time.Hour),
	}))
	token := s.token(s.user("alice", "employee"))
	req := BookingReq{RoomID: room.ID, Title: "weekly", StartTime: start, EndTime: start.Add(time.Hour), RepeatWeeks: 3}
	s.want(409, "POST", createBookingPath, token, req)
	var rows []models.Booking
	if err := s.db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != existing.ID {
		t.Fatalf("expected only original booking, got %+v", rows)
	}
}

func TestWeeklyPersonalQuota(t *testing.T) {
	s := newSuite(t)
	token := s.token(s.user("alice", "employee"))
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	for _, room := range []models.Room{s.room("standard", false), s.room("review", true)} {
		req := BookingReq{RoomID: room.ID, Title: "sync", StartTime: start, EndTime: start.Add(time.Hour)}
		s.want(0, "POST", createBookingPath, token, req)
		req.StartTime, req.EndTime = req.EndTime, req.EndTime.Add(time.Hour)
		req.RepeatWeeks = 3
		s.want(403, "POST", createBookingPath, token, req)
		req.RepeatWeeks = 2
		s.want(0, "POST", createBookingPath, token, req)
		var count int64
		if err := s.db.Model(&models.Booking{}).Where("room_id = ?", room.ID).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 3 {
			t.Errorf("room %d: got %d bookings, want 3", room.ID, count)
		}
	}
}
