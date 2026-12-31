package api

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
	"gorm.io/gorm"
)

// 所有请求就绪后同时放行，按请求下标保留结果，在主协程断言。
func raceBookings(t *testing.T, n, successes, failureCode int, request func(int) apiResult) []int {
	t.Helper()
	results := make([]apiResult, n)
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(n)
	done.Add(n)
	for i := range results {
		go func(i int) {
			defer done.Done()
			ready.Done()
			<-start
			results[i] = request(i)
		}(i)
	}
	ready.Wait()
	close(start)
	done.Wait()

	var winners []int
	for i, r := range results {
		if r.Status != 200 || (r.Code != 0 && r.Code != failureCode) {
			t.Fatalf("request %d: HTTP %d, code %d: %s", i, r.Status, r.Code, r.Msg)
		}
		if r.Code == 0 {
			winners = append(winners, i)
		}
	}
	if len(winners) != successes {
		t.Fatalf("successful requests %v, want %d successes", winners, successes)
	}
	return winners
}

func TestConcurrentBookingSameSlot(t *testing.T) {
	s := newSuite(t)
	room := s.room("contested", false)
	start := time.Now().Add(time.Hour)
	req := BookingReq{RoomID: room.ID, StartTime: start, EndTime: start.Add(time.Hour), Title: "same slot"}
	var users [8]models.User
	var tokens [8]string
	for i := range users {
		users[i] = s.user(fmt.Sprintf("contender%d", i), "employee")
		tokens[i] = s.token(users[i])
	}
	winners := raceBookings(t, len(users), 1, 409, func(i int) apiResult {
		return s.do("POST", "/api/bookings", tokens[i], req)
	})
	var rows []models.Booking
	if err := s.db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].RoomID != room.ID || rows[0].UserID != users[winners[0]].ID || rows[0].Status != "approved" {
		t.Fatalf("expected one approved booking for winner %d, got %+v", winners[0], rows)
	}
}

func TestConcurrentBookingQuota(t *testing.T) {
	s := newSuite(t)
	room := s.room("quota", true)
	user := s.user("organizer", "employee")
	token := s.token(user)
	start := time.Now().Add(time.Hour).Truncate(time.Minute)
	var slots [8]BookingReq
	for i := range slots {
		at := start.Add(time.Duration(i) * time.Hour)
		slots[i] = BookingReq{RoomID: room.ID, StartTime: at, EndTime: at.Add(time.Hour), Title: fmt.Sprintf("slot%d", i)}
	}
	winners := raceBookings(t, len(slots), 3, 403, func(i int) apiResult {
		return s.do("POST", "/api/bookings", token, slots[i])
	})
	var rows []models.Booking
	if err := s.db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(winners) {
		t.Fatalf("stored %d bookings, want %d", len(rows), len(winners))
	}
	want := make(map[string]bool)
	for _, i := range winners {
		want[slots[i].Title] = true
	}
	for _, b := range rows {
		if !want[b.Title] || b.UserID != user.ID || b.RoomID != room.ID || b.Status != "pending" {
			t.Fatalf("unexpected booking %+v, remaining winners %v", b, want)
		}
		delete(want, b.Title)
	}
}

func TestBookingInsertRollback(t *testing.T) {
	s := newSuite(t)
	room := s.room("rollback", false)
	token := s.token(s.user("retry", "employee"))
	start := time.Now().Add(time.Hour)
	req := BookingReq{RoomID: room.ID, StartTime: start, EndTime: start.Add(time.Hour), Title: "retry"}

	// 在 INSERT 成功后、事务提交前注入错误，排除写入前校验失败的情况。
	const hook = "test:fail_after_booking_insert"
	create := s.db.Callback().Create()
	var inserted uint
	err := create.After("gorm:create").Before("gorm:commit_or_rollback_transaction").Register(hook, func(tx *gorm.DB) {
		b, ok := tx.Statement.Dest.(*models.Booking)
		if ok && tx.Error == nil && tx.RowsAffected == 1 {
			inserted = b.ID
			tx.AddError(errors.New("forced failure after insert"))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	result := s.do("POST", "/api/bookings", token, req)
	if err := create.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if result.Status != 200 || result.Code != 500 {
		t.Fatalf("forced failure: HTTP %d, code %d: %s", result.Status, result.Code, result.Msg)
	}
	if inserted == 0 {
		t.Fatal("insert did not reach rollback hook")
	}
	var count int64
	if err := s.db.Model(&models.Booking{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("found %d bookings after rollback", count)
	}
	s.want(0, "POST", "/api/bookings", token, req)
}

func TestConcurrentBookingTransitions(t *testing.T) {
	s := newSuite(t)
	owner := s.token(s.user("owner", "employee"))
	admin := s.token(s.user("reviewer", "admin"))
	for _, tc := range []struct {
		approval bool
		actions  [2]string
		statuses [2]string
	}{
		{true, [2]string{"approve", "approve"}, [2]string{"approved", "rejected"}},
		{false, [2]string{"checkin", "cancel"}, [2]string{"checked_in", "cancelled"}},
	} {
		room := s.room(tc.statuses[0], tc.approval)
		start := time.Now().Add(15 * time.Minute)
		req := BookingReq{RoomID: room.ID, StartTime: start, EndTime: start.Add(time.Hour), Title: "transition"}
		b := decode[models.Booking](t, s.want(0, "POST", "/api/bookings", owner, req))
		winners := raceBookings(t, 2, 1, 400, func(i int) apiResult {
			path := fmt.Sprintf("/api/bookings/%d/%s", b.ID, tc.actions[i])
			if tc.approval {
				return s.do("PUT", path, admin, ApproveReq{Status: tc.statuses[i]})
			}
			return s.do("PUT", path, owner, nil)
		})
		var stored models.Booking
		if err := s.db.First(&stored, b.ID).Error; err != nil {
			t.Fatal(err)
		}
		want := tc.statuses[winners[0]]
		if stored.Status != want || stored.CheckedIn != (want == "checked_in") {
			t.Fatalf("booking %d: winner %s, stored status %s, checked_in=%v", b.ID, want, stored.Status, stored.CheckedIn)
		}
	}
}
