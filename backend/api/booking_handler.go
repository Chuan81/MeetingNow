package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Chuan81/MeetingNow/backend/models"
	"github.com/Chuan81/MeetingNow/backend/repository"
	"github.com/Chuan81/MeetingNow/backend/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BookingReq struct {
	RepeatWeeks int       `json:"repeat_weeks,omitempty"`
	RoomID      uint      `json:"room_id" binding:"required"`
	StartTime   time.Time `json:"start_time" binding:"required"`
	EndTime     time.Time `json:"end_time" binding:"required"`
	Title       string    `json:"title" binding:"required"`
}

type bookingError struct {
	code int
	msg  string
}

func (e bookingError) Error() string { return e.msg }

func bookingResponse(c *gin.Context, data any, err error) {
	var problem bookingError
	switch {
	case err == nil:
		utils.Success(c, data)
	case errors.As(err, &problem):
		utils.Error(c, problem.code, problem.msg)
	default:
		utils.Error(c, http.StatusInternalServerError, "预约操作失败，请稍后重试")
	}
}

func (req *BookingReq) validate() error {
	if req.RepeatWeeks < 0 || req.RepeatWeeks > 3 {
		return bookingError{400, "预约次数须为1至3次（含首次）"}
	}
	if req.RepeatWeeks == 0 {
		req.RepeatWeeks = 1
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" || req.RoomID == 0 {
		return bookingError{400, "请选择会议室并填写会议主题"}
	}
	// 与 MySQL 默认的 datetime(3) 精度一致，避免写入时边界发生变化。
	req.StartTime = req.StartTime.Truncate(time.Millisecond)
	req.EndTime = req.EndTime.Truncate(time.Millisecond)
	if req.StartTime.IsZero() || !req.StartTime.Before(req.EndTime) {
		return bookingError{400, "开始时间必须早于结束时间"}
	}
	return nil
}

func CreateBooking(c *gin.Context) {
	var req BookingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "预约参数无效")
		return
	}
	if err := req.validate(); err != nil {
		bookingResponse(c, nil, err)
		return
	}
	uid := c.GetUint("userID")
	if uid == 0 {
		utils.Error(c, 401, "请先登录")
		return
	}
	var booking models.Booking
	err := repository.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		// 同一会议室的创建请求按房间行锁串行执行。拿到锁后才进行首次快照读。
		var room models.Room
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&room, req.RoomID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return bookingError{404, "会议室不存在"}
		}
		if err != nil {
			return err
		}
		if room.Status != "available" {
			return bookingError{409, "该会议室暂不可预约"}
		}
		now := time.Now()
		if !req.StartTime.After(now) || int64(req.StartTime.Sub(now)/time.Minute) < int64(room.MinAdvanceTime) {
			return bookingError{400, "请预约未来时段，至少提前 " + strconv.Itoa(room.MinAdvanceTime) + " 分钟"}
		}

		status := "approved"
		if room.NeedApproval {
			status = "pending"
		}
		for i := 0; i < req.RepeatWeeks; i++ {
			// 固定间隔 168 小时，跨夏令时仍保持同一 UTC 时刻。
			offset := time.Duration(i) * 7 * 24 * time.Hour
			current := models.Booking{
				RoomID: room.ID, UserID: uid, Title: req.Title, Status: status,
				StartTime: req.StartTime.Add(offset), EndTime: req.EndTime.Add(offset),
			}
			if err := checkBookingSlot(tx, current, now); err != nil {
				return err
			}
			if i == 0 {
				var count int64
				if err := tx.Model(&models.Booking{}).
					Where("room_id = ? AND user_id = ? AND status IN ('pending','approved')", room.ID, uid).
					Where("end_time > ? AND start_time >= ?", now, now.Add(-checkInWindow)).
					Count(&count).Error; err != nil {
					return err
				}
				if count+int64(req.RepeatWeeks) > int64(room.MaxActiveBookings) {
					return bookingError{403, "您在该会议室的有效预约已达上限"}
				}
			}
			if err := tx.Create(&current).Error; err != nil {
				return err
			}
			if i == 0 {
				booking = current
			}
		}
		return nil
	})
	bookingResponse(c, booking, err)
}

