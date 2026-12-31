package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/repository"
	"github.com/Chuan81/MeetingNow/backend/utils"
	"github.com/gin-gonic/gin"
)

func Health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	pool, err := repository.DB.DB()
	if err != nil || pool.PingContext(ctx) != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// Only expose occupancy, even if a room is displayed on a shared screen.
type scheduleSlot struct {
	ID        uint      `json:"id"`
	RoomID    uint      `json:"-"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Status    string    `json:"status"`
}
type scheduleRoom struct {
	models.Room
	Slots []scheduleSlot `json:"slots"`
}

func Schedule(c *gin.Context) {
	start, a := time.Parse(time.RFC3339, c.Query("start"))
	end, b := time.Parse(time.RFC3339, c.Query("end"))
	if a != nil || b != nil || !start.Before(end) || end.Sub(start) > 8*24*time.Hour {
		utils.Error(c, 400, "请提供有效的起止时间，跨度不能超过 8 天")
		return
	}
	db := repository.DB.WithContext(c.Request.Context())
	var rooms []models.Room
	if err := db.Order("id").Find(&rooms).Error; err != nil {
		bookingResponse(c, nil, err)
		return
	}
	now := time.Now()
	var slots []scheduleSlot
	err := db.Model(&models.Booking{}).Select("id, room_id, start_time, end_time, status").
		Where("start_time < ? AND end_time > ?", end, start).
		Where("status IN ('checked_in','completed') OR (status IN ('pending','approved') AND end_time > ? AND start_time >= ?)", now, now.Add(-checkInWindow)).
		Order("start_time, id").Find(&slots).Error
	if err != nil {
		bookingResponse(c, nil, err)
		return
	}
	result := make([]scheduleRoom, len(rooms))
	byID := make(map[uint]*scheduleRoom, len(rooms))
	for i, r := range rooms {
		result[i] = scheduleRoom{Room: r, Slots: []scheduleSlot{}}
		byID[r.ID] = &result[i]
	}
	for _, slot := range slots {
		if slot.Status == "checked_in" && !slot.EndTime.After(now) {
			slot.Status = "completed"
		}
		if r := byID[slot.RoomID]; r != nil {
			r.Slots = append(r.Slots, slot)
		}
	}
	utils.Success(c, result)
}
