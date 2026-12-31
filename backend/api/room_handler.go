package api

import (
	"net/http"
	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/repository"
	"github.com/Chuan81/MeetingNow/backend/utils"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type RoomReq struct {
	Name           string `json:"name" binding:"required,max=100"`
	Capacity       int    `json:"capacity" binding:"required,gt=0"`
	Location       string `json:"location"`
	Equipment      string `json:"equipment"`
	NeedApproval   bool   `json:"need_approval"`
	MinAdvanceTime int    `json:"min_advance_time"`
}

func CreateRoom(c *gin.Context) {
	var req RoomReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	// 最小值为 5 分钟
	if req.MinAdvanceTime < 5 {
		req.MinAdvanceTime = 5
	}

	room := models.Room{
		Name:           req.Name,
		Capacity:       req.Capacity,
		Location:       req.Location,
		Equipment:      req.Equipment,
		NeedApproval:   req.NeedApproval,
		MinAdvanceTime: req.MinAdvanceTime,
	}

	if err := repository.DB.Create(&room).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "无法创建会议室，请检查名称是否重复")
		return
	}
	utils.Success(c, room)
}

func GetRooms(c *gin.Context) {
	var rooms []models.Room
	// Simple query, could be enhanced with pagination
	if err := repository.DB.Find(&rooms).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to fetch rooms")
		return
	}
	utils.Success(c, rooms)
}

func UpdateRoom(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid room ID")
		return
	}

	var req RoomReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	var room models.Room
	if err := repository.DB.First(&room, id).Error; err != nil {
		utils.Error(c, http.StatusNotFound, "Room not found")
		return
	}

	room.Name = req.Name
	room.Capacity = req.Capacity
	room.Location = req.Location
	room.Equipment = req.Equipment
	room.NeedApproval = req.NeedApproval
	if req.MinAdvanceTime < 5 {
		req.MinAdvanceTime = 5
	}
	room.MinAdvanceTime = req.MinAdvanceTime

	if err := repository.DB.Save(&room).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "Failed to update room")
		return
	}
	utils.Success(c, room)
}

func DeleteRoom(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid room ID")
		return
	}

	if err := repository.DB.Delete(&models.Room{}, id).Error; err != nil {
		utils.Error(c, http.StatusInternalServerError, "无法删除会议室，请确认是否有关联预约")
		return
	}
	utils.Success(c, gin.H{"deleted": true})
}

func GetRoomBookings(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid room ID")
		return
	}

	var slots []struct {
		ID        uint      `json:"id"`
		StartTime time.Time `json:"start_time"`
		EndTime   time.Time `json:"end_time"`
		Status    string    `json:"status"`
	}
	now := time.Now()
	err = repository.DB.WithContext(c.Request.Context()).Model(&models.Booking{}).
		Select("id, start_time, end_time, status").
		Where("room_id = ? AND end_time > ?", id, now).
		Where("status = 'checked_in' OR (status IN ('approved', 'pending') AND start_time >= ?)", now.Add(-checkInWindow)).
		Order("start_time").Find(&slots).Error
	bookingResponse(c, slots, err)
}
