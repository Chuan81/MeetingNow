package api

import (
	"bytes"
	"testing"

	"github.com/Chuan81/MeetingNow/backend/models"
)

func TestAuditTrailAndList(t *testing.T) {
	s := newSuite(t)
	manager := s.user("manager", "admin")
	admin := s.token(manager)
	employee := s.token(s.user("reader", "employee"))
	const endpoint = "/api/admin/audit"
	type page struct {
		Items []models.AuditLog `json:"items"`
		Total int               `json:"total"`
	}

	s.want(401, "POST", "/api/rooms", "", nil)
	s.want(0, "GET", "/api/rooms", employee, nil)
	s.want(0, "POST", "/api/rooms?token=query-secret", admin, RoomReq{Name: "body-secret", Capacity: 8})
	s.want(400, "POST", "/api/bookings", employee, map[string]string{"title": "private-title"})
	s.want(401, "GET", endpoint, "", nil)
	s.want(403, "GET", endpoint, employee, nil)
	s.want(400, "GET", endpoint+"?page_size=101", admin, nil)

	result := s.want(0, "GET", endpoint, admin, nil)
	for _, secret := range []string{admin, employee, "query-secret", "body-secret", "private-title"} {
		if bytes.Contains(result.Data, []byte(secret)) {
			t.Fatal("sensitive data in audit response")
		}
	}
	all := decode[page](t, result)
	if all.Total != 2 || len(all.Items) != 2 {
		t.Fatalf("unexpected audit count: %d, items: %d", all.Total, len(all.Items))
	}
	failure, success := all.Items[0], all.Items[1]
	if failure.Code != 400 || failure.Path != "/api/bookings" || failure.Username != "reader" {
		t.Errorf("unexpected booking entry: %+v", failure)
	}
	if success.Code != 0 || success.CreatedAt.IsZero() || success.UserID != manager.ID ||
		success.Username != manager.Username || success.Path != "/api/rooms" || success.Method != "POST" {
		t.Errorf("unexpected room entry: %+v", success)
	}

	for _, query := range []string{"username=reader", "resource=bookings", "result=failure"} {
		filtered := decode[page](t, s.want(0, "GET", endpoint+"?"+query, admin, nil))
		if filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].ID != failure.ID {
			t.Errorf("incorrect filter %s: %+v", query, filtered)
		}
	}
	second := decode[page](t, s.want(0, "GET", endpoint+"?page=2&page_size=1", admin, nil))
	if second.Total != 2 || len(second.Items) != 1 || second.Items[0].ID != success.ID {
		t.Errorf("incorrect second page: %+v", second)
	}
}
