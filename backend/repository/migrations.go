package repository

import (
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type schemaMigration struct {
	Version   uint `gorm:"primaryKey;autoIncrement:false"`
	CreatedAt time.Time
}

// MySQL DDL can commit implicitly. Each step must be safe to retry if the
// process exits after applying DDL but before recording the version.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&schemaMigration{}); err != nil {
		return err
	}
	steps := []struct {
		version uint
		apply   func() error
	}{
		{1, func() error { return db.AutoMigrate(&models.User{}, &models.Room{}, &models.Booking{}) }},
		{2, func() error {
			if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
				return err
			}
			if db.Migrator().HasIndex(&models.Booking{}, "idx_room_schedule") {
				return nil
			}
			return db.Exec("CREATE INDEX idx_room_schedule ON bookings (room_id, status, start_time, end_time)").Error
		}},
	}
	for _, step := range steps {
		var count int64
		if err := db.Model(&schemaMigration{}).Where("version = ?", step.version).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			continue
		}
		if err := step.apply(); err != nil {
			return err
		}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&schemaMigration{Version: step.version}).Error; err != nil {
			return err
		}
	}
	return nil
}