func checkBookingSlot(tx *gorm.DB, b models.Booking, now time.Time) error {
	// 不依赖列表查询触发清理。已签到仍占用时段，个人额度沿用待审批和已批准两种状态。
	var overlaps []models.Booking
	// 锁定重叠记录后再判断超时，等待截止时间附近正在提交的签到。
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("status", "start_time").
		Where("room_id = ? AND start_time < ? AND end_time > ?", b.RoomID, b.EndTime, b.StartTime).
		Where("status IN ('pending','approved','checked_in')").
		Find(&overlaps).Error; err != nil {
		return err
	}
	for _, other := range overlaps {
		if other.Status == "checked_in" || !now.After(other.StartTime.Add(checkInWindow)) {
			return bookingError{409, "该时段已有预约"}
		}
	}
	return nil
}

const checkInWindow = 30 * time.Minute

func maintainBookingStatus(db *gorm.DB, now time.Time) error {
	if err := db.Model(&models.Booking{}).
		Where("status IN ('pending','approved') AND (end_time <= ? OR start_time < ?)", now, now.Add(-checkInWindow)).
		Update("status", "expired").Error; err != nil {
		return err
	}
	return db.Model(&models.Booking{}).Where("status = 'checked_in' AND end_time <= ?", now).
		Update("status", "completed").Error
}

func GetMyBookings(c *gin.Context)  { listBookings(c, false) }
func GetAllBookings(c *gin.Context) { listBookings(c, true) }

func listBookings(c *gin.Context, all bool) {
	db := repository.DB.WithContext(c.Request.Context())
	if err := maintainBookingStatus(db, time.Now()); err != nil {
		bookingResponse(c, nil, err)
		return
	}
	query := db.Preload("Room")
	if all {
		query = query.Preload("User")
	} else {
		query = query.Where("user_id = ?", c.GetUint("userID"))
	}
	var bookings []models.Booking
	err := query.Find(&bookings).Error
	bookingResponse(c, bookings, err)
}

type ApproveReq struct {
	Status string `json:"status" binding:"required,oneof=approved rejected"`
}

func ApproveBooking(c *gin.Context) {
	if c.GetString("role") != "admin" {
		utils.Error(c, 403, "仅管理员可审批预约")
		return
	}
	var req ApproveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.Error(c, 400, "审批状态无效")
		return
	}
	changeBooking(c, req.Status)
}

func CancelBooking(c *gin.Context)  { changeBooking(c, "cancelled") }
func CheckInBooking(c *gin.Context) { changeBooking(c, "checked_in") }

func validateTransition(b models.Booking, target string, now time.Time) error {
	if !now.Before(b.EndTime) || now.After(b.StartTime.Add(checkInWindow)) {
		return bookingError{400, "预约已结束或超过签到期限"}
	}
	switch target {
	case "approved", "rejected":
		if b.Status == "pending" {
			return nil
		}
	case "cancelled":
		if b.Status == "pending" || b.Status == "approved" {
			return nil
		}
	case "checked_in":
		if b.Status == "approved" {
			if now.Before(b.StartTime.Add(-checkInWindow)) {
				return bookingError{400, "会议开始前30分钟内方可提前签到"}
			}
			return nil
		}
	}
	return bookingError{400, "当前预约状态不允许此操作"}
}

func changeBooking(c *gin.Context, target string) {
	id, err := strconv.ParseUint(c.Param("id"), 10, strconv.IntSize)
	if err != nil || id == 0 {
		utils.Error(c, 400, "预约编号无效")
		return
	}
	var booking models.Booking
	err = repository.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&booking, uint(id)).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return bookingError{404, "预约不存在"}
		}
		if err != nil {
			return err
		}
		if c.GetString("role") != "admin" && booking.UserID != c.GetUint("userID") {
			return bookingError{403, "只能操作自己的预约"}
		}
		if err := validateTransition(booking, target, time.Now()); err != nil {
			return err
		}
		return tx.Model(&booking).Updates(map[string]any{"status": target, "checked_in": target == "checked_in"}).Error
	})
	bookingResponse(c, booking, err)
}
