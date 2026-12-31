package api

import (
	"testing"

	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/repository"
)

func TestUpgradeExistingSchema(t *testing.T) {
	s := newSuite(t)
	user := s.user("existing", "employee")
	room := s.room("legacy", true)
	// Reproduce a v1 installation before schema tracking.
	m := s.db.Migrator()
	if err := m.DropIndex(&models.Booking{}, "idx_room_schedule"); err != nil {
		t.Fatal(err)
	}
	if err := m.DropTable(&models.AuditLog{}, "schema_migrations"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := repository.Migrate(s.db); err != nil {
			t.Fatal(err)
		}
	}
	if !m.HasTable(&models.AuditLog{}) || !m.HasIndex(&models.Booking{}, "idx_room_schedule") {
		t.Fatal("incomplete upgrade")
	}
	var rooms []models.Room
	rooms = decode[[]models.Room](t, s.want(0, "GET", "/api/rooms", s.token(user), nil))
	if len(rooms) != 1 || rooms[0].Name != room.Name {
		t.Fatal(rooms)
	}
}
