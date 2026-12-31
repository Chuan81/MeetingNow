package api

import (
	"testing"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
)

func TestBookingTransitions(t *testing.T) {
	now := time.Unix(1800000000, 0)
	allowed := map[string]map[string]bool{
		"pending":  {"approved": true, "rejected": true, "cancelled": true},
		"approved": {"checked_in": true, "cancelled": true},
	}
	for _, from := range []string{"pending", "approved", "checked_in", "expired", "cancelled", "completed", "rejected"} {
		b := models.Booking{Status: from, StartTime: now, EndTime: now.Add(time.Hour)}
		for _, to := range []string{"approved", "rejected", "cancelled", "checked_in", "pending"} {
			if got := validateTransition(b, to, now) == nil; got != allowed[from][to] {
				t.Errorf("%s -> %s: allowed=%v", from, to, got)
			}
		}
	}
}

func TestBookingTimeLimits(t *testing.T) {
	start := time.Unix(1800000000, 0)
	b := models.Booking{Status: "approved", StartTime: start, EndTime: start.Add(time.Hour)}
	for _, tc := range []struct {
		offset time.Duration
		ok     bool
	}{
		{-30*time.Minute - time.Millisecond, false}, {-30 * time.Minute, true},
		{30 * time.Minute, true}, {30*time.Minute + time.Millisecond, false},
	} {
		if got := validateTransition(b, "checked_in", start.Add(tc.offset)) == nil; got != tc.ok {
			t.Errorf("offset %v: allowed=%v", tc.offset, got)
		}
	}
	b.EndTime = start.Add(10 * time.Minute)
	if validateTransition(b, "checked_in", b.EndTime) == nil {
		t.Error("check-in at end time")
	}
	b.Status = "pending"
	if validateTransition(b, "approved", b.EndTime) == nil {
		t.Error("approved ended meeting")
	}
	if validateTransition(b, "approved", start.Add(-time.Hour)) != nil {
		t.Error("early approval blocked")
	}
}

func TestBookingReqValidation(t *testing.T) {
	start := time.Unix(1800000000, 0)
	req := BookingReq{RoomID: 1, StartTime: start, EndTime: start.Add(time.Minute), Title: "  例会  "}
	if req.validate() != nil || req.Title != "例会" {
		t.Fatal("valid request or title trimming failed")
	}
	for _, d := range []time.Duration{-time.Minute, 0, time.Microsecond} {
		invalid := req
		invalid.EndTime = start.Add(d)
		if invalid.validate() == nil {
			t.Errorf("accepted duration %v", d)
		}
	}
	req.Title = "  \t "
	if req.validate() == nil {
		t.Error("accepted blank title")
	}
}
